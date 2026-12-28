package bugfix

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"

	"tada/internal/agentrun"
	"tada/internal/agentrunner"
	"tada/internal/backlog"
	"tada/internal/definition"
	"tada/internal/environment"
	"tada/internal/executor"
	"tada/internal/gen/db"
	"tada/internal/gitclone"
	"tada/internal/pg"
	"tada/internal/platformconfig"
	"tada/internal/promotion"
	"tada/internal/redact"
	findings "tada/internal/review" // a variable here is a review
	"tada/internal/runcontrol"
	"tada/internal/runcreds"
	"tada/internal/sandbox"
	"tada/internal/tracing"
)

// The names of the steps in the database.
const (
	stepBaseline  = "baseline"
	stepImplement = "implement"
	stepCommit    = "commit"
	stepGates     = "gates"
	stepDeliver   = "deliver"
)

// Activities do the steps of a run. Each can be repeated at any point: it finds
// what an earlier call has done, and goes on.
type Activities struct {
	Pool    *pgxpool.Pool
	Objects *s3.Client
	Keeper  *runcreds.Keeper
	// Forgejo is its address for this worker, and Token that of
	// tada-bot. A sandbox gets neither.
	Forgejo, Token string
	// SandboxForgejo is the same Forgejo as a sandbox reaches it.
	SandboxForgejo string

	// Runner has no Issuer. Nil in a worker without sandboxes: a run then goes
	// to a person.
	Runner *agentrun.Runner
	Images Snapshots
	Gates  Gates
	// Mirror: the sandboxes of this worker can reach the package mirror. Without
	// it, no run pulls packages, whatever its person may do.
	Mirror bool
	// Definitions are those that the workflow Pipeline runs.
	Definitions *definition.Set
	// Used returns the definitions of a pipeline, for the manifest of a run. Nil
	// if nobody wants to know.
	Used func(ctx context.Context, pipeline string) ([]agentrun.Definition, error)
}

// Snapshots finds the environments of repositories. environment.Images and
// environment.Registry do it.
type Snapshots interface {
	// Latest returns environment.ErrNoSnapshot if there is none.
	Latest(ctx context.Context, name string) (environment.Snapshot, error)
	Open(ctx context.Context, image string) (environment.Snapshot, error)
}

func ended() error {
	return temporal.NewNonRetryableApplicationError("the run has ended", runEnded, nil)
}

func isPerson(err error) bool {
	var known *temporal.ApplicationError
	return errors.As(err, &known) && known.Type() == needsPerson
}

// hopeless gives the run to a person at once if the sandbox server cannot take
// its sandbox, because trying again cannot help: the server must pass the proof
// first, which can also change during a run, or it is too small.
func hopeless(err error) error {
	if errors.Is(err, sandbox.ErrTooLarge) {
		return person("no sandbox can start: %v. Lower the limits in definitions/environments, or use a larger server", err)
	}
	if errors.Is(err, sandbox.ErrUnproven) {
		return person("%v, so no sandbox starts there. Run `pilot proof` (docs/runbooks/set-up-pilot.md), then start the run again", sandbox.ErrUnproven)
	}
	return err
}

var errEnded = errors.New("the run has ended")

// guard does work while the run is active. It tells Temporal that this worker
// lives. When somebody stops the run, it ends the work and removes the sandbox.
func (a *Activities) guard(ctx context.Context, run uuid.UUID, work func(context.Context) error) error {
	return a.while(ctx, func(ctx context.Context) (bool, error) { return db.New(a.Pool).IsRunActive(ctx, pg.UUID(run)) }, ended(), work)
}

// while does work as long as active says so. Otherwise it returns stopped.
func (a *Activities) while(ctx context.Context, active func(context.Context) (bool, error), stopped error, work func(context.Context) error) error {
	guarded, cancel := context.WithCancelCause(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			activity.RecordHeartbeat(ctx)
			if goesOn, err := active(guarded); err == nil && !goesOn {
				cancel(errEnded)
				return
			}
			select {
			case <-guarded.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}()
	err := work(guarded)
	cancel(nil)
	<-done
	if err == nil || ctx.Err() != nil {
		return err
	}
	// Also when the work noticed it first, such as without credentials.
	if goesOn, failed := active(ctx); failed != nil || goesOn {
		return err
	}
	a.sweep(ctx)
	return stopped
}

// sweep removes the sandboxes of steps that have ended. The worker does the same
// often, so a problem here is not one of the run.
func (a *Activities) sweep(ctx context.Context) {
	if a.Runner == nil {
		return
	}
	limited, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if _, err := agentrun.Sweep(limited, a.Runner.Sandboxes, a.Runner.Store); err != nil {
		log.Printf("sweep after a run: %v", err)
	}
}

// step does work in a step of the run, which it makes if it does not exist. The
// work ends the step; only for a problem for a person, step does.
func (a *Activities) step(ctx context.Context, name string, in StepInput, work func(ctx context.Context, step uuid.UUID, run db.GetRunRow) error) error {
	return a.guard(ctx, in.Run, func(ctx context.Context) error {
		q := db.New(a.Pool)
		run, err := q.GetRun(ctx, pg.UUID(in.Run))
		if err != nil {
			return err
		}
		if err := q.CreateStep(ctx, db.CreateStepParams{Name: name, Attempt: int32(in.Attempt), RunID: pg.UUID(in.Run)}); err != nil { //nolint:gosec // small
			return err
		}
		step, err := a.find(ctx, in.Run, name, in.Attempt)
		if err != nil {
			return err
		}
		ctx, end := tracing.Step(ctx, in.Run, step.ID.Bytes, "worker: "+name, attribute.Int("attempt", int(activity.GetInfo(ctx).Attempt)))
		err = hopeless(work(ctx, step.ID.Bytes, run))
		end(err)
		if isPerson(err) {
			return errors.Join(err, a.endStep(ctx, step.ID.Bytes, "failed", err.Error()))
		}
		return err
	})
}

func (a *Activities) find(ctx context.Context, run uuid.UUID, name string, attempt int) (db.FindStepRow, error) {
	step, err := db.New(a.Pool).FindStep(ctx, db.FindStepParams{RunID: pg.UUID(run), Name: name, Attempt: int32(attempt)}) //nolint:gosec // small
	if err != nil {
		err = fmt.Errorf("step %s %d: %w", name, attempt, err)
	}
	return step, err
}

func (a *Activities) endStep(ctx context.Context, step uuid.UUID, status, reason string) error {
	return db.New(a.Pool).EndStep(ctx, db.EndStepParams{ID: pg.UUID(step), Status: status, EndReason: pg.Text(shorten(redact.Text(reason, nil), 2000))})
}

// remote is a branch on Forgejo, with the rights of tada-bot.
func (a *Activities) remote(repository, branch string) gitclone.Remote {
	return gitclone.Remote{URL: a.Forgejo + "/" + repository + ".git", Branch: branch, User: "tada-bot", Token: a.Token}
}

// clone makes a repository of our own for one call. Nothing of it is used twice.
func (a *Activities) clone(ctx context.Context, remotes ...gitclone.Remote) (*gitclone.Clone, string, func(), error) {
	dir, err := os.MkdirTemp("", "tada-clone-")
	if err != nil {
		return nil, "", nil, err
	}
	remove := func() { _ = os.RemoveAll(dir) }
	c, err := gitclone.Open(ctx, dir, remotes...)
	if err == nil {
		for i, remote := range remotes {
			if _, err = c.Fetch(ctx, remote, fmt.Sprintf("refs/tada/%d", i)); err != nil {
				break
			}
		}
	}
	if errors.Is(err, gitclone.ErrRefused) {
		err = person("the git data of the repository is refused: %v", err)
	}
	if err != nil {
		remove()
		return nil, "", nil, err
	}
	return c, dir, remove, nil
}

func point(ctx context.Context, c *gitclone.Clone, commit string) (Point, error) {
	read, err := c.Read(ctx, commit)
	return Point{Commit: read.Hash, Tree: read.Tree}, err
}

// Start decides what the run works on, and says that it runs.
func (a *Activities) Start(ctx context.Context, run uuid.UUID) (plan Plan, err error) {
	ctx, end := tracing.Run(ctx, run, "worker: start")
	defer func() { end(err) }()
	err = a.guard(ctx, run, func(ctx context.Context) error {
		q := db.New(a.Pool)
		row, err := q.GetRun(ctx, pg.UUID(run))
		if err != nil {
			return err
		}
		pipeline, snapshot, err := a.fit(ctx, row)
		if err != nil {
			return err
		}
		plan.Image = snapshot.Image
		used, err := a.used(ctx, pipeline.Name)
		if err != nil {
			return err
		}
		if at := slices.IndexFunc(used, isPipeline); at >= 0 {
			plan.Pipeline = &used[at]
		}
		if plan.Base, err = a.main(ctx, row.StagingName); err != nil {
			return err
		}
		f, err := followupOf(ctx, q, run)
		if err != nil {
			return err
		}
		if f != nil {
			if err := a.startAt(ctx, run, row, &plan); err != nil {
				return err
			}
		}
		plan.Product = plan.Base.Commit
		base, err := q.BeginRun(ctx, db.BeginRunParams{ID: pg.UUID(run), BaseCommit: plan.Base.Commit})
		if err != nil {
			return err
		}
		if base.String != plan.Base.Commit {
			return errors.New("another worker has started this run")
		}
		plan.Typed = true
		return runcontrol.LimitRun(ctx, a.Pool, run, pipeline.Budget)
	})
	return plan, err
}

// used returns the definitions for the manifest. A version that somebody changed
// in Postgres goes to a person at once, because trying again cannot help.
func (a *Activities) used(ctx context.Context, pipeline string) ([]agentrun.Definition, error) {
	if a.Used == nil {
		return nil, nil
	}
	used, err := a.Used(ctx, pipeline)
	if errors.Is(err, platformconfig.ErrChanged) {
		return nil, person("%v. See docs/runbooks/platform-config.md", err)
	}
	return used, err
}

// usedBy is used for a step. This worker can be newer than the run, which keeps
// its pipeline.
func (a *Activities) usedBy(ctx context.Context, settings Settings, in StepInput) ([]agentrun.Definition, error) {
	used, err := a.used(ctx, settings.pipeline())
	if err != nil {
		return nil, err
	}
	if at := slices.IndexFunc(used, isPipeline); at >= 0 && in.Plan.Pipeline != nil {
		used[at] = *in.Plan.Pipeline
	}
	return used, nil
}

func isPipeline(d agentrun.Definition) bool { return d.Kind == "pipeline" }

func (a *Activities) supports(settings Settings) error {
	if a.Runner == nil {
		return person("this installation cannot run agents yet, because it has no sandboxes")
	}
	each := []Settings{settings}
	for _, role := range slices.Sorted(maps.Keys(settings.Models)) {
		own, err := settings.of(role)
		if err != nil {
			return err
		}
		each = append(each, own)
	}
	for _, s := range each {
		at := slices.IndexFunc(a.Runner.Executors, func(e executor.Executor) bool { return e.Name() == s.Executor })
		if at < 0 {
			return person("there is no agent with the name %s", s.Executor)
		}
		if !a.Runner.Executors[at].Supports(s.Model) {
			return person("the agent %s was not tried with the model %s", s.Executor, s.Model)
		}
	}
	return nil
}

// environmentOf returns the name of the environment of a product, owner/name.
func environmentOf(product string) (string, error) {
	_, short, _ := strings.Cut(product, "/")
	for _, name := range environment.Names() {
		spec, err := environment.Load(name)
		if err != nil {
			return "", err
		}
		if spec.Repository == "https://github.com/"+product || strings.HasPrefix(product, "acme/") && spec.Repository == "fixture:"+short {
			return name, nil
		}
	}
	return "", fmt.Errorf("no file in definitions/environments is for %s", product)
}

// main is the copy of the product's main on Forgejo, which integrations keeps up
// to date. Every run begins there, and none on the change of another.
func (a *Activities) main(ctx context.Context, repository string) (Point, error) {
	c, _, remove, err := a.clone(ctx, a.remote(repository, mainBranch))
	if errors.Is(err, gitclone.ErrNoBranch) {
		return Point{}, person("the repository %s has no branch main on Forgejo; integrations copies it from the product", repository)
	}
	if err != nil {
		return Point{}, err
	}
	defer remove()
	return point(ctx, c, "refs/tada/0")
}

// onMain refuses a base that is not in the main of the product: that of a run
// from before every change stood alone, or from before the product's history was
// rewritten. main is a commit or a ref in the clone.
func onMain(ctx context.Context, c *gitclone.Clone, base, main string) error {
	is, err := c.IsAncestor(ctx, base, main)
	var failed *gitclone.Error
	if errors.As(err, &failed) && failed.Code == 128 {
		err = nil // the clone does not have the commit at all
	}
	if err == nil && !is {
		err = person("the run did not begin on the main of the product as it is now, so its change cannot stand alone; start a new run")
	}
	return err
}

// Baseline records how the tests go without the change.
func (a *Activities) Baseline(ctx context.Context, in StepInput) error {
	return a.step(ctx, stepBaseline, in, func(ctx context.Context, step uuid.UUID, run db.GetRunRow) error {
		change, remove, err := a.change(ctx, step, run, in)
		if err != nil {
			return err
		}
		defer remove()
		broken, err := a.Gates.Baseline(ctx, change)
		if err == nil && broken != "" {
			err = person("main does not pass its own checks, so nothing can be compared with it: %s", shorten(broken, 1500))
		}
		return err
	})
}

// change makes the clone for the gates. They judge the change on the main that it
// was made on.
func (a *Activities) change(ctx context.Context, step uuid.UUID, run db.GetRunRow, in StepInput) (Change, func(), error) {
	remotes := []gitclone.Remote{a.remote(run.StagingName, mainBranch)}
	if in.Head != in.Plan.Base {
		remotes = append(remotes, a.remote(run.StagingName, runcreds.Branch(in.Run)))
	}
	c, dir, remove, err := a.clone(ctx, remotes...)
	if err != nil {
		return Change{}, nil, err
	}
	change := Change{Step: step, Clone: dir, Base: in.Plan.Base.Commit, Commit: in.Head.Commit, Pull: a.pulls(run)}
	if err = onMain(ctx, c, change.Base, "refs/tada/0"); err == nil {
		change.Snapshot, err = a.Images.Open(ctx, in.Plan.Image)
	}
	if err != nil {
		remove()
		return Change{}, nil, err
	}
	return change, remove, nil
}

func conflict(files []string) error {
	return person("the change does not fit on the main of now; both changed %s", shorten(fmt.Sprintf("%q", files), 1500))
}

// Implement lets the agent work. There is one sandbox for each step, also when
// this worker dies and another one goes on.
func (a *Activities) Implement(ctx context.Context, in StepInput) (outcome agentrun.Outcome, err error) {
	err = a.step(ctx, cmp.Or(in.Name, stepImplement), in, func(ctx context.Context, step uuid.UUID, run db.GetRunRow) error {
		expensive, err := a.expensive(ctx, in, step, run)
		if err != nil {
			return err
		}
		if expensive != "" {
			outcome = agentrun.Outcome{Reason: agentrun.OverLimit, Detail: expensive}
			return a.endStep(ctx, step, "failed", expensive)
		}
		settings, err := parseSettings(run.Settings)
		if err != nil {
			return err
		}
		snapshot, err := a.Images.Open(ctx, in.Plan.Image)
		if err != nil {
			return err
		}
		instructions, err := a.contextFiles(ctx, run.StagingName, in.Plan.Product)
		if err != nil {
			return err
		}
		agent, prompt, err := a.agentOf(in)
		if err != nil {
			return err
		}
		// From here on those of this step, for its token and its manifest.
		if settings, err = settings.of(agent.Role); err != nil {
			return err
		}
		texts, ended, err := a.inputs(ctx, in, step, run, agent)
		if err != nil {
			return err
		}
		guides := a.Definitions.GuidesOf(agent)
		var text string
		if !ended {
			if text, err = wholeTask(prompt, texts, guides, in.Unfinished); err != nil {
				return err
			}
		}
		limits, err := a.limits(ctx, in, step, run, agent)
		if err != nil {
			return err
		}
		used, err := a.usedBy(ctx, settings, in)
		if err != nil {
			return err
		}
		runner := *a.Runner
		tools := agent.Tools
		if runner.ToolGateway == "" { // the worker says so when it starts
			tools = nil
			if plans(settings.Pipeline) {
				return person("this installation has no gateway for the tools of agents, and without one no agent can store a plan or change it")
			}
		}
		var keep func(context.Context, []byte) (string, error)
		var plan *agentrun.Plan
		outputTool := ""
		if settings.Pipeline == backlog.Rework {
			outputTool = stepTools[0]
		} else if settings.Pipeline == backlog.Planner {
			outputTool = planTool
		} else if in.Plan.Typed {
			keep = func(ctx context.Context, patch []byte) (string, error) {
				return a.keepDiff(ctx, in, step, run.StagingName, patch, "")
			}
			// The workflow BugFix, which names no agent, only knows a change.
			if in.Definition != "" && slices.Contains(agent.Outputs, definition.Plan) {
				only, err := db.New(a.Pool).FixOnlyPlan(ctx, db.FixOnlyPlanParams{ID: pg.UUID(step), May: in.Awaits && in.Head == in.Plan.begins() && in.From == ""})
				if err != nil {
					return err
				}
				plan = a.planOf(in, step, only)
				if only || asksInPlan(in, run.Mode) {
					tools = without(tools, askTool)
				}
			}
		}
		runner.Issuer = issuer{a.Keeper, settings, in.Run, limits.time + 10*time.Minute, tools}
		stop := a.stopForHold(ctx, step)
		defer stop()
		outcome, err = runner.Run(ctx, agentrun.Attempt{
			Step: step, Executor: settings.Executor, Model: settings.Model, GatewayMode: settings.GatewayMode, DataLevel: run.DataLevel, Definitions: used,
			Environment: agentrun.Environment{
				Spec: snapshot.Sandbox(limits.time, a.pulls(run) && agent.Sandbox.Egress.Packages), Hash: snapshot.SHA256(), Copy: environment.Checkout,
				Prepare: func(ctx context.Context, sandboxes sandbox.Provider, id string) error {
					if err := environment.Prepare(ctx, sandboxes, id, snapshot); err != nil {
						return err
					}
					return putGuides(ctx, sandboxes, id, guides)
				},
			},
			Repository: a.SandboxForgejo + "/" + run.StagingName + ".git", Commit: in.Head.Commit, Branch: "work",
			Context: instructions, Task: text, Tools: tools, Keep: keep, Plan: plan, OutputTool: outputTool,
			MaxSteps: limits.calls, MaxTime: limits.time, MaxQuiet: limits.quiet, Until: run.Deadline.Time,
		})
		if err != nil {
			return err
		}
		if err := a.markPaused(ctx, step, &outcome); err != nil {
			return err
		}
		outcome.Detail = shorten(outcome.Detail, 1500)
		if outcome.Reason != agentrun.Finished && outcome.Patch != "" && !outcome.Paused {
			outcome.Detail += "; what it changed is kept: `orchestrator-worker patch " + in.Run.String() + "` shows it"
		}
		return nil
	})
	return outcome, err
}

// asksInPlan says that an agent has no tool to ask: that ends the run, and a question
// in its plan does not, or is for the people on the pull request.
func asksInPlan(in StepInput, mode string) bool {
	return in.Awaits && mode == backlog.ModeManual || in.Plan.Head != nil
}

func wholeTask(prompt definition.Prompt, texts map[definition.Artifact]string, guides []definition.Guide, unfinished bool) (string, error) {
	text, err := task(prompt, texts)
	if err != nil {
		return "", person("%v", err)
	}
	if text += guidesText(guides); unfinished {
		text += unfinishedText
	}
	return text, nil
}

// expensive says why no other try begins after what the run has cost already, or
// nothing. The first try, and an agent that works, go on.
func (a *Activities) expensive(ctx context.Context, in StepInput, step uuid.UUID, run db.GetRunRow) (string, error) {
	if in.From == "" {
		return "", nil
	}
	if record, err := a.Runner.Store.Get(ctx, step); err == nil && (record.Ended || !record.Created.IsZero()) {
		return "", nil
	} else if err != nil && !errors.Is(err, agentrun.ErrNotRunning) {
		return "", err
	}
	return runcontrol.Expensive(ctx, db.New(a.Pool), run.CostMicroeuro)
}

func without(tools []string, one string) []string {
	return slices.DeleteFunc(slices.Clone(tools), func(tool string) bool { return tool == one })
}

// pulls says whether a run may pull packages: its person had the right when it
// began (ADR-0021).
func (a *Activities) pulls(run db.GetRunRow) bool { return a.Mirror && run.PullPackages }

// issuer gives a step its credentials. They never leave the activity.
type issuer struct {
	keeper   *runcreds.Keeper
	settings Settings
	run      uuid.UUID
	lifetime time.Duration
	tools    []string
}

// Credentials implements agentrun.Issuer.
func (i issuer) Credentials(ctx context.Context, step uuid.UUID) (agentrun.Credentials, error) {
	claims := i.settings.claims(i.run, step)
	claims.Tools = i.tools
	c, err := i.keeper.Issue(ctx, claims, i.lifetime)
	return agentrun.Credentials{ModelToken: c.ModelToken, ToolToken: c.ToolToken, GitUser: c.ForgejoUser, GitToken: c.ForgejoToken}, err
}

// contextFiles returns the instructions for agents as they are in the product,
// and not as the change of the run has them (threat T02).
func (a *Activities) contextFiles(ctx context.Context, repository, product string) (map[string]string, error) {
	c, _, remove, err := a.clone(ctx, a.remote(repository, mainBranch))
	if err != nil {
		return nil, err
	}
	defer remove()
	all, err := c.List(ctx, product)
	if err != nil {
		return nil, err
	}
	files, total := map[string]string{}, 0
	for _, file := range all {
		// A link is not content, and what it points to has its own name.
		if !agentrunner.IsContext(file.Path) || !strings.HasPrefix(file.NewMode, "100") {
			continue
		}
		content, err := c.Content(ctx, file, 256<<10)
		if err != nil {
			return nil, person("the instructions for agents in %q cannot be used: %v", file.Path, err)
		}
		files[file.Path] = content
		if total += len(content); total > 1<<20 {
			return nil, person("the instructions for agents are larger than 1 MB")
		}
	}
	return files, nil
}

// feedback is what the last try did wrong, or nothing at the first one. Only for
// a run from before TASK-21.26; the others read gate-results.
func (a *Activities) feedback(ctx context.Context, in StepInput) (string, error) {
	if in.From == "" {
		return "", nil
	}
	step, err := a.find(ctx, in.Run, in.From, in.Source)
	if err != nil {
		return "", err
	}
	if in.From == stepCommit {
		return step.EndReason.String, nil
	}
	return a.Gates.Feedback(ctx, step.ID.Bytes)
}

// protectedFile is how Forgejo says that the rule of the branch forbids a file.
var protectedFile = regexp.MustCompile(`protected from changing file (.+)`)

// Commit puts the patch of the agent on the branch of the run. The same patch
// always gives the same commit, so a second call cannot make another one.
func (a *Activities) Commit(ctx context.Context, in StepInput) (committed Committed, err error) {
	err = a.step(ctx, stepCommit, in, func(ctx context.Context, step uuid.UUID, run db.GetRunRow) error {
		patch, err := a.patch(ctx, in)
		if err != nil {
			return err
		}
		branch := a.remote(run.StagingName, runcreds.Branch(in.Run))
		c, dir, remove, err := a.clone(ctx, branch)
		if err != nil {
			return err
		}
		defer remove()
		commit, err := write(ctx, c, in, patch)
		if large, ok := errors.AsType[*gitclone.TooLargeError](err); ok {
			if in.Handed {
				committed.Refused = shorten("The change is too large: "+strings.Join(large.Problems, " "), 1900)
				return a.refuseHanded(ctx, in, step, run, committed.Refused)
			}
			// Like the gate for changed files, which looks at all tries together.
			committed.Refused = shorten("Your last change was not taken, so make it again without this problem: "+strings.Join(large.Problems, " ")+
				" Leave out what can be built or downloaded again. If such a file has to be there, say so at the end, and a person adds it.", 3000)
			if err := a.keepRefusal(ctx, in, step, commit.Tree, changeSize, committed.Refused); err != nil {
				return err
			}
			return a.endStep(ctx, step, "failed", committed.Refused)
		}
		if errors.Is(err, gitclone.ErrRefused) && in.Handed {
			committed.Refused = shorten(fmt.Sprintf("tada cannot take the change: %v", err), 1900)
			return a.refuseHanded(ctx, in, step, run, committed.Refused)
		}
		if errors.Is(err, gitclone.ErrRefused) && in.Unfinished {
			// A pause stopped the agent at any moment, so nobody has to look.
			committed.Refused = shorten(fmt.Sprintf("The work so far could not be kept when the run was paused, so begin again. The reason: %v", err), 3000)
			if err := a.keepRefusal(ctx, in, step, in.Head.Tree, unusablePatch, committed.Refused); err != nil {
				return err
			}
			return a.endStep(ctx, step, "failed", committed.Refused)
		}
		if errors.Is(err, gitclone.ErrRefused) {
			return person("the work of the agent is refused: %v", err)
		}
		if err != nil {
			return err
		}
		if committed.Refused, err = a.refuseMarks(ctx, c, in, step, run, commit); err != nil || committed.Refused != "" {
			return err
		}
		tip, err := c.Resolve(ctx, "refs/tada/0")
		if err != nil {
			return err
		}
		switch tip {
		case commit.Commit: // by an earlier call
		case in.Head.Commit:
			err := a.push(ctx, in, step, run, dir, branch, commit.Commit)
			if failed, ok := errors.AsType[*gitclone.Error](err); ok {
				if found := protectedFile.FindStringSubmatch(failed.Stderr); found != nil && in.Handed {
					committed.Refused = shorten("No run may change the file "+strings.TrimSpace(found[1])+". Undo the change to it, or make it in a pull request of your own.", 500)
					return a.refuseHanded(ctx, in, step, run, committed.Refused)
				} else if found != nil {
					committed.Refused = shorten("No agent may change the file "+strings.TrimSpace(found[1])+". Undo the change to it.", 500)
					if err := a.keepRefusal(ctx, in, step, commit.Tree, protectedFiles, committed.Refused); err != nil {
						return err
					}
					return a.endStep(ctx, step, "failed", committed.Refused)
				}
			}
			if errors.Is(err, gitclone.ErrMoved) {
				return person("the branch of the run has commits that tada did not make")
			}
			if err != nil {
				return err
			}
		default:
			return person("the branch of the run has commits that tada did not make")
		}
		committed.Head = commit
		if in.Handed {
			if err := db.New(a.Pool).SetLanded(ctx, pg.UUID(in.Run)); err != nil {
				return err
			}
		}
		return a.endStep(ctx, step, "succeeded", "")
	})
	return committed, err
}

// push uses credentials that can change this branch only.
func (a *Activities) push(ctx context.Context, in StepInput, step uuid.UUID, run db.GetRunRow, dir string, branch gitclone.Remote, commit string) error {
	settings, err := parseSettings(run.Settings)
	if err != nil {
		return err
	}
	own, err := a.Keeper.Issue(ctx, settings.claims(in.Run, step), 10*time.Minute)
	if err != nil {
		return err
	}
	branch.User, branch.Token = own.ForgejoUser, own.ForgejoToken
	c, err := gitclone.Open(ctx, dir, branch)
	if err != nil {
		return err
	}
	return c.Push(ctx, branch, commit)
}

func write(ctx context.Context, c *gitclone.Clone, in StepInput, patch []byte) (Point, error) {
	head, err := c.Read(ctx, in.Head.Commit)
	if err != nil {
		return Point{}, err
	}
	tree, err := c.Apply(ctx, head.Hash, patch)
	if err != nil {
		return Point{}, err
	}
	if tree == head.Tree {
		return Point{}, fmt.Errorf("%w: the patch changes nothing", gitclone.ErrRefused)
	}
	// No text of the agent, which could imitate another message.
	message := fmt.Sprintf("Change of run %s, try %d", in.Run, in.Source)
	if in.Handed {
		message = fmt.Sprintf("Change of a person in run %s, hand-back %d", in.Run, in.Source)
	}
	commit, err := c.Write(ctx, tree, message, head.Date, head.Date, head.Hash)
	if err != nil {
		return Point{}, err
	}
	return Point{Commit: commit, Tree: tree}, c.Check(ctx, head.Hash, commit)
}

// patch reads what the agent has left, and compares it with the hash in its name.
func (a *Activities) patch(ctx context.Context, in StepInput) ([]byte, error) {
	if in.Handed {
		_, patch, err := a.handedPatch(ctx, in.Run)
		return patch, err
	}
	step, err := a.find(ctx, in.Run, in.From, in.Source)
	if err != nil {
		return nil, err
	}
	record, err := a.Runner.Store.Get(ctx, step.ID.Bytes)
	if err != nil {
		return nil, err
	}
	object, err := a.Objects.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(agentrun.Bucket), Key: aws.String(record.Outcome.Patch)})
	if err != nil {
		return nil, fmt.Errorf("read the patch: %w", err)
	}
	defer func() { _ = object.Body.Close() }()
	const most = 32 << 20 // the sandbox gives at most 20 MB
	patch, err := io.ReadAll(io.LimitReader(object.Body, most))
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(patch); !strings.HasSuffix(record.Outcome.Patch, "/"+hex.EncodeToString(sum[:])+".patch") {
		return nil, errors.New("the patch is not the one that was stored")
	}
	return patch, nil
}

// Judge runs the gates.
func (a *Activities) Judge(ctx context.Context, in StepInput) (verdict Verdict, err error) {
	err = a.step(ctx, cmp.Or(in.Name, stepGates), in, func(ctx context.Context, step uuid.UUID, run db.GetRunRow) error {
		plan, work, err := a.plan(ctx, in, step, run)
		if err != nil {
			return err
		}
		change, remove, err := a.change(ctx, step, run, in)
		if err != nil {
			return err
		}
		defer remove()
		change.Plan, change.Work, change.Last, change.Tiers = plan, work, in.Last, in.Tiers
		if verdict, err = a.Gates.Judge(ctx, change); err != nil {
			return err
		}
		verdict.Summary = shorten(verdict.Summary, 1500)
		return nil
	})
	return verdict, err
}

// Deliver makes the end of the run's branch its change, with what a person sees
// before the decision. It publishes nothing: the branch is there already. After
// the last try, a change that is not good enough is only delivered if it becomes a
// draft.
func (a *Activities) Deliver(ctx context.Context, in StepInput) (delivery Delivery, err error) {
	err = a.step(ctx, stepDeliver, in, func(ctx context.Context, step uuid.UUID, run db.GetRunRow) error {
		if len(in.Plan.Conflict) > 0 { // Commit has refused it before, except what a pause or a person left
			if left, err := a.stillInConflict(ctx, in); err != nil {
				return err
			} else if left != "" {
				return person("%s", left)
			}
		}
		explanation, note, err := a.words(ctx, in.Run, cmp.Or(in.Agent, stepImplement))
		if err != nil {
			return err
		}
		found, err := a.Gates.Findings(ctx, in.Run, in.Tree)
		if err != nil {
			return err
		}
		review, err := a.reviewed(ctx, in, step)
		if err != nil {
			return err
		}
		if in.Handed && explanation != "" {
			explanation += "\n\n(A person changed the code after this, so it can be out of date.)"
		}
		evidence, err := a.describe(ctx, in, run, explanation)
		if err != nil {
			return err
		}
		evidence.Note, evidence.Dependencies, evidence.TestIntegrity = note, found.Dependencies, found.TestIntegrity
		evidence.Criteria = criteriaOf(found.Criteria, review)
		results, err := a.results(ctx, in)
		if err != nil {
			return err
		}
		required, verdict, err := a.required(in, run, found, review, unaccepted(results, review))
		if err != nil {
			return err
		}
		var missing, not []string
		if in.Plan.Head == nil { // the pull request of a follow-up is there already, so what did not pass needs a person
			if missing, not, err = promotion.Draft(ctx, db.New(a.Pool), in.Run, required, in.Tree, verdict, evidence); err != nil {
				return err
			}
		}
		if len(missing) > 0 && len(not) == 0 {
			if delivery.Draft = "tada could not finish the change, so it becomes a draft: " + strings.Join(missing, " "); in.Unready != "" {
				delivery.Draft += " " + in.Unready
			}
			delivery.Draft = shorten(redact.Text(delivery.Draft, nil), 1500)
		} else if in.Unready != "" {
			delivery = Delivery{}
			return a.endStep(ctx, step, "succeeded", "not a draft: "+strings.Join(not, "; "))
		}
		delivery.Staging = in.Head
		stored, err := required.Store()
		if err != nil {
			return err
		}
		tier, err := tierOf(in.Tree, found.Tier).Store()
		if err != nil {
			return err
		}
		notes, err := a.notes(ctx, in, step, run, found, review, results, unaccepted(results, review))
		if err != nil {
			return err
		}
		shown, err := notes.Store()
		if err != nil {
			return err
		}
		// First what the approver sees, so that no change waits without it.
		if err := evidence.Store(ctx, db.New(a.Pool), a.Objects, agentrun.Bucket, in.Run, step); err != nil {
			return err
		}
		if verdict == reviewPassed || verdict == reviewBlocked {
			if err := findings.Store(ctx, db.New(a.Pool), a.Objects, agentrun.Bucket, in.Run, step, review); err != nil {
				return err
			}
		}
		if err := db.New(a.Pool).SetStaging(ctx, db.SetStagingParams{
			ID: pg.UUID(in.Run), StagingCommit: pg.Text(delivery.Staging.Commit), StagingTree: pg.Text(delivery.Staging.Tree), Review: pg.Text(verdict), Requirements: stored, Notes: shown, Tier: tier,
		}); err != nil {
			return err
		}
		return a.endStep(ctx, step, "succeeded", "")
	})
	return delivery, err
}

// describe compares the change with the main that it was made on. The branch must
// have what the gates have seen.
func (a *Activities) describe(ctx context.Context, in StepInput, run db.GetRunRow, explanation string) (promotion.Evidence, error) {
	c, _, remove, err := a.clone(ctx, a.remote(run.StagingName, runcreds.Branch(in.Run)), a.remote(run.StagingName, mainBranch))
	if err != nil {
		return promotion.Evidence{}, err
	}
	defer remove()
	if err := onMain(ctx, c, in.Plan.Base.Commit, "refs/tada/1"); err != nil {
		return promotion.Evidence{}, err
	}
	head, err := point(ctx, c, "refs/tada/0")
	if err != nil {
		return promotion.Evidence{}, err
	}
	if head != in.Head {
		return promotion.Evidence{}, person("the branch of the run has commits that tada did not make")
	}
	if head.Tree != in.Tree {
		return promotion.Evidence{}, person("the gates judged the tree %s, and the branch of the run has %s", in.Tree, head.Tree)
	}
	return promotion.Describe(ctx, c, in.Plan.Base.Commit, head.Commit, explanation)
}

// words are those of the agent that made the change: its last message and its
// closing note, or nothing. The prompt asks for what the change does, with an
// example of before and after. Notes of earlier tries do not count, because they
// are about another change.
func (a *Activities) words(ctx context.Context, run uuid.UUID, agent string) (explanation string, note *backlog.ClosingNote, err error) {
	q := db.New(a.Pool)
	steps, err := q.ListSteps(ctx, pg.UUID(run))
	if err != nil {
		return "", nil, err
	}
	for _, step := range slices.Backward(steps) {
		if step.Name != agent || step.Status != "succeeded" {
			continue
		}
		text, err := q.GetLastAnswer(ctx, step.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return "", nil, err
		}
		note, err := backlog.NoteOf(ctx, q, step.ID.Bytes)
		// For another person than the one who gave the task, so no secrets.
		return redact.Text(text, nil), note, err
	}
	return "", nil, nil
}

// End ends a run in every way that it can end, also one that somebody has
// stopped already. Then nothing of it may stay: no step, no sandbox, no
// credentials, and no work item that waits for it.
func (a *Activities) End(ctx context.Context, e Ending) error {
	activity.RecordHeartbeat(ctx)
	var paused string
	var err error
	if e.With == "" {
		var as runcontrol.End
		switch {
		case e.Draft:
			as = runcontrol.Draft
		case e.TooHard:
			as = runcontrol.TooHard
		}
		paused, err = runcontrol.FinishAs(ctx, a.Pool, e.Run, e.Status, as, shorten(redact.Text(e.Reason, nil), 2000))
	} else {
		paused, err = a.endWith(ctx, e)
	}
	if err != nil {
		return err
	}
	if paused != "" {
		log.Printf("PAUSED %s", paused)
	}
	activity.RecordHeartbeat(ctx)
	a.sweep(ctx)
	if err := errors.Join(a.Keeper.End(ctx, e.Run), db.New(a.Pool).SetResumed(ctx, pg.UUID(e.Run))); err != nil {
		return err
	}
	return a.trace(ctx, e.Run)
}

// trace adds the run and its steps, to which the spans of all services belong.
func (a *Activities) trace(ctx context.Context, id uuid.UUID) error {
	q := db.New(a.Pool)
	run, err := q.GetRun(ctx, pg.UUID(id))
	if err != nil {
		return err
	}
	rows, err := q.ListSteps(ctx, pg.UUID(id))
	if err != nil {
		return err
	}
	past := func(id uuid.UUID, name, status string, from, to pgtype.Timestamptz) tracing.Past {
		return tracing.Past{ID: id, Name: name, Start: from.Time, End: to.Time, Failed: status == "failed", Attributes: []attribute.KeyValue{attribute.String("status", status)}}
	}
	var steps []tracing.Past
	for _, s := range rows {
		steps = append(steps, past(s.ID.Bytes, fmt.Sprintf("%s %d", s.Name, s.Attempt), s.Status, s.StartedAt, s.EndedAt))
	}
	tracing.Finish(ctx, past(id, "run", cmp.Or(run.Status, "unknown"), run.CreatedAt, run.EndedAt), steps)
	return nil
}
