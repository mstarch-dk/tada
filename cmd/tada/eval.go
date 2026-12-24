package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"gopkg.in/yaml.v3"

	"tada/definitions"
	"tada/internal/agentrun"
	"tada/internal/artifact"
	"tada/internal/definition"
	"tada/internal/environment"
	"tada/internal/evals"
	"tada/internal/executor"
	"tada/internal/executor/openhands"
	"tada/internal/gates"
	"tada/internal/gates/packages"
	"tada/internal/review"
	"tada/internal/runtoken"
	"tada/internal/sandbox/docker"
)

// evalFlags are of all the commands about suites. They do not ask the server:
// no service of tada may read a suite (ADR-0031).
type evalFlags struct {
	*flag.FlagSet
	fixtures *string
}

func newEvalFlags(name string) evalFlags {
	flags := flag.NewFlagSet("tada "+name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	return evalFlags{flags, flags.String("fixtures", "", "directory made by dev/fixtures/build.sh, for cases of a fixture")}
}

// open reads the suite that the arguments name. close removes the clones.
func (f evalFlags) open(ctx context.Context, args []string) (suite evals.Suite, runner *evals.Runner, remove func(), err error) {
	if err := f.Parse(args); err != nil {
		return suite, nil, nil, err
	}
	if f.NArg() != 1 {
		return suite, nil, nil, errors.New("want one directory with a suite")
	}
	if suite, err = evals.Load(f.Arg(0)); err != nil {
		return suite, nil, nil, err
	}
	if err := evals.CheckPrivate(ctx, suite); err != nil {
		return suite, nil, nil, err
	}
	dir, err := os.MkdirTemp("", "tada-eval-")
	if err != nil {
		return suite, nil, nil, err
	}
	return suite, &evals.Runner{
		Dir: dir, Fixtures: *f.fixtures,
		Snapshot: environment.Images{Host: os.Getenv("SANDBOX_HOST")}.At,
		Log:      func(format string, args ...any) { _, _ = fmt.Fprintf(stderr, format+"\n", args...) },
	}, func() { _ = os.RemoveAll(dir) }, nil
}

func evalSandboxes(ctx context.Context) (*docker.Provider, docker.Config, error) {
	config, ok, err := docker.FromEnv(os.Getenv)
	if err != nil {
		return nil, config, err
	}
	if !ok {
		return nil, config, errors.New("SANDBOX_NAMESPACE and the other variables of the sandboxes are not set; `make eval` sets them for the local stack")
	}
	provider, err := docker.New(ctx, config)
	return provider, config, err
}

// evalSnapshots prints the environments that a suite needs and that are not
// there, for dev/evals/run.sh.
func evalSnapshots(ctx context.Context, args []string) error {
	suite, runner, remove, err := newEvalFlags("eval snapshots").open(ctx, args)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	defer remove()
	seen := map[string]bool{}
	for _, c := range suite.Cases {
		line := c.Environment + " " + c.Commit
		if seen[line] {
			continue
		}
		seen[line] = true
		switch _, err := runner.Snapshot(ctx, c.Environment, c.Commit); {
		case errors.Is(err, environment.ErrNoSnapshot):
			printLine(line)
		case err != nil:
			return err
		}
	}
	return nil
}

func evalCheck(ctx context.Context, args []string) error {
	suite, runner, remove, err := newEvalFlags("eval check").open(ctx, args)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	defer remove()
	provider, _, err := evalSandboxes(ctx)
	if err != nil {
		return err
	}
	problems, err := runner.Check(ctx, suite, provider)
	if err != nil {
		return err
	}
	for _, problem := range problems {
		printLine(problem)
	}
	if len(problems) > 0 {
		return fmt.Errorf("%d of %d cases do not prove their verdict", len(problems), len(suite.Cases))
	}
	printLine(fmt.Sprintf("%d cases: every patch applies, and the guard checks prove the verdicts", len(suite.Cases)))
	return nil
}

func evalRun(ctx context.Context, args []string) error {
	flags := newEvalFlags("eval run")
	reviewer := flags.String("reviewer", "", "gates, an agent of definitions/agents such as agent:reviewer, or a file such as evals/reviewers/plain.yaml")
	mode := flags.String("mode", "", "for a reviewer with a model: live and record ask a provider, which costs money; fake and replay do not")
	repeats := flags.Int("repeats", 3, "how often each case is asked: an odd number")
	parallel := flags.Int("parallel", 2, "how many repeats run at the same time")
	scripts := flags.String("scripts", "", "for the mode fake: a file with the scripts for each case")
	replayOf := flags.String("replay-of", "", "for the mode replay: the id of the evaluation that was recorded")
	gatesOf := flags.String("gates-of", "", "for an agent: the id of an earlier evaluation whose gates judged the same patches, instead of running them again")
	recording := flags.String("save-recording", "", "for an agent and a public suite: write its answers to this file, for make test")
	findings := flags.Bool("findings", false, "show what the reviewer wrote about each case. Do not publish it for a private suite")
	details := flags.Bool("details", false, "show the answers for each case. Do not publish them for a private suite")
	suite, runner, remove, err := flags.open(ctx, args)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	defer remove()

	provider, config, err := evalSandboxes(ctx)
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, os.Getenv("MIGRATE_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	runner.Store = evals.Postgres{Pool: pool}

	agent, isAgent := strings.CutPrefix(*reviewer, "agent:")
	if !isAgent && (*gatesOf != "" || *recording != "") {
		return errors.New("-gates-of and -save-recording are only for an agent")
	}
	var recorder *evals.Recorder
	if *recording != "" {
		if recorder, err = evals.NewRecorder(suite); err != nil {
			return err
		}
	}
	e := evals.Evaluation{Version: version, Repeats: *repeats, Parallel: *parallel, Mode: *mode}
	switch {
	case isAgent:
		a, err := agentReview(agent, provider, config, pool)
		if err != nil {
			return err
		}
		if *gatesOf != "" {
			id, err := uuid.Parse(*gatesOf)
			if err != nil {
				return err
			}
			a.Gates = evals.Postgres{Pool: pool}.GateReports(gatesRunner(provider, pool).Store, id, suite)
		}
		if recorder != nil {
			a.Keep = recorder.Keep
		}
		e.Reviewer, e.CostLimit = a, int64(a.Agent.Budget.CostEUR*1e6)
	case *reviewer == "":
		return errors.New("which reviewer? tada eval run -h shows the flags")
	case *reviewer == "gates":
		e.Reviewer = evals.GatesOfPhase1{Runner: gatesRunner(provider, pool)}
	default:
		model, err := evals.LoadModelReview(*reviewer)
		if err != nil {
			return err
		}
		model.Sandboxes = provider
		model.Gateway = gatewayOf(config)
		model.Sign = signToken
		e.Reviewer, e.CostLimit = model, int64(model.CostLimit*1e6)
	}
	if *scripts != "" {
		data, err := os.ReadFile(*scripts)
		if err != nil {
			return err
		}
		if err := yaml.Unmarshal(data, &e.Scripts); err != nil {
			return fmt.Errorf("%s: %w", *scripts, err)
		}
	}
	if *replayOf != "" {
		if e.ReplayOf, err = uuid.Parse(*replayOf); err != nil {
			return err
		}
	}

	id, report, err := runner.Run(ctx, suite, e)
	if err != nil {
		return err
	}
	printLine(fmt.Sprintf("Evaluation %s: %s on %s, mode %s\n", id, e.Reviewer.Name(), suite.Name, cmp.Or(e.Mode, "none")))
	if *findings {
		printLine(report.Findings())
	}
	printLine(report.Text(*details))
	if recorder != nil {
		return recorder.Save(*recording, e.Reviewer, e.Mode)
	}
	return nil
}

func evalObjects() *s3.Client {
	return s3.New(s3.Options{
		BaseEndpoint: aws.String(os.Getenv("S3_ENDPOINT")), Region: "us-east-1", UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider(os.Getenv("S3_ACCESS_KEY"), os.Getenv("S3_SECRET_KEY"), ""),
	})
}

func gatesRunner(provider *docker.Provider, pool *pgxpool.Pool) *gates.Runner {
	return &gates.Runner{
		Version: version, Sandboxes: provider, Store: gates.Postgres{Pool: pool, Objects: evalObjects(), Bucket: agentrun.Bucket},
		// Only for a patch that adds a package.
		Packages: packages.Mirror{Address: cmp.Or(os.Getenv("PACKAGE_MIRROR"), "package-mirror:8080")},
	}
}

func signToken(lifetime time.Duration, claims runtoken.Claims) (string, error) {
	key, err := runtoken.ReadSigningKey(os.Getenv("RUN_TOKEN_KEY"))
	if err != nil {
		return "", err
	}
	return runtoken.Sign(key, runtoken.ModelGateway, lifetime, claims)
}

// agentReview is an agent of the definitions of this version, as a pipeline
// would run it.
func agentReview(name string, provider *docker.Provider, config docker.Config, pool *pgxpool.Pool) (*evals.AgentReview, error) {
	set, err := definition.Load(definitions.Files, definition.Known)
	if err != nil {
		return nil, err
	}
	agent, ok := set.Agents[name]
	if !ok {
		return nil, fmt.Errorf("there is no agent %q in definitions/agents", name)
	}
	if err := (&review.Reviewer{Agent: agent}).Check(); err != nil {
		return nil, err
	}
	store, objects := evals.Postgres{Pool: pool}, evalObjects()
	return &evals.AgentReview{
		Agent: agent, Prompt: set.Prompts[agent.Prompt],
		Runs: agentrun.Runner{
			Version: version, Sandboxes: provider, Executors: []executor.Executor{openhands.New(provider)},
			Store: agentrun.Postgres{Pool: pool, Objects: objects}, Gateway: gatewayOf(config),
		},
		Artifacts: &artifact.Store{Pool: pool, Objects: objects},
		Gates:     evals.GatesOfPhase1{Runner: gatesRunner(provider, pool)}.Report,
		About:     store.About, Broken: store.Broken, Sign: signToken,
	}, nil
}

func gatewayOf(config docker.Config) string {
	return fmt.Sprintf("http://model-gateway:%d", config.Services["model-gateway"].Port)
}
