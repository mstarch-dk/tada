// Command orchestrator-worker runs tada's Temporal workflows and activities.
package main

import (
	"cmp"
	"context"
	"crypto/rsa"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"runtime/debug"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/interceptor"
	"go.temporal.io/sdk/worker"

	"tada/definitions"
	"tada/internal/agentrun"
	"tada/internal/bugfix"
	"tada/internal/definition"
	"tada/internal/executor"
	"tada/internal/executor/fake"
	"tada/internal/executor/openhands"
	"tada/internal/failures"
	"tada/internal/gates"
	"tada/internal/gates/packages"
	"tada/internal/gen/db"
	"tada/internal/hello"
	"tada/internal/planning"
	"tada/internal/recordeddata"
	"tada/internal/runcreds"
	"tada/internal/runtoken"
	"tada/internal/sandbox"
	"tada/internal/service"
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
		return console{getenv: os.Getenv, out: os.Stdout}.run(os.Args[1:])
	}
	// Without these the worker would start and every activity would fail.
	env, err := service.Env("DATABASE_URL", "S3_ENDPOINT", "S3_ACCESS_KEY", "S3_SECRET_KEY", "FORGEJO_URL", "FORGEJO_TOKEN")
	if err != nil {
		return err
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

	objects := newObjects(os.Getenv)

	temporal, err := temporalclient.Dial(ctx)
	if err != nil {
		return err
	}
	defer temporal.Close()

	set, err := definition.Load(definitionFiles, definition.Known)
	if err != nil {
		return fmt.Errorf("definitions: %w", err)
	}
	store := agentrun.Postgres{Pool: pool, Objects: objects}
	flow := &bugfix.Activities{Pool: pool, Objects: objects, Keeper: keeper, Forgejo: env["FORGEJO_URL"], Token: env["FORGEJO_TOKEN"], Definitions: set}
	config, err := newDefinitions(pool, os.Getenv)
	if err != nil {
		return err
	}
	flow.Used = config.used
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
	w.RegisterWorkflow(bugfix.Pipeline)
	w.RegisterWorkflow(bugfix.AgentStep)
	w.RegisterWorkflow(bugfix.ReviewStep)
	w.RegisterWorkflow(bugfix.RowGates)
	w.RegisterWorkflow(bugfix.BugFix) // for runs that began before Pipeline
	w.RegisterActivity(flow)
	go bugfix.StartQueued(ctx, pool, temporal, set)
	go bugfix.WatchRows(ctx, temporal, flow)
	// Not with the interval of the clean-up: each round reads all branches in
	// staging, and no test waits for it.
	go (&recordeddata.Keeper{Pool: pool, Objects: objects, Branches: keeper}).Run(ctx)
	if config.sync != nil {
		go config.sync.Run(ctx)
	}
	go watch(ctx, pool, interval, log.Printf)
	go classes(pool, flow, keeper, interval).Run(ctx)
	if gateway := os.Getenv("MODEL_GATEWAY_URL"); gateway != "" {
		go (&planning.Keeper{Models: planning.Models{
			Pool: pool, Gateway: gateway, Client: &http.Client{},
			Key: func() (*rsa.PrivateKey, error) { return runtoken.ReadSigningKey(keeper.SigningKey) },
		}}).Run(ctx)
	} else {
		log.Print("MODEL_GATEWAY_URL is not set, so nobody can ask a model for help with the backlog")
	}
	return w.Run(worker.InterruptCh())
}

// classes gives failed runs a class. Without sandboxes it asks no model.
func classes(pool *pgxpool.Pool, flow *bugfix.Activities, keeper *runcreds.Keeper, interval time.Duration) *failures.Keeper {
	k := &failures.Keeper{Pool: pool, Interval: interval}
	if flow.Runner != nil {
		k.Asker = &failures.Asker{
			Sandboxes: flow.Runner.Sandboxes, Gateway: flow.Runner.Gateway, Snapshot: flow.Snapshot,
			Sign: func(ctx context.Context, claims runtoken.Claims, lifetime time.Duration) (string, error) {
				credentials, err := keeper.Renew(ctx, claims, lifetime)
				return credentials.ModelToken, err
			},
		}
	}
	return k
}

func newObjects(getenv func(string) string) *s3.Client {
	return service.Objects(getenv("S3_ENDPOINT"), getenv("S3_ACCESS_KEY"), getenv("S3_SECRET_KEY"))
}

// newGates is a variable only for a test, which does not want to wait for the
// real ones at each step.
var newGates = func(store agentrun.Postgres, sandboxes sandbox.Provider) bugfix.Gates {
	reports := gates.Postgres{Pool: store.Pool, Objects: store.Objects, Bucket: agentrun.Bucket}
	known := packages.Mirror{Address: cmp.Or(os.Getenv("PACKAGE_MIRROR"), "package-mirror:8080")}
	return flowGates{&gates.Runner{Version: version(), Sandboxes: sandboxes, Store: reports, Packages: known}, reports}
}

// definitionFiles is a variable only for a test, which runs another pipeline.
var definitionFiles fs.FS = definitions.Files

// interceptors are only for a test, which kills the worker at chosen points.
var interceptors []interceptor.WorkerInterceptor

// sandboxes connects the flow to the sandboxes, and keeps removing those of
// steps that no longer run. Without SANDBOX_NAMESPACE this worker has none, and
// the flow gives its runs to a person.
func sandboxes(ctx context.Context, store agentrun.Postgres, flow *bugfix.Activities, interval time.Duration) error {
	place, err := newPlace(ctx, os.Getenv)
	if err != nil || place == nil {
		return err
	}
	provider := place.provider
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
	address := func(name string) string { return fmt.Sprintf("http://%s:%d", name, place.ports[name]) }
	flow.Runner = &agentrun.Runner{
		Version: version(), Sandboxes: provider, Executors: executors, Store: store, Gateway: address("model-gateway"),
	}
	if place.ports["agentgateway"] != 0 {
		flow.Runner.ToolGateway = address("agentgateway") + "/mcp"
	} else {
		log.Print("agentgateway is not in SANDBOX_SERVICES, so agents work without the tools that their definitions name")
	}
	flow.Gates = newGates(store, provider)
	if _, flow.Mirror = place.ports[sandbox.PackageMirror]; !flow.Mirror {
		log.Print("package-mirror is not in SANDBOX_SERVICES, so no run can pull packages")
	}
	flow.SandboxForgejo = address("forgejo")
	flow.Images = place.snapshots
	go func() {
		for ; ; time.Sleep(cmp.Or(interval, runcreds.SweepInterval)) {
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
