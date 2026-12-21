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
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/client"

	"tada/internal/agentrun"
	"tada/internal/auth"
	"tada/internal/bugfix"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
	"tada/internal/hello"
	"tada/internal/promotion"
	"tada/internal/recordeddata"
	"tada/internal/runcontrol"
	"tada/internal/temporalclient"
	"tada/internal/tracing"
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

	// It may only read what an approver sees of a change.
	objects := s3.New(s3.Options{
		BaseEndpoint: aws.String(os.Getenv("S3_ENDPOINT")),
		Region:       "us-east-1", // MinIO's default; part of the signature
		Credentials:  credentials.NewStaticCredentialsProvider(os.Getenv("S3_ACCESS_KEY"), os.Getenv("S3_SECRET_KEY"), ""),
		UsePathStyle: true,
	})

	mux := newMux(login, pool, temporal, objects)
	address := os.Getenv("LISTEN")
	if address == "" {
		address = ":8080"
	}
	server := &http.Server{Addr: address, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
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

// newMux serves the API. Every RPC handler must get the options.
func newMux(login auth.Method, pool *pgxpool.Pool, temporal client.Client, objects *s3.Client) *http.ServeMux {
	sessions := &auth.Sessions{Pool: pool, Issuer: login.Issuer()}
	// The first refuses whoever may not use an RPC.
	options := []connect.HandlerOption{connect.WithInterceptors(sessions.Check()), connect.WithReadMaxBytes(1 << 20)}
	mux := http.NewServeMux()
	mux.Handle(login.Handler(sessions, options...))
	mux.Handle(tadav1connect.NewSessionServiceHandler(auth.SessionAPI{Sessions: sessions}, options...))
	mux.Handle(tadav1connect.NewPeopleServiceHandler(auth.PeopleAPI{Sessions: sessions}, options...))
	mux.Handle(tadav1connect.NewHelloServiceHandler(&hello.API{Temporal: temporal}, options...))
	mux.Handle(tadav1connect.NewRunServiceHandler(bugfix.API{Pool: pool}, options...))
	mux.Handle(tadav1connect.NewControlServiceHandler(runcontrol.API{Pool: pool}, options...))
	mux.Handle(tadav1connect.NewChangeServiceHandler(promotion.API{Pool: pool, Objects: promotion.Objects{Client: objects, Bucket: agentrun.Bucket}}, options...))
	mux.Handle(tadav1connect.NewOutcomeServiceHandler(promotion.OutcomeAPI{Pool: pool}, options...))
	mux.Handle(tadav1connect.NewTranscriptServiceHandler(recordeddata.API{Pool: pool}, options...))
	mux.HandleFunc("GET /healthz", func(http.ResponseWriter, *http.Request) {})
	return mux
}
