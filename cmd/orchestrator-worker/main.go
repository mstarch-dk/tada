// Command orchestrator-worker runs tada's Temporal workflows and activities.
package main

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"os"
	"runtime/debug"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/interceptor"
	"go.temporal.io/sdk/worker"

	"tada/internal/agentrun"
	"tada/internal/bugfix"
	"tada/internal/environment"
	"tada/internal/executor"
	"tada/internal/executor/fake"
	"tada/internal/executor/openhands"
	"tada/internal/gates"
	"tada/internal/gen/db"
	"tada/internal/hello"
	"tada/internal/sandbox"
	"tada/internal/sandbox/docker"
	"tada/internal/temporalclient"
	"tada/internal/tracing"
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
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stopTraces, err := tracing.Start(ctx, "orchestrator-worker")
	if err != nil {
		return err
	}
	defer stopTraces()
	interval, err := cleanUpInterval(os.Getenv("CLEAN_UP_INTERVAL"))
	if err != nil {
		return err
	}

	pool, err := pgxpool.New(ctx, env["DATABASE_URL"])
	if err != nil {
		return err
	}
	defer pool.Close()
	keeper, err := keepCredentials(ctx, pool, interval)
	if err != nil {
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

	store := agentrun.Postgres{Pool: pool, Objects: objects}
	flow := &bugfix.Activities{Pool: pool, Objects: objects, Keeper: keeper, Forgejo: env["FORGEJO_URL"], Token: env["FORGEJO_TOKEN"]}
	if err := sandboxes(ctx, store, flow, interval); err != nil {
		return err
	}

	w := worker.New(temporal, bugfix.TaskQueue, worker.Options{Interceptors: interceptors})
	w.RegisterWorkflow(hello.Workflow)
	w.RegisterActivity(&hello.Activities{
		Queries: db.New(pool),
		Objects: objects,
		Forgejo: hello.Forgejo{URL: env["FORGEJO_URL"], Token: env["FORGEJO_TOKEN"]},
	})
	w.RegisterWorkflow(bugfix.BugFix)
	w.RegisterActivity(flow)
	go bugfix.StartQueued(ctx, pool, temporal)
	return w.Run(worker.InterruptCh())
}

// newGates is a variable only for a test, which does not want to wait for the
// real ones at each step.
var newGates = func(store agentrun.Postgres, sandboxes sandbox.Provider) bugfix.Gates {
	reports := gates.Postgres{Pool: store.Pool, Objects: store.Objects, Bucket: agentrun.Bucket}
	return flowGates{&gates.Runner{Version: version(), Sandboxes: sandboxes, Store: reports}, reports}
}

// interceptors are only for a test, which kills the worker at chosen points.
var interceptors []interceptor.WorkerInterceptor

// sandboxes connects the flow to the sandboxes, and keeps removing those of
// steps that no longer run. Without SANDBOX_NAMESPACE this worker has none, as
// in the cluster (TASK-12.6), and the flow gives its runs to a person.
func sandboxes(ctx context.Context, store agentrun.Postgres, flow *bugfix.Activities, interval time.Duration) error {
	config, ok, err := docker.FromEnv(os.Getenv)
	if err != nil || !ok {
		return err
	}
	for _, name := range []string{"model-gateway", "forgejo"} {
		if _, ok := config.Services[name]; !ok {
			return fmt.Errorf("SANDBOX_SERVICES has no %s", name)
		}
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

	executors := []executor.Executor{openhands.New(provider)}
	if dir := os.Getenv("FAKE_AGENTS"); dir != "" { // only for development
		scripts, err := fake.Load(provider, dir)
		if err != nil {
			return err
		}
		for _, script := range scripts {
			executors = append(executors, script)
		}
	}
	address := func(name string) string { return fmt.Sprintf("http://%s:%d", name, config.Services[name].Port) }
	flow.Runner = &agentrun.Runner{
		Version: version(), Sandboxes: provider, Executors: executors, Store: store, Gateway: address("model-gateway"),
	}
	flow.Gates = newGates(store, provider)
	flow.SandboxForgejo = address("forgejo")
	flow.Images = environment.Images{Host: config.Host}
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

// version of tada, for the manifest of a run.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" {
			return setting.Value
		}
	}
	return info.Main.Version
}
