// Package agentrun does one step of a run with an agent: one sandbox, one
// agent, one result. An executor says what its agent reported; this package
// decides what that was worth, and stores it.
package agentrun

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"tada/internal/executor"
	"tada/internal/modelgateway"
	"tada/internal/redact"
	"tada/internal/sandbox"
)

// Attempt is everything that decides a run, except credentials. The same step
// must always come with the same values.
type Attempt struct {
	// Step is a running step in the database. It is also the id of the sandbox,
	// so that there is never a second one.
	Step     uuid.UUID
	Executor string // the name of one of Runner.Executors

	Model       string
	GatewayMode string // as in the run token, for the manifest
	DataLevel   string
	Definitions []Definition // for the manifest

	Environment Environment

	// Repository is an address for git as the sandbox reaches it. Empty leaves
	// the copy of the environment as it is.
	Repository, Commit, Branch string
	// Context has AGENTS.md and the other files with instructions for agents,
	// by path, from main of the product and not from the branch (threat T02).
	Context map[string]string
	Task    string
	// Tools of the MCP gateway, as server/tool, for which Issuer gives a token.
	// None if Runner has no ToolGateway.
	Tools []string
	// Keep gets the change of an agent that has finished, while the step still
	// runs, so that it can write an artifact. Its answers are those of
	// Output.Take. Nil for nothing.
	Keep func(ctx context.Context, patch []byte) (problem string, err error)
	// Output is what the agent must leave instead of a change. Nil for a change.
	Output *Output
	// Plan is what the agent leaves next to its change, or instead of one. Nil for
	// none.
	Plan *Plan
	// OutputTool is the tool with which the agent stores its result instead of a
	// change, as server/tool. The caller looks whether it did. Empty for a change.
	OutputTool string

	MaxSteps  int           // calls of the model
	MaxAnswer int           // tokens of one answer; 0 for the default
	MaxTime   time.Duration // of the sandbox
	MaxQuiet  time.Duration // without an event of the agent; 0 for no limit
	Until     time.Time     // the end of the whole run; zero for none
}

// Output is a file that an agent writes, such as the findings of a review. What
// it changes in the repository is then thrown away.
type Output struct {
	File string // absolute, and outside the repository
	// Take checks and keeps the content while the step still runs, so that it can
	// write an artifact. After a crash it can be called again. A problem is the
	// fault of the agent, and an error is not.
	Take func(ctx context.Context, content []byte) (problem string, err error)
}

// maxFile is far above what a person can read.
const maxFile = 4 << 20

// Plan is a file in which the agent says what its change is about, or why there
// is none. It is read while the agent works, so that tada and not the agent says
// when something was written. Both functions get it without secrets, or nil and
// the problem if there is no file that can be read. After a crash they can be
// called again.
type Plan struct {
	File string // absolute, and outside the repository
	// Format says what to write. It goes into the instructions and not into the
	// task, which has texts of others and is shortened in the transcript.
	Format string
	// Seen gets what is in the file now and then, and always at the end of the
	// agent. The same content can come again.
	Seen func(ctx context.Context, content []byte, problem string) error
	// Take gets the last content and the change of an agent that has finished.
	// ended is how the run ends here without going on with the change, and empty
	// for a change. A failure is the fault of the agent, and an error is not.
	Take func(ctx context.Context, content []byte, problem string, patch []byte) (ended, failure string, err error)
}

// maxPlan is the size of a plan that a person still reads.
const maxPlan = 64 << 10

// Environment is the machine of an agent, without the agent.
type Environment struct {
	// Spec is completed by Runner: its command, home and workspace belong to
	// the agent. The image is named by digest and contains /opt/tada.
	Spec sandbox.Spec
	// Hash identifies what the environment was built from.
	Hash string
	// Copy is a directory of the sandbox with a checkout, or with what is
	// installed in one. It is the start of the workspace, and can be its place,
	// /workspace/repo, if Prepare puts it there. Empty for none.
	Copy string
	// Prepare finishes the sandbox before the workspace is made, such as by
	// unpacking what is installed. After a crash it is called again, so a second
	// call must do no harm, also while the agent works. Nil for nothing.
	Prepare func(ctx context.Context, sandboxes sandbox.Provider, id string) error
}

// Credentials belong to one step and end with it. The agent can read ModelToken
// and ToolToken.
type Credentials struct {
	ModelToken        string
	ToolToken         string // empty without Attempt.Tools
	GitUser, GitToken string // for Repository; used once, before the agent starts
}

// Issuer gives a step its credentials. internal/runcreds has them; internal/pipeline
// connects it. After a crash it is asked again, and an agent that runs keeps
// what it had: its run token stays valid until it expires.
type Issuer interface {
	Credentials(ctx context.Context, step uuid.UUID) (Credentials, error)
}

// Outcome of an attempt. Only Finished goes on to the gates, and it says
// nothing about the quality of the work.
type Outcome struct {
	Reason Reason
	Detail string // for people
	Patch  string // key in the bucket for artifacts; also there for some work that did not finish
	// Ended says how the plan of an agent that has finished ends the run without
	// going on with a change. Empty for a change.
	Ended string `json:",omitempty"`
	// Paused: the interrupt belongs to a pause of the run. internal/pipeline sets it.
	Paused bool `json:",omitempty"`
}

// Reason why an attempt ended.
type Reason string

// Values of Reason.
const (
	Finished     Reason = "finished"      // with a patch
	Interrupted  Reason = "interrupted"   // by a person
	OverLimit    Reason = "over_limit"    // steps, time or money
	Failed       Reason = "failed"        // the agent gave up, or only seems to have finished
	SandboxLimit Reason = "sandbox_limit" // memory or processes; perhaps the environment is too small
	SandboxLost  Reason = "sandbox_lost"  // not the fault of the agent
)

// NoProgress begins the detail of an attempt that ended because nothing happened,
// which says more about the model or the sandbox than about the work.
const NoProgress = "no progress"

// ErrNotRunning means that the step has no agent that works.
var ErrNotRunning = errors.New("the step has no running agent")

// Runner does attempts. Any number of workers can have one.
type Runner struct {
	Version   string // of tada
	Sandboxes sandbox.Provider
	Executors []executor.Executor
	Issuer    Issuer
	Store     Store
	Gateway   string // address of model-gateway in the sandbox
	// ToolGateway is the address of MCP at agentgateway in the sandbox. Empty in
	// an installation without it, where agents have no tools of tada.
	ToolGateway string
	// Poll is the time between two looks at the agent, 2 seconds by default.
	Poll time.Duration
	// Grace is the constant with this name by default.
	Grace time.Duration
}

// Grace is how long an agent has to stop, and how long a sandbox that does not
// answer is tried again after the time of the run.
const Grace = 2 * time.Minute

// Space of the directories that belong to the agent. OpenHands unpacks 320 MB
// in /tmp when it starts.
var writable = []sandbox.Dir{
	{Path: "/tmp", Size: 1 << 30}, {Path: executor.Home, Size: 1 << 30}, {Path: executor.Workspace, Size: 2 << 30},
}

var withDigest = regexp.MustCompile(`(^|@)(sha256:[0-9a-f]{64})$`)

// Run does an attempt and waits for its end. After an error, or a crash, call it
// again with the same attempt: it continues with the same agent from the last
// event that was stored. What an agent did wrong is an outcome and no error.
func (r *Runner) Run(ctx context.Context, a Attempt) (Outcome, error) {
	agent, err := r.check(a)
	if err != nil {
		return Outcome{}, err
	}
	record, err := r.Store.Begin(ctx, a.Step, agent.Name())
	if err != nil {
		return Outcome{}, err
	}
	if record.Executor != agent.Name() {
		return Outcome{}, fmt.Errorf("the step was started with %s and not with %s", record.Executor, agent.Name())
	}
	id := a.Step.String()
	if !record.Ended {
		result, err := r.attempt(ctx, agent, a, record)
		if err != nil {
			if result, err = r.lost(ctx, id, a, err); err != nil {
				return Outcome{}, fmt.Errorf("step %s: %w", id, err)
			}
		}
		if a.Output != nil {
			result.File = a.Output.File
		}
		result.Tool = a.OutputTool
		if record.Outcome, err = r.Store.End(ctx, a.Step, result); err != nil {
			return Outcome{}, err
		}
	}
	// Only now, because the sandbox has the only copy of the work until then.
	return record.Outcome, r.Sandboxes.Remove(ctx, id)
}

func (r *Runner) executor(name string) (executor.Executor, error) {
	for _, e := range r.Executors {
		if e.Name() == name {
			return e, nil
		}
	}
	return nil, fmt.Errorf("there is no executor %q", name)
}

func (r *Runner) check(a Attempt) (executor.Executor, error) {
	agent, err := r.executor(a.Executor)
	switch {
	case err != nil:
		return nil, err
	case !agent.Supports(a.Model):
		return nil, fmt.Errorf("%s was not tried with the model %q", a.Executor, a.Model)
	case !withDigest.MatchString(a.Environment.Spec.Image):
		return nil, fmt.Errorf("the image %q has no digest", a.Environment.Spec.Image)
	case a.MaxTime <= 0 || a.MaxSteps <= 0:
		return nil, errors.New("an attempt needs a limit on its time and its steps")
	case a.Output != nil && (outside(a.Output.File) != nil || a.Output.Take == nil):
		return nil, errors.New("an output needs an absolute path outside the repository, and somebody who takes it")
	case a.Plan != nil && (a.Output != nil || a.OutputTool != "" || outside(a.Plan.File) != nil || a.Plan.Seen == nil || a.Plan.Take == nil):
		return nil, errors.New("a plan belongs to a change, and needs an absolute path outside the repository and somebody who takes it")
	case a.OutputTool != "" && (a.Output != nil || !slices.Contains(a.Tools, a.OutputTool)):
		return nil, errors.New("an agent that stores its result with a tool needs that tool, and has no other output")
	case len(a.Tools) > 0 && r.ToolGateway == "":
		return nil, errors.New("this installation has no gateway for the tools of an agent")
	case a.Repository == "" && a.Environment.Copy == "":
		return nil, errors.New("an attempt needs a repository")
	}
	return agent, nil
}

// outside fails for a file that would be in the change.
func outside(file string) error {
	if !path.IsAbs(file) || strings.HasPrefix(path.Clean(file)+"/", executor.Repo+"/") {
		return fmt.Errorf("%s is not an absolute path outside the repository", file)
	}
	return nil
}

// spec completes the environment.
func (r *Runner) spec(agent executor.Executor, a Attempt) sandbox.Spec {
	spec := a.Environment.Spec
	spec.Command = agent.Command()
	spec.Env = maps.Clone(spec.Env)
	if spec.Env == nil {
		spec.Env = map[string]string{}
	}
	spec.Env["HOME"] = executor.Home
	spec.Writable = slices.Clone(spec.Writable)
	for _, dir := range writable {
		if !slices.ContainsFunc(spec.Writable, func(d sandbox.Dir) bool { return d.Path == dir.Path }) {
			spec.Writable = append(spec.Writable, dir)
		}
	}
	spec.Services = slices.Clone(spec.Services)
	needed := []string{"model-gateway"}
	if a.Repository != "" {
		needed = append(needed, "forgejo")
	}
	if len(a.Tools) > 0 {
		needed = append(needed, "agentgateway")
	}
	for _, name := range needed {
		if !slices.Contains(spec.Services, name) {
			spec.Services = append(spec.Services, name)
		}
	}
	// The sweep ends it if no worker does.
	spec.Lifetime = a.MaxTime + 30*time.Minute
	return spec
}

// create makes the sandbox or finds that of an earlier call. Nothing starts in
// a sandbox before the store knows of it. So one that the store does not know
// can be replaced, and one that it knows never is, because its agent may have
// worked already.
func (r *Runner) create(ctx context.Context, agent executor.Executor, a Attempt, record Record) (time.Time, error) {
	id := a.Step.String()
	if !record.Created.IsZero() {
		return record.Created, nil
	}
	err := r.Sandboxes.Create(ctx, id, r.spec(agent, a))
	if errors.Is(err, sandbox.ErrExists) {
		err = r.adopt(ctx, id, a.Step)
	}
	if err != nil {
		return time.Time{}, err
	}
	return r.Store.Created(ctx, a.Step)
}

// adopt waits for a sandbox that another call is making. If it stays
// incomplete, the other call has crashed.
func (r *Runner) adopt(ctx context.Context, id string, step uuid.UUID) error {
	for range 30 {
		state, err := r.Sandboxes.State(ctx, id)
		if err == nil && state.Running {
			return nil
		}
		if err != nil && !errors.Is(err, sandbox.ErrNotFound) {
			return err
		}
		if err := r.wait(ctx); err != nil {
			return err
		}
	}
	if record, err := r.Store.Get(ctx, step); err != nil || !record.Created.IsZero() {
		return errors.Join(errors.New("another worker has this step"), err)
	}
	return errors.Join(errors.New("the sandbox was incomplete and is removed; try again"), r.Sandboxes.Remove(ctx, id))
}

func (r *Runner) wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(r.poll()):
		return nil
	}
}

func (r *Runner) poll() time.Duration { return cmp.Or(r.Poll, 2*time.Second) }

// attempt brings the agent to its end.
func (r *Runner) attempt(ctx context.Context, agent executor.Executor, a Attempt, record Record) (Result, error) {
	id := a.Step.String()
	created, err := r.create(ctx, agent, a, record)
	if err != nil {
		return Result{}, err
	}
	if a.Environment.Prepare != nil {
		if err := a.Environment.Prepare(ctx, r.Sandboxes, id); err != nil {
			return Result{}, fmt.Errorf("environment: %w", err)
		}
	}
	credentials, err := r.Issuer.Credentials(ctx, a.Step)
	if err != nil {
		return Result{}, fmt.Errorf("credentials: %w", err)
	}
	job := a.job(r.Gateway, credentials)
	if len(a.Tools) > 0 {
		job.ToolGateway, job.ToolToken = r.ToolGateway, credentials.ToolToken
	}
	versions, err := agent.Prepare(ctx, id, job)
	if err != nil {
		return Result{}, err
	}
	// Before the agent starts, so that no work is without one.
	if err := r.Store.Manifest(ctx, a.Step, manifest(r.Version, a, job, versions)); err != nil {
		return Result{}, err
	}
	asked, err := r.interrupted(ctx, a.Step)
	if err != nil {
		return Result{}, err
	}
	if asked && record.Position == "" {
		// Perhaps it never started. If it did, its work is worth nothing now.
		return Result{Outcome: Outcome{Reason: Interrupted, Detail: "a person told the agent to stop"}}, nil
	}
	if err := agent.Start(ctx, id, job); err != nil {
		return Result{}, err
	}
	end, err := r.follow(ctx, agent, a, record, created, credentials)
	if err != nil {
		return Result{}, err
	}
	if end.broken != "" {
		return r.salvage(ctx, id, a, Outcome{Reason: Failed, Detail: end.broken}), nil
	}

	if end.deaf {
		if asked, err = r.interrupted(ctx, a.Step); err != nil {
			return Result{}, err
		}
		return r.salvage(ctx, id, a, judge(executor.Result{Reason: executor.Interrupted}, Call{}, asked, end.limit, a)), nil
	}
	result, err := agent.Result(ctx, id)
	if err != nil {
		return Result{}, err
	}
	// Asked again, because a person can have been faster than the agent.
	if asked, err = r.interrupted(ctx, a.Step); err != nil {
		return Result{}, err
	}
	last, err := r.Store.LastCall(ctx, a.Step)
	if err != nil {
		return Result{}, err
	}
	outcome := judge(result, last, asked, end.limit, a)
	if len(result.LeftOut) > 0 && outcome.Reason == Finished {
		return Result{}, errors.New("an executor calls work finished of which a part is missing")
	}
	if a.OutputTool != "" {
		return Result{Outcome: outcome}, nil
	}
	if a.Output == nil {
		if a.Plan != nil {
			if outcome, err = r.plan(ctx, id, *a.Plan, outcome, result.Patch, secrets(credentials)); err != nil {
				return Result{}, err
			}
		}
		if outcome.Reason == Finished && outcome.Ended == "" && a.Keep != nil {
			problem, err := a.Keep(ctx, result.Patch)
			if err != nil {
				return Result{}, err
			}
			if problem != "" {
				outcome = Outcome{Reason: Failed, Detail: problem}
			}
		}
		return Result{Outcome: missing(outcome, result.LeftOut), Patch: result.Patch}, nil
	}
	if outcome.Reason == Finished {
		problem, err := r.take(ctx, id, *a.Output, secrets(credentials))
		if err != nil {
			return Result{}, err
		}
		if problem != "" {
			outcome = Outcome{Reason: Failed, Detail: problem}
		}
	}
	return Result{Outcome: outcome}, nil
}

// take reads the file that the agent had to write, without secrets: what it says
// is stored and shown, and it can quote one from the code.
func (r *Runner) take(ctx context.Context, id string, output Output, secrets []string) (problem string, err error) {
	content, problem, err := r.read(ctx, id, output.File, maxFile, time.Minute)
	if err != nil || problem != "" {
		return problem, err
	}
	return output.Take(ctx, withoutSecrets(content, secrets))
}

// read returns a file of the agent, or why it cannot be used. The agent can have
// put anything there, such as a link or a pipe that never ends.
func (r *Runner) read(ctx context.Context, id, file string, most int, limit time.Duration) (content []byte, problem string, err error) {
	var out bytes.Buffer
	code, err := r.Sandboxes.Exec(ctx, id, sandbox.Command{Stdout: &out, Args: []string{
		"timeout", "--kill-after=10", strconv.Itoa(int(limit.Seconds())), "bash", "-c", `test -f "$0" && ! test -L "$0" && head -c "$1" -- "$0"`, file, strconv.Itoa(most + 1),
	}})
	switch {
	case err != nil:
		return nil, "", err
	case code != 0:
		return nil, "the agent finished without writing " + file, nil
	case out.Len() > most:
		return nil, file + " is too large", nil
	}
	return out.Bytes(), "", nil
}

// plan stores the last version of the plan, also of an agent that did not
// finish, and says what it makes of the outcome of one that did.
func (r *Runner) plan(ctx context.Context, id string, p Plan, outcome Outcome, patch []byte, secrets []string) (Outcome, error) {
	content, problem, err := r.read(ctx, id, p.File, maxPlan, time.Minute)
	if err != nil {
		return outcome, err
	}
	content = withoutSecrets(content, secrets)
	if err := p.Seen(ctx, content, problem); err != nil || outcome.Reason != Finished {
		return outcome, err
	}
	ended, failure, err := p.Take(ctx, content, problem, patch)
	switch {
	case err != nil:
		return outcome, err
	case failure == "" && ended == "" && len(patch) == 0:
		failure = noChange
	}
	if failure != "" {
		return Outcome{Reason: Failed, Detail: failure}, nil
	}
	outcome.Ended = ended
	return outcome, nil
}

const noChange = "the agent finished without a change"

func withoutSecrets(content []byte, secrets []string) []byte {
	if content == nil {
		return nil
	}
	if clean, err := redact.JSON(content, secrets); err == nil {
		return clean
	}
	return []byte(redact.Text(string(content), secrets))
}

func secrets(c Credentials) []string { return []string{c.ModelToken, c.ToolToken, c.GitToken} }

func (r *Runner) interrupted(ctx context.Context, step uuid.UUID) (bool, error) {
	record, err := r.Store.Get(ctx, step)
	return record.Interrupt, err
}

// ending is how follow left an agent.
type ending struct {
	limit  string // the one that it reached, or empty
	deaf   bool   // it still works, although it was told to stop
	broken string // why its events cannot be read any more
}

// follow stores the events until the agent has ended, or does not stop at a
// limit.
func (r *Runner) follow(ctx context.Context, agent executor.Executor, a Attempt, record Record, created time.Time, credentials Credentials) (ending, error) {
	id, position := a.Step.String(), record.Position
	secrets := secrets(credentials)
	// The agent does not write the plan after each step, so not each look at the
	// agent is also one at the plan.
	changed, looked := false, time.Now()
	// Without an event the agent begins now. Otherwise a crash of this worker
	// does not give it more time.
	progress := time.Now()
	if position != "" {
		progress = record.Progress
	}
	var stopping time.Time
	var limit string
	for {
		batch, err := agent.Events(ctx, id, position)
		if errors.Is(err, executor.ErrHistory) {
			return ending{broken: err.Error()}, nil
		}
		if err != nil {
			return ending{}, err
		}
		if batch.Next != position {
			if err := r.Store.Append(ctx, a.Step, position, redacted(batch, secrets)); err != nil {
				return ending{}, err
			}
			position, progress, changed = batch.Next, time.Now(), true
			continue // there can be more
		}
		if batch.Ended {
			return ending{limit: limit}, nil
		}
		asked, err := r.interrupted(ctx, a.Step)
		if err != nil {
			return ending{}, err
		}
		if !asked && stopping.IsZero() {
			if err := r.deliver(ctx, agent, id, a.Step); err != nil {
				return ending{}, err
			}
		}
		if a.Plan != nil && changed && time.Since(looked) >= 5*r.poll() {
			changed, looked = false, time.Now()
			// Without a file there is nothing to store yet. A sandbox that does not
			// answer shows itself with the next events.
			if content, problem, err := r.read(ctx, id, a.Plan.File, maxPlan, 5*time.Second); err == nil && problem == "" {
				if err := a.Plan.Seen(ctx, withoutSecrets(content, secrets), ""); err != nil {
					return ending{}, err
				}
			}
		}
		if limit == "" {
			limit = a.over(created, progress)
		}
		if asked || limit != "" {
			if stopping.IsZero() {
				stopping = time.Now()
			}
			if time.Since(stopping) > cmp.Or(r.Grace, Grace) {
				return ending{limit: limit, deaf: true}, nil
			}
			// Every time, because it can come before the first step.
			if err := agent.Send(ctx, id, executor.Input{Interrupt: true}); err != nil {
				return ending{}, err
			}
		}
		if err := r.wait(ctx); err != nil {
			return ending{}, err
		}
	}
}

// end is when the agent must stop at the latest.
func (a Attempt) end(created time.Time) time.Time {
	end := created.Add(a.MaxTime)
	if !a.Until.IsZero() && a.Until.Before(end) {
		return a.Until
	}
	return end
}

// over says which limit on time is reached, or nothing.
func (a Attempt) over(created, progress time.Time) string {
	switch now := time.Now(); {
	case !a.Until.IsZero() && now.After(a.Until):
		return "the time limit of the whole run"
	case now.After(created.Add(a.MaxTime)):
		return fmt.Sprintf("the time limit of %s for one try", a.MaxTime)
	case a.MaxQuiet > 0 && now.After(progress.Add(a.MaxQuiet)):
		return fmt.Sprintf("no progress for %s", a.MaxQuiet) // begins with NoProgress
	}
	return ""
}

// salvage adds what was changed so far by an agent that cannot end in a good
// way. Its sandbox goes afterwards, so there is no second try.
func (r *Runner) salvage(ctx context.Context, id string, a Attempt, outcome Outcome) Result {
	if a.Output != nil || a.OutputTool != "" {
		return Result{Outcome: outcome}
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	patch, err := executor.Runner{Sandboxes: r.Sandboxes}.Patch(ctx, id)
	if err != nil {
		outcome.Detail += " (what it changed cannot be read: " + err.Error() + ")"
	}
	return Result{Outcome: missing(outcome, patch.LeftOut), Patch: patch.Patch}
}

// missing adds which files are not in the patch, whatever ended the agent.
func missing(outcome Outcome, files []executor.LeftOut) Outcome {
	if text := executor.Missing(files); text != "" {
		outcome.Detail += "; " + text
	}
	return outcome
}

// judge does not believe an agent that says it has finished.
func judge(result executor.Result, last Call, asked bool, limit string, a Attempt) Outcome {
	switch {
	case asked:
		return Outcome{Reason: Interrupted, Detail: "a person told the agent to stop"}
	case result.Reason == executor.Interrupted:
		return Outcome{Reason: OverLimit, Detail: cmp.Or(limit, fmt.Sprintf("the time limit of %s", a.MaxTime))}
	case last.Stop == modelgateway.StopBudget:
		return Outcome{Reason: OverLimit, Detail: "the cost limit of the run"}
	case last.Stop == modelgateway.StopStepBudget:
		return Outcome{Reason: OverLimit, Detail: "the cost limit of one try"}
	case last.Stop == modelgateway.StopSteps:
		return Outcome{Reason: OverLimit, Detail: fmt.Sprintf("the limit of %d steps", a.MaxSteps)}
	case result.Reason == executor.OverLimit:
		return Outcome{Reason: OverLimit, Detail: result.Detail}
	case result.Reason != executor.Finished:
		return Outcome{Reason: Failed, Detail: result.Detail}
	case last.Stop == modelgateway.StopCutOff:
		return Outcome{Reason: Failed, Detail: "the last answer of the model was cut off, so the agent did not finish"}
	case a.Output == nil && a.OutputTool == "" && a.Plan == nil && len(result.Patch) == 0:
		return Outcome{Reason: Failed, Detail: noChange}
	}
	return Outcome{Reason: Finished}
}

// lost turns an error into an outcome if a second call cannot help.
func (r *Runner) lost(ctx context.Context, id string, a Attempt, cause error) (Result, error) {
	if ctx.Err() != nil {
		return Result{}, cause
	}
	record, err := r.Store.Get(ctx, a.Step)
	if err != nil || record.Created.IsZero() {
		return Result{}, errors.Join(cause, err)
	}
	outcome := func(reason Reason, detail string) (Result, error) {
		return Result{Outcome: Outcome{Reason: reason, Detail: detail}}, nil
	}
	state, err := r.Sandboxes.State(ctx, id)
	switch {
	case errors.Is(err, sandbox.ErrNotFound):
		return outcome(SandboxLost, "the sandbox is gone")
	case err != nil:
		return Result{}, errors.Join(cause, err)
	case state.Reason.AtLimit():
		detail := "the sandbox ended: " + string(state.Reason)
		if agent, err := r.executor(a.Executor); err == nil && state.Reason != sandbox.TooManyProcesses {
			detail += fmt.Sprintf(" (its own limit is %.1f GB, with its files)", float64(r.spec(agent, a).AllMemory())/1e9)
		}
		return outcome(SandboxLimit, detail)
	case state.Reason == sandbox.ServerMemory:
		return outcome(SandboxLost, "the sandbox ended: "+string(state.Reason))
	case !state.Running:
		return outcome(SandboxLost, fmt.Sprintf("the sandbox ended with exit code %d", state.ExitCode))
	case time.Now().After(a.end(record.Created).Add(cmp.Or(r.Grace, Grace))):
		return r.salvage(ctx, id, a, Outcome{Reason: Failed, Detail: "the agent does not answer: " + cause.Error()}), nil
	}
	return Result{}, cause
}

// Interrupt stops the agent of a step, also if it has not started yet.
func (r *Runner) Interrupt(ctx context.Context, step uuid.UUID) error {
	return r.Store.Interrupt(ctx, step)
}

// deliver gives the agent the messages that people have left for it, in their
// order. It reads them before its next step, and afterwards each is one of its
// events. A message that it cannot get any more waits, and is never delivered
// after the end of the agent.
func (r *Runner) deliver(ctx context.Context, agent executor.Executor, id string, step uuid.UUID) error {
	messages, err := r.Store.Messages(ctx, step)
	if err != nil {
		return err
	}
	for _, m := range messages {
		err := agent.Send(ctx, id, executor.Input{Message: m.Text})
		if errors.Is(err, executor.ErrEnded) || errors.Is(err, sandbox.ErrStopped) || errors.Is(err, sandbox.ErrNotFound) {
			return nil // the loop notices the end
		}
		if err != nil {
			return err
		}
		if err := r.Store.Delivered(ctx, m.ID); err != nil {
			return err
		}
	}
	return nil
}

// Sweep removes the sandboxes of steps that no longer run. The id of a sandbox
// is that of its step, and other work of a step can add a suffix.
func Sweep(ctx context.Context, sandboxes sandbox.Provider, store Store) ([]string, error) {
	var failed error
	removed, err := sandbox.Sweep(ctx, sandboxes, func(id string) bool {
		step, err := uuid.Parse(id[:min(len(id), 36)])
		if err != nil {
			return false
		}
		// Asked one by one, after the list, so that a step that began in between
		// counts.
		active, err := store.Active(ctx, step)
		failed = errors.Join(failed, err)
		return active || err != nil
	})
	return removed, errors.Join(err, failed)
}

const instructions = `You work in the git repository in %s. Do the task that you get.

- Run the tests that cover your change before you finish.
- Leave your changes in the working tree. A person reviews them and makes the commit.
- Do not change the files with instructions and settings for agents, such as AGENTS.md or CLAUDE.md, and nothing in .github/ or .forgejo/. If one of them should change, say so in your last answer.
- You have no internet access. What the repository needs is installed, or comes from the package mirror if one is configured.
- Nobody answers questions during the work. If the task cannot be done as described, say why and stop.
`

const outputInstructions = `You work in the git repository in %s. Do the task that you get.

- Your result is the file %s, and nothing else. What you change in the repository is thrown away with this machine.
- You have no internet access. What the repository needs is installed.
- Nobody answers questions during the work. If the task cannot be done as described, say so in your result.
`

const toolInstructions = `You work in the git repository in %s. Do the task that you get.

- Your result is what you store with the tool %s, and nothing else. What you change in the repository is thrown away with this machine.
- You have no internet access. What the repository needs is installed.
- Nobody answers questions during the work. If the task cannot be done as described, say so in your result.
`

// system is the same for every agent that makes a change, and for every other
// one. AGENTS.md is part of it, so that it does not depend on the agent whether
// it is read.
func (a Attempt) system() string {
	text := fmt.Sprintf(instructions, executor.Repo)
	if a.Plan != nil {
		text += "\n" + a.Plan.Format
	}
	if a.Output != nil {
		text = fmt.Sprintf(outputInstructions, executor.Repo, a.Output.File)
	}
	if a.OutputTool != "" { // the gateway names a tool like this
		text = fmt.Sprintf(toolInstructions, executor.Repo, strings.Replace(a.OutputTool, "/", "_", 1))
	}
	if agents := a.Context["AGENTS.md"]; agents != "" {
		text += "\nThe people who maintain the repository wrote this for you, in AGENTS.md:\n\n" + agents
	}
	return text
}

func (a Attempt) job(gateway string, c Credentials) executor.Job {
	return executor.Job{
		Source: executor.Source{
			Copy: a.Environment.Copy, Repository: a.Repository, Commit: a.Commit, Branch: a.Branch,
			User: c.GitUser, Token: c.GitToken, Context: a.Context,
		},
		Model: a.Model, Gateway: gateway, Token: c.ModelToken,
		System: a.system(), Task: a.Task, MaxSteps: a.MaxSteps, MaxAnswer: a.MaxAnswer,
	}
}

func manifest(version string, a Attempt, job executor.Job, v executor.Versions) Manifest {
	m := Manifest{
		Tada: version, Executor: a.Executor, ExecutorVersion: v.Agent, Tools: v.Tools,
		Model: a.Model, GatewayMode: a.GatewayMode, DataLevel: a.DataLevel,
		Image: withDigest.FindStringSubmatch(a.Environment.Spec.Image)[2], Environment: a.Environment.Hash,
		Definitions: a.Definitions,
	}
	// Maps are sorted, so the same input gives the same hash.
	prompt, _ := json.Marshal([]any{job.System, job.Task, a.Context}) //nolint:errchkjson // only texts
	m.Prompt = hash(prompt)
	if agents, ok := a.Context["AGENTS.md"]; ok {
		m.Agents = hash([]byte(agents))
	}
	return m
}

func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// maxText of an event in the database. The whole event is in object storage.
const maxText = 3000

// redacted removes secrets, and prepares the events for the database and for
// people. The texts are chosen by the agent.
func redacted(batch executor.Batch, secrets []string) executor.Batch {
	out := executor.Batch{Next: batch.Next, Ended: batch.Ended}
	for _, raw := range batch.Raw {
		clean, err := redact.JSON(raw, secrets)
		if err != nil { // it was decoded before, so this does not happen
			clean = json.RawMessage(`{"unreadable":true}`)
		}
		out.Raw = append(out.Raw, clean)
	}
	short := func(s string, most int) string {
		s = strings.Map(func(c rune) rune {
			if c < ' ' && c != '\n' && c != '\t' || c == 0x7f {
				return -1
			}
			return c
		}, strings.ToValidUTF8(redact.Text(s, secrets), "\uFFFD"))
		if runes := []rune(s); len(runes) > most {
			half := most / 2
			s = fmt.Sprintf("%s\n[%d characters left out]\n%s", string(runes[:half]), len(runes)-2*half, string(runes[len(runes)-half:]))
		}
		return s
	}
	for _, event := range batch.Events {
		event.Text, event.Tool, event.Call = short(event.Text, maxText), short(event.Tool, 100), short(event.Call, 200)
		if event.Time.IsZero() {
			event.Time = time.Now().UTC()
		}
		out.Events = append(out.Events, event)
	}
	return out
}
