// Command orchestrator-worker runs tada's Temporal workflows and activities.
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"tada/internal/gen/db"
	"tada/internal/hello"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if len(os.Args) > 1 {
		if os.Args[1] != "stop-all-runs" {
			return fmt.Errorf("unknown command %q", os.Args[1])
		}
		return stopAllRuns(os.Args[2:])
	}
	// Without these the worker would start and every activity would fail.
	env := map[string]string{}
	for _, name := range []string{
		"TEMPORAL_ADDRESS", "DATABASE_URL", "S3_ENDPOINT", "S3_ACCESS_KEY", "S3_SECRET_KEY",
		"FORGEJO_URL", "FORGEJO_TOKEN",
	} {
		if env[name] = os.Getenv(name); env[name] == "" {
			return fmt.Errorf("%s is not set", name)
		}
	}
	ctx := context.Background()

	pool, err := pgxpool.New(ctx, env["DATABASE_URL"])
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := keepCredentials(ctx, pool); err != nil {
		return err
	}

	objects := s3.New(s3.Options{
		BaseEndpoint: aws.String(env["S3_ENDPOINT"]),
		Region:       "us-east-1", // MinIO's default; part of the signature
		Credentials:  credentials.NewStaticCredentialsProvider(env["S3_ACCESS_KEY"], env["S3_SECRET_KEY"], ""),
		UsePathStyle: true, // the bucket is not part of the host name
	})

	temporal, err := client.Dial(client.Options{HostPort: env["TEMPORAL_ADDRESS"]})
	if err != nil {
		return err
	}
	defer temporal.Close()

	w := worker.New(temporal, hello.TaskQueue, worker.Options{})
	w.RegisterWorkflow(hello.Workflow)
	w.RegisterActivity(&hello.Activities{
		Queries: db.New(pool),
		Objects: objects,
		Forgejo: hello.Forgejo{URL: env["FORGEJO_URL"], Token: env["FORGEJO_TOKEN"]},
	})
	return w.Run(worker.InterruptCh())
}
