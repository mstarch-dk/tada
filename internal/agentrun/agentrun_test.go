package agentrun

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/executor"
	"tada/internal/modelgateway"
	"tada/internal/sandbox"
)

// machine is a sandbox provider without containers.
type machine struct {
	sandbox.Provider
	mu      sync.Mutex
	boxes   map[string]sandbox.State
	created int
	spec    sandbox.Spec
	patch   string // what agent-runner answers
	left    []executor.LeftOut
	output  string // the file of an Output; empty if the agent wrote none
}

func (m *machine) Exec(_ context.Context, _ string, c sandbox.Command) (int, error) {
	if c.Args[0] == "timeout" {
		if m.output == "" {
			return 1, nil
		}
		_, err := io.WriteString(c.Stdout, m.output)
		return 0, err
	}
	return 0, json.NewEncoder(c.Stdout).Encode(executor.Patch{Patch: []byte(m.patch), LeftOut: m.left})
}

func (m *machine) Create(_ context.Context, id string, spec sandbox.Spec) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := spec.Check(); err != nil {
		return err
	}
	if _, ok := m.boxes[id]; ok {
		return sandbox.ErrExists
	}
	m.boxes[id], m.spec = sandbox.State{Running: true}, spec
	m.created++
	return nil
}

func (m *machine) State(_ context.Context, id string) (sandbox.State, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	state, ok := m.boxes[id]
	if !ok {
		return state, sandbox.ErrNotFound
	}
	return state, nil
}

func (m *machine) Remove(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.boxes, id)
	return nil
}

func (m *machine) List(context.Context) ([]sandbox.Info, error) {
	var all []sandbox.Info
	for id := range m.boxes {
		all = append(all, sandbox.Info{ID: id, Expires: time.Now().Add(time.Hour)})
	}
	return all, nil
}

// agent does what a test says.
type agent struct {
	starts, interrupts int
	messages           []string
	refuse             error // of a message
	job                executor.Job
	events             func(after string) (executor.Batch, error)
	result             executor.Result
	prepare            error
}

func (a *agent) Name() string               { return "agent" }
func (a *agent) Supports(model string) bool { return model == "model" }
func (a *agent) Command() []string          { return []string{"init"} }
func (a *agent) Prepare(context.Context, string, executor.Job) (executor.Versions, error) {
	return executor.Versions{Agent: "1", Tools: map[string]string{"git": "2"}}, a.prepare
}

func (a *agent) Start(_ context.Context, _ string, job executor.Job) error {
	a.starts++
	a.job = job
	return nil
}

func (a *agent) Events(_ context.Context, _, after string) (executor.Batch, error) {
	return a.events(after)
}

func (a *agent) Send(_ context.Context, _ string, input executor.Input) error {
	if input.Interrupt {
		a.interrupts++
		return nil
	}
	if a.refuse != nil {
		return a.refuse
	}
	a.messages = append(a.messages, input.Message)
	return nil
}

func (a *agent) Result(context.Context, string) (executor.Result, error) { return a.result, nil }

// memory is a Store for one step.
type memory struct {
	mu       sync.Mutex
	record   Record
	manifest Manifest
	events   []executor.Event
	raw      []json.RawMessage
	call     Call
	patch    string
	file     string
	tool     string
	failing  error // of Append
	waiting  []Message
}

func (m *memory) Begin(_ context.Context, _ uuid.UUID, name string) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.record.Executor == "" {
		m.record.Executor = name
	}
	return m.record, nil
}

func (m *memory) Get(context.Context, uuid.UUID) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.record, nil
}

func (m *memory) Created(context.Context, uuid.UUID) (time.Time, error) {
	if m.record.Created.IsZero() {
		m.record.Created = time.Now()
	}
	return m.record.Created, nil
}

func (m *memory) Manifest(_ context.Context, _ uuid.UUID, manifest Manifest) error {
	m.manifest = manifest
	return nil
}

func (m *memory) Append(_ context.Context, _ uuid.UUID, after string, batch executor.Batch) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failing != nil {
		return m.failing
	}
	if after != m.record.Position {
		return ErrMoved
	}
	m.record.Position, m.record.Progress = batch.Next, time.Now()
	m.events, m.raw = append(m.events, batch.Events...), append(m.raw, batch.Raw...)
	return nil
}

func (m *memory) LastCall(context.Context, uuid.UUID) (Call, error) { return m.call, nil }

func (m *memory) Interrupt(context.Context, uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.record.Interrupt = true
	return nil
}

func (m *memory) Messages(context.Context, uuid.UUID) ([]Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.waiting), nil
}

func (m *memory) Delivered(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.waiting = slices.DeleteFunc(m.waiting, func(w Message) bool { return w.ID == id })
	return nil
}

func (m *memory) End(_ context.Context, _ uuid.UUID, r Result) (Outcome, error) {
	if !m.record.Ended {
		m.record.Ended, m.record.Outcome, m.patch, m.file, m.tool = true, r.Outcome, string(r.Patch), r.File, r.Tool
	}
	return m.record.Outcome, nil
}

func (m *memory) Active(_ context.Context, step uuid.UUID) (bool, error) {
	return step == active, nil
}

var active = uuid.MustParse("11111111-1111-4111-8111-111111111111")

type issuer struct{}

func (issuer) Credentials(context.Context, uuid.UUID) (Credentials, error) {
	return Credentials{ModelToken: "model-token", GitUser: "tada", GitToken: "git-token"}, nil
}

type world struct {
	*Runner
	machine *machine
	agent   *agent
	store   *memory
}

// newWorld has an agent that says one thing and finishes with a patch.
func newWorld() world {
	w := world{
		machine: &machine{boxes: map[string]sandbox.State{}},
		agent:   &agent{result: executor.Result{Reason: executor.Finished, Patch: []byte("diff")}},
		store:   &memory{},
	}
	w.agent.events = func(after string) (executor.Batch, error) {
		batch := executor.Batch{Next: "1", Ended: true}
		if after == "" {
			batch.Events = []executor.Event{{Type: executor.Answer, Text: "done"}}
			batch.Raw = []json.RawMessage{json.RawMessage(`{"text":"done"}`)}
		}
		return batch, nil
	}
	w.Runner = &Runner{
		Version: "v1", Sandboxes: w.machine, Executors: []executor.Executor{w.agent}, Issuer: issuer{}, Store: w.store,
		Gateway: "http://model-gateway:8081", Poll: time.Millisecond,
	}
	return w
}

func attempt() Attempt {
	return Attempt{
		Step: active, Executor: "agent", Model: "model", GatewayMode: "fake", DataLevel: "none",
		Environment: Environment{Hash: "env", Spec: sandbox.Spec{Container: sandbox.Container{
			Image: "image@sha256:" + strings.Repeat("a", 64), User: 1000, Limits: sandbox.Limits{CPU: 1, Memory: 1 << 30, Processes: 100},
		}}},
		Repository: "http://forgejo:3000/x", Commit: strings.Repeat("b", 40), Branch: "tada/1",
		Context: map[string]string{"AGENTS.md": "Use tabs."}, Task: "Fix it.", MaxSteps: 5, MaxTime: time.Hour,
	}
}

func TestRun(t *testing.T) {
	w := newWorld()
	outcome, err := w.Run(t.Context(), attempt())
	require.NoError(t, err)
	assert.Equal(t, Outcome{Reason: Finished}, outcome)
	assert.Equal(t, "diff", w.store.patch)
	assert.Len(t, w.store.events, 1)
	assert.Empty(t, w.machine.boxes)

	assert.Contains(t, w.agent.job.System, "Use tabs.")
	assert.Contains(t, w.agent.job.System, "Do not change the files with instructions")
	assert.Equal(t, "Fix it.", w.agent.job.Task)
	assert.Equal(t, []string{"model-gateway", "forgejo"}, w.machine.spec.Services)
	assert.Equal(t, executor.Home, w.machine.spec.Env["HOME"])
	assert.Equal(t, map[string]string{"HOME": executor.Home}, w.machine.spec.Env, "no credentials")
	assert.Equal(t, "sha256:"+strings.Repeat("a", 64), w.store.manifest.Image)
	assert.Equal(t, hash([]byte("Use tabs.")), w.store.manifest.Agents)
	assert.Equal(t, "1", w.store.manifest.ExecutorVersion)

	again, err := w.Run(t.Context(), attempt())
	require.NoError(t, err)
	assert.Equal(t, outcome, again)
	assert.Equal(t, 1, w.machine.created)
	assert.Equal(t, 1, w.agent.starts)
}

// TestCrash: after an error the next call continues in the same sandbox.
func TestCrash(t *testing.T) {
	w := newWorld()
	w.store.failing = errors.New("no database")
	_, err := w.Run(t.Context(), attempt())
	require.ErrorContains(t, err, "no database")
	assert.Len(t, w.machine.boxes, 1)
	w.store.failing = nil
	outcome, err := w.Run(t.Context(), attempt())
	require.NoError(t, err)
	assert.Equal(t, Finished, outcome.Reason)
	assert.Equal(t, 1, w.machine.created)
	assert.Len(t, w.store.events, 1)
}

// TestAdopt: what is left of a crash between making the sandbox and storing it.
func TestAdopt(t *testing.T) {
	w := newWorld()
	w.machine.boxes[active.String()] = sandbox.State{Running: true}
	outcome, err := w.Run(t.Context(), attempt())
	require.NoError(t, err)
	assert.Equal(t, Finished, outcome.Reason)
	assert.Zero(t, w.machine.created)

	// An incomplete one is removed, because nothing can have started in it.
	w = newWorld()
	w.machine.boxes[active.String()] = sandbox.State{}
	_, err = w.Run(t.Context(), attempt())
	require.ErrorContains(t, err, "incomplete")
	assert.Zero(t, w.agent.starts)
	outcome, err = w.Run(t.Context(), attempt())
	require.NoError(t, err)
	assert.Equal(t, Finished, outcome.Reason)
}

func TestLost(t *testing.T) {
	for _, test := range []struct {
		state *sandbox.State // nil: gone
		want  Reason
	}{
		{nil, SandboxLost},
		{&sandbox.State{Reason: sandbox.Exited, ExitCode: 1}, SandboxLost},
		{&sandbox.State{Reason: sandbox.OutOfMemory}, SandboxLimit},
		{&sandbox.State{Reason: sandbox.OwnMemory}, SandboxLimit},
		{&sandbox.State{Reason: sandbox.ServerMemory}, SandboxLost},
		{&sandbox.State{Reason: sandbox.TooManyProcesses}, SandboxLimit},
	} {
		w := newWorld()
		w.agent.events = func(string) (executor.Batch, error) {
			if delete(w.machine.boxes, active.String()); test.state != nil {
				w.machine.boxes[active.String()] = *test.state
			}
			return executor.Batch{}, sandbox.ErrStopped
		}
		outcome, err := w.Run(t.Context(), attempt())
		require.NoError(t, err)
		assert.Equal(t, test.want, outcome.Reason)
		if test.state != nil && test.state.Reason != sandbox.Exited {
			assert.Contains(t, outcome.Detail, "the sandbox ended: "+string(test.state.Reason))
			assert.Equal(t, test.state.Reason == sandbox.OwnMemory || test.state.Reason == sandbox.OutOfMemory, strings.Contains(outcome.Detail, "its own limit is"))
		}
		_, err = w.Run(t.Context(), attempt())
		require.NoError(t, err)
		assert.Equal(t, 1, w.machine.created, "never made again")
	}
}

// TestNoAnswer: an error that stays does not keep a run for ever.
func TestNoAnswer(t *testing.T) {
	w := newWorld()
	w.agent.prepare = errors.New("status 500")
	_, err := w.Run(t.Context(), attempt())
	require.ErrorContains(t, err, "status 500")
	w.store.record.Created = time.Now().Add(-2 * time.Hour)
	outcome, err := w.Run(t.Context(), attempt())
	require.NoError(t, err)
	assert.Equal(t, Failed, outcome.Reason)
	assert.Contains(t, outcome.Detail, "status 500")
}

// TestEnvironment is finished before the agent gets anything.
func TestEnvironment(t *testing.T) {
	w := newWorld()
	a := attempt()
	calls := 0
	a.Environment.Prepare = func(_ context.Context, sandboxes sandbox.Provider, id string) error {
		state, err := sandboxes.State(t.Context(), id)
		require.NoError(t, err)
		assert.True(t, state.Running)
		assert.Zero(t, w.agent.starts)
		if calls++; calls == 1 {
			return errors.New("cannot unpack")
		}
		return nil
	}
	_, err := w.Run(t.Context(), a)
	require.ErrorContains(t, err, "environment: cannot unpack")
	outcome, err := w.Run(t.Context(), a)
	require.NoError(t, err)
	assert.Equal(t, Finished, outcome.Reason)
	assert.Equal(t, 2, calls)
	assert.Equal(t, 1, w.machine.created)
}

func TestHistory(t *testing.T) {
	w := newWorld()
	w.agent.events = func(string) (executor.Batch, error) { return executor.Batch{}, executor.ErrHistory }
	outcome, err := w.Run(t.Context(), attempt())
	require.NoError(t, err)
	assert.Equal(t, Failed, outcome.Reason)
}

func TestInterrupt(t *testing.T) {
	// Before the start.
	w := newWorld()
	w.store.record = Record{Executor: "agent", Interrupt: true}
	outcome, err := w.Run(t.Context(), attempt())
	require.NoError(t, err)
	assert.Equal(t, Interrupted, outcome.Reason)
	assert.Zero(t, w.agent.starts)

	// During the work, and by the limit on time.
	for _, person := range []bool{true, false} {
		w = newWorld()
		a := attempt()
		w.agent.events = func(string) (executor.Batch, error) {
			return executor.Batch{Next: "1", Ended: w.agent.interrupts > 0}, nil
		}
		w.agent.result = executor.Result{Reason: executor.Interrupted, Patch: []byte("half")}
		want := OverLimit
		if person {
			want = Interrupted
			time.AfterFunc(20*time.Millisecond, func() { _ = w.Interrupt(context.Background(), active) })
		} else {
			a.MaxTime = 20 * time.Millisecond
		}
		outcome, err = w.Run(t.Context(), a)
		require.NoError(t, err)
		assert.Equal(t, want, outcome.Reason, outcome.Detail)
		assert.Equal(t, "half", w.store.patch, "what there was is kept")
	}
}

// TestTooLarge: a part of the work is kept, a person learns what is missing, and
// it never counts as finished.
func TestTooLarge(t *testing.T) {
	left := []executor.LeftOut{{Path: "build/app.bin", Bytes: 30 << 20}}
	want := "the change was too large to leave the sandbox. These files are not kept: build/app.bin (30.0 MB)"
	w := newWorld()
	w.agent.result = executor.Result{Reason: executor.Failed, Patch: []byte("rest"), LeftOut: left}
	outcome, err := w.Run(t.Context(), attempt())
	require.NoError(t, err)
	assert.Equal(t, Failed, outcome.Reason)
	assert.Contains(t, outcome.Detail, want)
	assert.Equal(t, "rest", w.store.patch)

	w = newWorld()
	w.agent.result = executor.Result{Reason: executor.Finished, Patch: []byte("rest"), LeftOut: left}
	_, err = w.Run(t.Context(), attempt())
	require.ErrorContains(t, err, "a part is missing")

	// agent-runner answers for an executor that says finished.
	m := &machine{patch: "rest", left: left}
	result, err := executor.Runner{Sandboxes: m}.WithPatch(t.Context(), "x", executor.Result{Reason: executor.Finished})
	require.NoError(t, err)
	assert.Equal(t, executor.Failed, result.Reason)
	assert.Equal(t, left, result.LeftOut)
}

// TestLimitsOnTime: each one ends the try, also with an agent that does not
// listen, and what it changed is kept.
func TestLimitsOnTime(t *testing.T) {
	short := 20 * time.Millisecond
	for name, test := range map[string]struct {
		change func(*Attempt)
		talks  bool // the agent has new events all the time
		want   string
	}{
		"one try":     {func(a *Attempt) { a.MaxTime = short }, true, "the time limit of 20ms for one try"},
		"whole run":   {func(a *Attempt) { a.Until = time.Now().Add(short) }, true, "the time limit of the whole run"},
		"no progress": {func(a *Attempt) { a.MaxQuiet = short }, false, "no progress for 20ms"},
	} {
		for _, listens := range []bool{true, false} {
			w := newWorld()
			w.Grace = 10 * time.Millisecond
			w.machine.patch = "half"
			w.agent.result = executor.Result{Reason: executor.Interrupted, Patch: []byte("half")}
			count := 0
			w.agent.events = func(after string) (executor.Batch, error) {
				if count++; test.talks && count%2 == 0 && w.agent.interrupts == 0 {
					after = strconv.Itoa(count)
				}
				return executor.Batch{Next: after, Ended: listens && w.agent.interrupts > 0}, nil
			}
			a := attempt()
			test.change(&a)
			outcome, err := w.Run(t.Context(), a)
			require.NoError(t, err)
			assert.Equal(t, Outcome{Reason: OverLimit, Detail: test.want}, outcome, name)
			assert.Equal(t, "half", w.store.patch, "%s, listens: %t", name, listens)
			assert.Empty(t, w.machine.boxes, name)
		}
	}
}

// TestQuietAfterCrash: a worker that starts again does not give the agent more
// time without progress.
func TestQuietAfterCrash(t *testing.T) {
	w := newWorld()
	w.machine.boxes[active.String()] = sandbox.State{Running: true}
	w.store.record = Record{Executor: "agent", Position: "7", Created: time.Now().Add(-30 * time.Minute), Progress: time.Now().Add(-21 * time.Minute)}
	w.agent.events = func(after string) (executor.Batch, error) {
		return executor.Batch{Next: after, Ended: w.agent.interrupts > 0}, nil
	}
	w.agent.result = executor.Result{Reason: executor.Interrupted}
	a := attempt()
	a.MaxQuiet = 20 * time.Minute
	outcome, err := w.Run(t.Context(), a)
	require.NoError(t, err)
	assert.Equal(t, Outcome{Reason: OverLimit, Detail: "no progress for 20m0s"}, outcome)
}

func TestJudge(t *testing.T) {
	patch := []byte("diff")
	for _, test := range []struct {
		result executor.Result
		stop   string
		asked  bool
		want   Reason
	}{
		{executor.Result{Reason: executor.Finished, Patch: patch}, "end_turn", false, Finished},
		{executor.Result{Reason: executor.Finished, Patch: patch}, "end_turn", true, Interrupted},
		{executor.Result{Reason: executor.Finished}, "end_turn", false, Failed},
		{executor.Result{Reason: executor.Finished, Patch: patch}, modelgateway.StopCutOff, false, Failed},
		{executor.Result{Reason: executor.Failed, Patch: patch}, "end_turn", false, Failed},
		{executor.Result{Reason: executor.Failed, Patch: patch}, modelgateway.StopBudget, false, OverLimit},
		{executor.Result{Reason: executor.Failed, Patch: patch}, modelgateway.StopStepBudget, false, OverLimit},
		{executor.Result{Reason: executor.Failed, Patch: patch}, modelgateway.StopSteps, false, OverLimit},
		{executor.Result{Reason: executor.OverLimit, Patch: patch}, "tool_use", false, OverLimit},
		{executor.Result{Reason: executor.Interrupted, Patch: patch}, "tool_use", false, OverLimit},
		{executor.Result{Reason: "new", Patch: patch}, "end_turn", false, Failed},
	} {
		assert.Equal(t, test.want, judge(test.result, Call{test.stop}, test.asked, "", attempt()).Reason, "%+v", test)
	}
}

// TestOutput: an agent that writes a file needs no change, and one that it makes
// is not kept.
func TestOutput(t *testing.T) {
	away := errors.New("the store is away")
	for name, test := range map[string]struct {
		output, problem string
		err             error
		want            Outcome
		taken           int
	}{
		"good":      {"findings", "", nil, Outcome{Reason: Finished}, 1},
		"nothing":   {"", "", nil, Outcome{Reason: Failed, Detail: "the agent finished without writing /workspace/out.json"}, 0},
		"too large": {strings.Repeat("x", maxFile+1), "", nil, Outcome{Reason: Failed, Detail: "/workspace/out.json is too large"}, 0},
		"unusable":  {"findings", "no JSON", nil, Outcome{Reason: Failed, Detail: "no JSON"}, 1},
		"broken":    {"findings", "", away, Outcome{}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.machine.output, w.machine.patch = test.output, "diff"
			taken := 0
			a := attempt()
			a.Repository, a.Commit, a.Branch, a.Environment.Copy = "", "", "", executor.Repo
			a.Output = &Output{File: "/workspace/out.json", Take: func(_ context.Context, content []byte) (string, error) {
				taken++
				assert.Equal(t, test.output, string(content))
				assert.False(t, w.store.record.Ended, "an artifact needs a step that runs")
				return test.problem, test.err
			}}
			outcome, err := w.Run(t.Context(), a)
			require.ErrorIs(t, err, test.err)
			assert.Equal(t, test.want, outcome)
			assert.Equal(t, test.taken, taken)
			assert.Empty(t, w.store.patch)
			if test.err == nil {
				assert.Equal(t, "/workspace/out.json", w.store.file, "the database refuses an end without a patch or a file")
			}
			assert.Equal(t, test.err == nil, w.store.record.Ended, "after an error the next call goes on")
			assert.Equal(t, []string{"model-gateway"}, w.machine.spec.Services, "it needs no git host")
			assert.Contains(t, w.agent.job.System, "Your result is the file /workspace/out.json")
			assert.Contains(t, w.agent.job.System, "Use tabs.")
			assert.NotContains(t, w.agent.job.System, "commit")
		})
	}
}

// TestOutputSecrets: what an agent wrote is kept without secrets, those of its
// run and those that it found in the code.
func TestOutputSecrets(t *testing.T) {
	found := "ghp_" + strings.Repeat("a1B2", 9)
	w := newWorld()
	w.machine.output = `{"summary": "The code has ` + found + ` and I have model-tok\u0065n."}`
	a := attempt()
	a.Repository, a.Commit, a.Branch, a.Environment.Copy = "", "", "", executor.Repo
	var kept string
	a.Output = &Output{File: "/workspace/out.json", Take: func(_ context.Context, content []byte) (string, error) {
		kept = string(content)
		return "", nil
	}}
	outcome, err := w.Run(t.Context(), a)
	require.NoError(t, err)
	assert.Equal(t, Outcome{Reason: Finished}, outcome)
	assert.NotContains(t, kept, found)
	assert.NotContains(t, kept, "model-token")
	assert.Contains(t, kept, "The code has ")
	assert.True(t, json.Valid([]byte(kept)), kept)
}

// TestOutputTool: an agent that stores its result with a tool needs no change,
// and one that it makes is not kept.
func TestOutputTool(t *testing.T) {
	for name, reason := range map[string]executor.Reason{"finished": executor.Finished, "stopped": executor.OverLimit} {
		w := newWorld()
		w.ToolGateway = "http://tools/mcp"
		w.agent.result = executor.Result{Reason: reason, Patch: []byte("diff")}
		a := attempt()
		a.Tools, a.OutputTool = []string{"backlog/plan"}, "backlog/plan"
		outcome, err := w.Run(t.Context(), a)
		require.NoError(t, err, name)
		assert.Equal(t, reason == executor.Finished, outcome.Reason == Finished, name)
		assert.Empty(t, w.store.patch, name)
		assert.Equal(t, "backlog/plan", w.store.tool, "the database refuses an end without a patch, a file or a tool")
		assert.Contains(t, w.agent.job.System, "with the tool backlog_plan")
		assert.NotContains(t, w.agent.job.System, "commit")
	}
	assert.Equal(t, Finished, judge(executor.Result{Reason: executor.Finished}, Call{"end_turn"}, false, "", Attempt{OutputTool: "backlog/plan"}).Reason)
	a := attempt()
	a.OutputTool = "backlog/plan"
	_, err := newWorld().Run(t.Context(), a)
	require.ErrorContains(t, err, "needs that tool")
}

// TestKeep: the caller gets the patch while the step still runs, and only of an
// agent that finished.
func TestKeep(t *testing.T) {
	for name, test := range map[string]struct {
		problem string
		err     error
		stopped bool
		want    Reason
	}{
		"kept":     {want: Finished},
		"refused":  {problem: "too large", want: Failed},
		"no store": {err: errors.New("no store")},
		"stopped":  {stopped: true, want: OverLimit},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.machine.patch = "diff"
			if test.stopped {
				w.agent.result.Reason = executor.OverLimit
			}
			calls, a := 0, attempt()
			a.Keep = func(_ context.Context, patch []byte) (string, error) {
				calls++
				assert.Equal(t, "diff", string(patch))
				assert.False(t, w.store.record.Ended, "an artifact needs a step that runs")
				return test.problem, test.err
			}
			outcome, err := w.Run(t.Context(), a)
			require.ErrorIs(t, err, test.err)
			assert.Equal(t, test.want, outcome.Reason)
			assert.Equal(t, !test.stopped, calls == 1)
			assert.Equal(t, test.err == nil, w.store.record.Ended, "after an error the next call goes on")
			if test.problem != "" {
				assert.Equal(t, test.problem, outcome.Detail)
			}
			if test.err == nil {
				assert.Equal(t, "diff", string(w.store.patch), "the work stays also after a problem")
			}
		})
	}
}

// TestOutputStopped: without a review in time there is none.
func TestOutputStopped(t *testing.T) {
	w := newWorld()
	w.agent.result.Reason, w.machine.output = executor.OverLimit, "findings"
	a := attempt()
	a.Output = &Output{File: "/workspace/out.json", Take: func(context.Context, []byte) (string, error) {
		t.Error("the file of an agent that did not finish was used")
		return "", nil
	}}
	outcome, err := w.Run(t.Context(), a)
	require.NoError(t, err)
	assert.Equal(t, OverLimit, outcome.Reason)
	assert.Empty(t, w.store.patch)
}

// TestPlan: the plan of an agent is stored without secrets, whatever ended the
// agent, and only one that finished can end the run without a change.
func TestPlan(t *testing.T) {
	for name, test := range map[string]struct {
		file, patch    string
		ended, failure string // of Take
		err            error
		stopped        bool
		want           Outcome
		problem        string
		kept           bool
	}{
		"with a change":        {file: "plan", patch: "diff", want: Outcome{Reason: Finished}, kept: true},
		"none, with a change":  {patch: "diff", want: Outcome{Reason: Finished}, problem: "without writing /workspace/plan.json", kept: true},
		"too large":            {file: strings.Repeat("x", maxPlan+1), patch: "diff", want: Outcome{Reason: Finished}, problem: "is too large", kept: true},
		"neither":              {want: Outcome{Reason: Failed, Detail: noChange}, problem: "without writing"},
		"a question":           {file: "plan", ended: "question", want: Outcome{Reason: Finished, Ended: "question"}},
		"a question, a change": {file: "plan", patch: "diff", ended: "question", want: Outcome{Reason: Finished, Ended: "question"}},
		"refused":              {file: "plan", patch: "diff", failure: "wrong", want: Outcome{Reason: Failed, Detail: "wrong"}},
		"no store":             {file: "plan", patch: "diff", err: errors.New("no store")},
		"stopped":              {file: "plan", patch: "diff", stopped: true, want: Outcome{Reason: OverLimit}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.machine.patch, w.machine.output = test.patch, test.file
			w.agent.result.Patch = []byte(test.patch)
			if test.stopped {
				w.agent.result.Reason = executor.OverLimit
			}
			var seen, taken, kept int
			a := attempt()
			a.Keep = func(context.Context, []byte) (string, error) { kept++; return "", nil }
			a.Plan = &Plan{
				File: "/workspace/plan.json", Format: "How to write a plan.\n",
				Seen: func(_ context.Context, content []byte, problem string) error {
					seen++
					assert.Contains(t, problem, test.problem)
					assert.Equal(t, test.problem != "", content == nil)
					assert.False(t, w.store.record.Ended)
					return nil
				},
				Take: func(_ context.Context, content []byte, problem string, patch []byte) (string, string, error) {
					taken++
					assert.Equal(t, test.patch, string(patch))
					assert.Contains(t, problem, test.problem)
					return test.ended, test.failure, test.err
				},
			}
			assert.Contains(t, a.system(), "How to write a plan.")
			outcome, err := w.Run(t.Context(), a)
			require.ErrorIs(t, err, test.err)
			if test.err == nil {
				assert.Equal(t, test.want.Reason, outcome.Reason)
				assert.Equal(t, test.want.Ended, outcome.Ended)
				assert.Contains(t, outcome.Detail, test.want.Detail)
				assert.Equal(t, test.patch, string(w.store.patch), "the work stays")
			}
			assert.GreaterOrEqual(t, seen, 1)
			assert.Equal(t, !test.stopped, taken == 1)
			assert.Equal(t, test.kept, kept == 1)
		})
	}
	assert.Equal(t, `{"a":"[secret removed]"}`, string(withoutSecrets([]byte(`{"a": "tok\u0065n"}`), []string{"token"})))
	assert.Equal(t, `{"a": [secret removed]`, string(withoutSecrets([]byte(`{"a": token`), []string{"token"})))
}

func output(file string) *Output {
	return &Output{File: file, Take: func(context.Context, []byte) (string, error) { return "", nil }}
}

func TestRefused(t *testing.T) {
	for name, change := range map[string]func(*Attempt){
		"tried with the model": func(a *Attempt) { a.Model = "other" },
		"no digest":            func(a *Attempt) { a.Environment.Spec.Image = "image:1" },
		"no executor":          func(a *Attempt) { a.Executor = "other" },
		"limit":                func(a *Attempt) { a.MaxTime = 0 },
		"needs a repository":   func(a *Attempt) { a.Repository = "" },
		"absolute path":        func(a *Attempt) { a.Output = output("out.json") },
		"outside the repo":     func(a *Attempt) { a.Output = output("/workspace/x/../repo/out.json") },
		"somebody who takes":   func(a *Attempt) { a.Output = &Output{File: "/workspace/out.json"} },
		"a plan belongs":       func(a *Attempt) { a.Plan = &Plan{File: "/workspace/repo/plan.json"} },
	} {
		w := newWorld()
		a := attempt()
		change(&a)
		_, err := w.Run(t.Context(), a)
		require.ErrorContains(t, err, name)
		assert.Zero(t, w.machine.created)
	}
}

// TestMessage: the agent gets what people have left for it, in order and
// once, while it works. A message that it cannot get waits.
func TestMessage(t *testing.T) {
	w := newWorld()
	w.store.waiting = []Message{{ID: uuid.New(), Text: "first"}, {ID: uuid.New(), Text: "second"}}
	w.agent.events = func(string) (executor.Batch, error) {
		return executor.Batch{Next: "1", Ended: len(w.agent.messages) == 2}, nil
	}
	outcome, err := w.Run(t.Context(), attempt())
	require.NoError(t, err)
	assert.Equal(t, Finished, outcome.Reason)
	assert.Equal(t, []string{"first", "second"}, w.agent.messages)
	assert.Empty(t, w.store.waiting)

	w = newWorld()
	w.store.waiting = []Message{{ID: uuid.New(), Text: "late"}}
	w.agent.refuse = executor.ErrEnded
	polls := 0
	w.agent.events = func(string) (executor.Batch, error) {
		polls++
		return executor.Batch{Next: "1", Ended: polls > 3}, nil
	}
	_, err = w.Run(t.Context(), attempt())
	require.NoError(t, err)
	assert.Len(t, w.store.waiting, 1, "it is not marked as delivered")

	// No message for an agent that is told to stop.
	w = newWorld()
	w.store.record = Record{Executor: "agent", Position: "1", Interrupt: true}
	w.store.waiting = []Message{{ID: uuid.New(), Text: "go on"}}
	w.agent.events = func(string) (executor.Batch, error) {
		return executor.Batch{Next: "1", Ended: w.agent.interrupts > 0}, nil
	}
	w.agent.result = executor.Result{Reason: executor.Interrupted}
	outcome, err = w.Run(t.Context(), attempt())
	require.NoError(t, err)
	assert.Equal(t, Interrupted, outcome.Reason)
	assert.Empty(t, w.agent.messages)
}

func TestSweep(t *testing.T) {
	w := newWorld()
	old := uuid.NewString()
	for _, id := range []string{active.String(), active.String() + "-gate", old, "other"} {
		w.machine.boxes[id] = sandbox.State{Running: true}
	}
	removed, err := Sweep(t.Context(), w.machine, w.store)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{old, "other"}, removed)
}

func TestRedact(t *testing.T) {
	out := redacted(executor.Batch{
		Raw: []json.RawMessage{json.RawMessage(`{"a":["x git-token\u0000"]}`)},
		Events: []executor.Event{
			{Text: "git-token and ghp_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa \x1b[31mred\x00\xff\n"},
			{Text: strings.Repeat("ø", 5000)},
		},
	}, []string{"git-token", ""})
	assert.NotContains(t, string(out.Raw[0]), "git-token")
	assert.Equal(t, "[secret removed] and [secret removed] [31mred\uFFFD\n", out.Events[0].Text)
	assert.Contains(t, out.Events[1].Text, "[2000 characters left out]")
	assert.False(t, out.Events[0].Time.IsZero())
}
