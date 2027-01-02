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
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/agentrun"
	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/backlogimport"
	"tada/internal/failures"
	"tada/internal/gen/db"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
	"tada/internal/mcpgateway"
	"tada/internal/overview"
	"tada/internal/pipeline"
	"tada/internal/planning"
	"tada/internal/platformconfig"
	"tada/internal/producthost/hosts"
	"tada/internal/promotion"
	"tada/internal/recordeddata"
	"tada/internal/repositories"
	"tada/internal/review"
	"tada/internal/runcontrol"
	"tada/internal/scoreboard"
	"tada/internal/service"
	"tada/internal/tracing"
	"tada/internal/webui"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run reads the settings of the database, the storage and the login, and
// serves on LISTEN, or port 8080, until it is told to stop.
func run() error {
	// First, so that a wrong setting is noticed before anything else.
	login, err := auth.NewMethod(os.Getenv)
	if err != nil {
		return err
	}
	env, err := service.Env("DATABASE_URL", "S3_ENDPOINT", "S3_ACCESS_KEY", "S3_SECRET_KEY")
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	stopTraces, err := tracing.Start(ctx, "api")
	if err != nil {
		return err
	}
	defer stopTraces()
	pool, err := pgxpool.New(ctx, env["DATABASE_URL"])
	if err != nil {
		return err
	}
	defer pool.Close()

	// It may only read what a person sees of a change and of its gates.
	objects := service.Objects(env["S3_ENDPOINT"], env["S3_ACCESS_KEY"], env["S3_SECRET_KEY"])

	handler, err := newHandler(login, pool, objects, os.Getenv("WEB_DIR"), os.Getenv("WEB_URL"))
	if err != nil {
		return err
	}
	address := os.Getenv("LISTEN")
	if address == "" {
		address = ":8080"
	}
	server := &http.Server{Addr: address, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("api listens on %s", server.Addr) //nolint:gosec // from whoever deploys tada
	return service.Serve(ctx, server, 10*time.Second)
}

// newHandler serves the API. With the directory of the built web/ and the
// address at which browsers find it, it also serves the pages and their login.
// Every RPC handler must get the options.
func newHandler(login auth.Method, pool *pgxpool.Pool, objects *s3.Client, webDir, webURL string) (http.Handler, error) {
	signers, err := platformconfig.ReadSigners(os.Getenv("DEFINITION_SIGNERS"))
	if err != nil {
		return nil, fmt.Errorf("definitions: %w", err)
	}
	signed := &platformconfig.Store{Pool: pool, Signers: signers, Supported: pipeline.Supported}
	productHosts, err := hosts.Names(os.Getenv)
	if err != nil {
		return nil, fmt.Errorf("product hosts: %w", err)
	}
	sessions := &auth.Sessions{Pool: pool, Issuer: login.Issuer()}
	// The first refuses whoever may not use an RPC.
	options := []connect.HandlerOption{connect.WithInterceptors(sessions.Check()), connect.WithReadMaxBytes(1 << 20)}
	mux := http.NewServeMux()
	mux.Handle(login.Handler(sessions, options...))
	mux.Handle(tadav1connect.NewSessionServiceHandler(auth.SessionAPI{Sessions: sessions}, options...))
	mux.Handle(tadav1connect.NewPeopleServiceHandler(auth.PeopleAPI{Sessions: sessions}, options...))
	mux.Handle(tadav1connect.NewAssistantServiceHandler(auth.AssistantAPI{Sessions: sessions}, options...))
	mux.Handle(tadav1connect.NewRunServiceHandler(pipeline.API{Pool: pool, Definitions: signed}, options...))
	mux.Handle(tadav1connect.NewModelServiceHandler(pipeline.ModelAPI{Pool: pool, Definitions: signed}, options...))
	mux.Handle(tadav1connect.NewRepositoryServiceHandler(repositories.API{Pool: pool, Hosts: productHosts}, options...))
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
	items := backlog.API{Backlog: backlog.Backlog{Pool: pool, Service: "api", Obstacle: func(ctx context.Context, q *db.Queries, repository pgtype.UUID, settings db.GetStartSettingsRow) string {
		return pipeline.Obstacle(ctx, q, signed, repository, settings)
	}, Model: func(ctx context.Context, q *db.Queries, repository pgtype.UUID) string {
		return pipeline.Model(ctx, q, signed, repository)
	}, Reviewable: func(ctx context.Context, q *db.Queries, repository pgtype.UUID, settings []byte) error {
		row, err := q.GetStartSettings(ctx, repository)
		if err != nil {
			return err
		}
		return pipeline.Reviewable(ctx, q, signed, repository, row.DataLevel, settings)
	}}}
	mux.Handle(tadav1connect.NewBacklogServiceHandler(items, options...))
	mux.Handle(tadav1connect.NewReleaseServiceHandler(backlog.ReleaseAPI{API: items}, options...))
	mux.Handle(tadav1connect.NewPlanServiceHandler(backlog.PlanAPI{API: items}, options...))
	mux.Handle(tadav1connect.NewPlanningServiceHandler(planning.API{Backlog: items.Backlog}, options...))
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
