// Command api serves tada's API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"connectrpc.com/connect"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/client"

	"tada/definitions"
	"tada/internal/agentrun"
	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/backlogimport"
	"tada/internal/bugfix"
	"tada/internal/definition"
	"tada/internal/failures"
	"tada/internal/gen/db"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
	"tada/internal/hello"
	"tada/internal/mcpgateway"
	"tada/internal/overview"
	"tada/internal/promotion"
	"tada/internal/recordeddata"
	"tada/internal/repositories"
	"tada/internal/review"
	"tada/internal/runcontrol"
	"tada/internal/scoreboard"
	"tada/internal/temporalclient"
	"tada/internal/tracing"
	"tada/internal/webui"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run reads the settings of Temporal, the database and the login, and
// serves on LISTEN, or port 8080, until it is told to stop.
func run() error {
	// First, so that a wrong setting is noticed before anything else.
	login, err := auth.NewMethod(os.Getenv)
	if err != nil {
		return err
	}
	for _, name := range []string{"DATABASE_URL", "S3_ENDPOINT", "S3_ACCESS_KEY", "S3_SECRET_KEY"} {
		if os.Getenv(name) == "" {
			return fmt.Errorf("%s is not set", name)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	stopTraces, err := tracing.Start(ctx, "api")
	if err != nil {
		return err
	}
	defer stopTraces()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	// Lazy: without Temporal no run starts, but logging in still works.
	temporal, err := temporalclient.NewLazy()
	if err != nil {
		return err
	}
	defer temporal.Close()

	// It may only read what a person sees of a change and of its gates.
	objects := s3.New(s3.Options{
		BaseEndpoint: aws.String(os.Getenv("S3_ENDPOINT")),
		Region:       "us-east-1", // MinIO's default; part of the signature
		Credentials:  credentials.NewStaticCredentialsProvider(os.Getenv("S3_ACCESS_KEY"), os.Getenv("S3_SECRET_KEY"), ""),
		UsePathStyle: true,
	})

	handler, err := newHandler(login, pool, temporal, objects, os.Getenv("WEB_DIR"), os.Getenv("WEB_URL"))
	if err != nil {
		return err
	}
	address := os.Getenv("LISTEN")
	if address == "" {
		address = ":8080"
	}
	server := &http.Server{Addr: address, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("api listens on %s", server.Addr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// newHandler serves the API. With the directory of the built web/ and the
// address at which browsers find it, it also serves the pages and their login.
// Every RPC handler must get the options.
func newHandler(login auth.Method, pool *pgxpool.Pool, temporal client.Client, objects *s3.Client, webDir, webURL string) (http.Handler, error) {
	set, err := definition.Load(definitions.Files, definition.Known)
	if err != nil {
		return nil, fmt.Errorf("definitions: %w", err)
	}
	sessions := &auth.Sessions{Pool: pool, Issuer: login.Issuer()}
	// The first refuses whoever may not use an RPC.
	options := []connect.HandlerOption{connect.WithInterceptors(sessions.Check()), connect.WithReadMaxBytes(1 << 20)}
	mux := http.NewServeMux()
	mux.Handle(login.Handler(sessions, options...))
	mux.Handle(tadav1connect.NewSessionServiceHandler(auth.SessionAPI{Sessions: sessions}, options...))
	mux.Handle(tadav1connect.NewPeopleServiceHandler(auth.PeopleAPI{Sessions: sessions}, options...))
	mux.Handle(tadav1connect.NewAssistantServiceHandler(auth.AssistantAPI{Sessions: sessions}, options...))
	mux.Handle(tadav1connect.NewHelloServiceHandler(&hello.API{Temporal: temporal}, options...))
	mux.Handle(tadav1connect.NewRunServiceHandler(bugfix.API{Pool: pool, Definitions: set}, options...))
	mux.Handle(tadav1connect.NewModelServiceHandler(bugfix.ModelAPI{Pool: pool, Definitions: set}, options...))
	mux.Handle(tadav1connect.NewRepositoryServiceHandler(repositories.API{Pool: pool}, options...))
	mux.Handle(tadav1connect.NewControlServiceHandler(runcontrol.API{Pool: pool}, options...))
	mux.Handle(tadav1connect.NewChangeServiceHandler(review.ChangeAPI{
		ChangeServiceHandler: promotion.API{Pool: pool, Objects: promotion.Objects{Client: objects, Bucket: agentrun.Bucket}},
		Pool:                 pool, Objects: objects, Bucket: agentrun.Bucket,
	}, options...))
	mux.Handle(tadav1connect.NewFailureServiceHandler(failures.API{Pool: pool}, options...))
	mux.Handle(tadav1connect.NewOutcomeServiceHandler(promotion.OutcomeAPI{Pool: pool}, options...))
	mux.Handle(tadav1connect.NewScoreboardServiceHandler(scoreboard.API{Pool: pool}, options...))
	mux.Handle(tadav1connect.NewTranscriptServiceHandler(recordeddata.API{Pool: pool}, options...))
	mux.Handle(tadav1connect.NewOverviewServiceHandler(overview.API{Pool: pool, Objects: objects, Bucket: agentrun.Bucket}, options...))
	mux.Handle(tadav1connect.NewToolServiceHandler(mcpgateway.API{Pool: pool}, options...))
	items := backlog.API{Backlog: backlog.Backlog{Pool: pool, Service: "api", Obstacle: func(ctx context.Context, q *db.Queries, repository pgtype.UUID, settings []byte, level string) string {
		return bugfix.Obstacle(ctx, q, set, repository, settings, level)
	}, Model: func(ctx context.Context, q *db.Queries, repository pgtype.UUID) string {
		return bugfix.Model(ctx, q, set, repository)
	}}}
	mux.Handle(tadav1connect.NewBacklogServiceHandler(items, options...))
	mux.Handle(tadav1connect.NewReleaseServiceHandler(backlog.ReleaseAPI{API: items}, options...))
	mux.Handle(tadav1connect.NewPlanServiceHandler(backlog.PlanAPI{API: items}, options...))
	mux.Handle(tadav1connect.NewBacklogFilesServiceHandler(backlogimport.API{Backlog: items.Backlog}, options...))
	mux.HandleFunc("GET /healthz", func(http.ResponseWriter, *http.Request) {})
	if (webDir == "") != (webURL == "") {
		return nil, errors.New("WEB_DIR and WEB_URL belong together: set both, or none for an api without pages")
	}
	if webDir != "" {
		browser, err := auth.NewBrowser(sessions, webURL)
		if err != nil {
			return nil, fmt.Errorf("WEB_URL: %w", err)
		}
		login.Browse(mux, browser)
		pages, err := webui.Handler(webDir)
		if err != nil {
			return nil, fmt.Errorf("WEB_DIR: %w", err)
		}
		mux.Handle("/", pages)
	}
	return webui.Protect(mux), nil
}
