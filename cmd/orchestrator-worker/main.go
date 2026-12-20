// Command orchestrator-worker runs tada's Temporal workflows and activities.
package main

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/worker"

	"tada/internal/agentrun"
	"tada/internal/gen/db"
	"tada/internal/hello"
	"tada/internal/sandbox/docker"
	"tada/internal/temporalclient"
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
		"DATABASE_URL", "S3_ENDPOINT", "S3_ACCESS_KEY", "S3_SECRET_KEY",
		"FORGEJO_URL", "FORGEJO_TOKEN",
	} {
		if env[name] = os.Getenv(name); env[name] == "" {
			return fmt.Errorf("%s is not set", name)
		}
	}
	interval, err := cleanUpInterval(os.Getenv("CLEAN_UP_INTERVAL"))
	if err != nil {
		return err
	}
	ctx := context.Background()

	pool, err := pgxpool.New(ctx, env["DATABASE_URL"])
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := keepCredentials(ctx, pool, interval); err != nil {
		return err
	}

	objects := s3.New(s3.Options{
		BaseEndpoint: aws.String(env["S3_ENDPOINT"]),
		Region:       "us-east-1", // MinIO's default; part of the signature
		Credentials:  credentials.NewStaticCredentialsProvider(env["S3_ACCESS_KEY"], env["S3_SECRET_KEY"], ""),
		UsePathStyle: true, // the bucket is not part of the host name
	})

	temporal, err := temporalclient.Dial(ctx)
	if err != nil {
		return err
	}
	defer temporal.Close()

	if err := sandboxes(ctx, agentrun.Postgres{Pool: pool, Objects: objects}, interval); err != nil {
		return err
	}

	w := worker.New(temporal, hello.TaskQueue, worker.Options{})
	w.RegisterWorkflow(hello.Workflow)
	w.RegisterActivity(&hello.Activities{
		Queries: db.New(pool),
		Objects: objects,
		Forgejo: hello.Forgejo{URL: env["FORGEJO_URL"], Token: env["FORGEJO_TOKEN"]},
	})
	return w.Run(worker.InterruptCh())
}

// sandboxes keeps removing the sandboxes of steps that no longer run. Without
// SANDBOX_NAMESPACE this worker has none, as in the cluster (TASK-12.6).
// The steps themselves follow with the first workflow that has an agent
// (TASK-12.10).
func sandboxes(ctx context.Context, store agentrun.Store, interval time.Duration) error {
	config, ok, err := docker.FromEnv(os.Getenv)
	if err != nil || !ok {
		return err
	}
	var provider *docker.Provider
	for attempt := 0; ; attempt++ { // docker-proxy can start later
		if provider, err = docker.New(ctx, config); err == nil {
			break
		}
		if attempt == 30 {
			return err
		}
		time.Sleep(2 * time.Second)
	}
	log.Printf("sandboxes with the runtime %s in the namespace %s", config.Runtime, config.Namespace)
	go func() {
		for ; ; time.Sleep(cmp.Or(interval, time.Minute)) {
			removed, err := agentrun.Sweep(ctx, provider, store)
			if len(removed) > 0 {
				log.Printf("removed sandboxes that nobody needs: %v", removed)
			}
			if err != nil {
				log.Printf("sweep: %v", err)
			}
		}
	}()
	return nil
}
