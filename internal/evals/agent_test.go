package evals

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"tada/definitions"
	"tada/internal/agentrun"
	"tada/internal/artifact"
	"tada/internal/definition"
	"tada/internal/executor"
	"tada/internal/gates"
	"tada/internal/review"
	"tada/internal/runtoken"
	"tada/internal/sandbox"
)

const recordingFile = publicSuite + "/recordings/reviewer.json"

// stack stands in for everything around the reviewer: the database, the object
// store, the sandboxes and the agent. The agent writes what answer returns.
type stack struct {
	answer func(task string) (output string, err error)

	lock    sync.Mutex
	runs    map[uuid.UUID]uuid.UUID // of the steps
	inputs  map[uuid.UUID][]artifact.Ref
	refs    map[uuid.UUID][]artifact.Ref // of the runs
	content map[uuid.UUID][]byte
	ended   map[uuid.UUID]*agentrun.Outcome
	outputs map[string]string // of the sandboxes
	specs   []sandbox.Spec
	open    map[string]bool
	seen    bytes.Buffer // everything that a sandbox got
}

// newAgent is the shipped reviewer on a stack without anything real.
func newAgent(t *testing.T, answer func(task string) (string, error)) (*AgentReview, *stack) {
	t.Helper()
	set, err := definition.Load(definitions.Files, definition.Known)
	require.NoError(t, err)
	s := &stack{
		answer: answer, runs: map[uuid.UUID]uuid.UUID{}, inputs: map[uuid.UUID][]artifact.Ref{}, refs: map[uuid.UUID][]artifact.Ref{},
		content: map[uuid.UUID][]byte{}, ended: map[uuid.UUID]*agentrun.Outcome{}, outputs: map[string]string{}, open: map[string]bool{},
	}
	agent := set.Agents["reviewer"]
	return &AgentReview{
		Agent: agent, Prompt: set.Prompts[agent.Prompt],
		Runs: agentrun.Runner{
			Sandboxes: machines{s}, Executors: []executor.Executor{worker{s}}, Store: attempts{s},
			Gateway: "http://model-gateway:8081", Poll: time.Millisecond,
		},
		Artifacts: handoffs{s},
		Gates: func(ctx context.Context, q Question, _ Work) (gates.Report, error) {
			about, err := q.Clone.Read(ctx, q.Commit)
			return gates.Report{Tree: about.Tree, Results: []gates.Result{{Gate: gates.Tests, Outcome: gates.Passed}}}, err
		},
		About:  func(context.Context, uuid.UUID) (string, error) { return "public", nil },
		Broken: func(context.Context, uuid.UUID) (string, error) { return "", nil },
		Sign: func(_ time.Duration, claims runtoken.Claims) (string, error) {
			token, err := json.Marshal(claims)
			return string(token), err
		},
	}, s
}

// steps is a Store of evaluations that tells the stack about the steps.
type steps struct {
	*memory
	stack *stack
}

func (s steps) Step(_ context.Context, run uuid.UUID, _ string) (uuid.UUID, error) {
	s.stack.lock.Lock()
	defer s.stack.lock.Unlock()
	step := uuid.New()
	s.stack.runs[step] = run
	return step, nil
}

// handoffs keep the rules of artifact.Store that a reviewer can break.
type handoffs struct{ *stack }

func (h handoffs) Begin(_ context.Context, step uuid.UUID, inputs definition.Inputs, _ bool) ([]artifact.Ref, error) {
	h.lock.Lock()
	defer h.lock.Unlock()
	refs := []artifact.Ref{}
	for _, ref := range h.refs[h.runs[step]] {
		if _, ok := inputs[ref.Kind]; ok {
			refs = append(refs, ref)
		}
	}
	h.inputs[step] = refs
	return refs, nil
}

func (h handoffs) Read(_ context.Context, run, step, id uuid.UUID) (artifact.Ref, json.RawMessage, error) {
	h.lock.Lock()
	defer h.lock.Unlock()
	i := slices.IndexFunc(h.inputs[step], func(ref artifact.Ref) bool { return ref.ID == id })
	if i < 0 || h.runs[step] != run {
		return artifact.Ref{}, nil, artifact.ErrRefused
	}
	return h.inputs[step][i], h.content[id], nil
}

func (h handoffs) Write(_ context.Context, step uuid.UUID, content artifact.Content) (artifact.Ref, error) {
	data, err := artifact.Marshal(content)
	if err != nil {
		return artifact.Ref{}, err
	}
	ref := artifact.Ref{ID: uuid.New()}
	switch content.(type) {
	case artifact.Diff:
		ref.Kind = definition.Diff
	case artifact.GateResults:
		ref.Kind = definition.GateResults
	case artifact.ReviewFindings:
		ref.Kind = definition.ReviewFindings
	}
	h.lock.Lock()
	defer h.lock.Unlock()
	if h.inputs[step] == nil {
		return ref, artifact.ErrNotBegun
	}
	if h.ended[step] != nil {
		return ref, artifact.ErrNotActive
	}
	h.content[ref.ID] = data
	h.refs[h.runs[step]] = append(h.refs[h.runs[step]], ref)
	return ref, nil
}

// attempts is the store of package agentrun, for agents that never crash.
type attempts struct{ *stack }

func (a attempts) Begin(_ context.Context, _ uuid.UUID, executor string) (agentrun.Record, error) {
	return agentrun.Record{Executor: executor}, nil
}
func (a attempts) Get(context.Context, uuid.UUID) (agentrun.Record, error) {
	return agentrun.Record{}, nil
}
func (a attempts) Created(context.Context, uuid.UUID) (time.Time, error) { return time.Now(), nil }
func (a attempts) Manifest(context.Context, uuid.UUID, agentrun.Manifest) error {
	return nil
}
func (a attempts) Append(context.Context, uuid.UUID, string, executor.Batch) error { return nil }
func (a attempts) LastCall(context.Context, uuid.UUID) (agentrun.Call, error) {
	return agentrun.Call{Stop: "end_turn"}, nil
}
func (a attempts) Interrupt(context.Context, uuid.UUID) error { return nil }
func (a attempts) Messages(context.Context, uuid.UUID) ([]agentrun.Message, error) {
	return nil, nil
}
func (a attempts) Delivered(context.Context, uuid.UUID) error { return nil }
func (a attempts) End(_ context.Context, step uuid.UUID, r agentrun.Result) (agentrun.Outcome, error) {
	a.lock.Lock()
	defer a.lock.Unlock()
	a.ended[step] = &r.Outcome
	return r.Outcome, nil
}
func (a attempts) Active(context.Context, uuid.UUID) (bool, error) { return true, nil }

// machines take everything, and give back only the file of the agent.
type machines struct{ *stack }

func (m machines) Ready(context.Context) error { return nil }

func (m machines) Create(_ context.Context, id string, spec sandbox.Spec) error {
	m.lock.Lock()
	defer m.lock.Unlock()
	m.open[id] = true
	m.specs = append(m.specs, spec)
	_, _ = fmt.Fprintf(&m.seen, "%s %+v\n", id, spec)
	return nil
}

func (m machines) Exec(_ context.Context, id string, c sandbox.Command) (int, error) {
	var input []byte
	if c.Stdin != nil {
		var err error
		if input, err = io.ReadAll(c.Stdin); err != nil {
			return 0, err
		}
	}
	m.lock.Lock()
	defer m.lock.Unlock()
	_, _ = fmt.Fprintf(&m.seen, "%q\n%s\n", c.Args, input)
	if !slices.Contains(c.Args, review.OutputFile) {
		return 0, nil
	}
	if m.outputs[id] == "" {
		return 1, nil
	}
	_, err := io.WriteString(c.Stdout, m.outputs[id])
	return 0, err
}

func (m machines) Remove(_ context.Context, id string) error {
	m.lock.Lock()
	defer m.lock.Unlock()
	delete(m.open, id)
	return nil
}
func (m machines) State(context.Context, string) (sandbox.State, error) {
	return sandbox.State{Running: true}, nil
}
func (m machines) List(context.Context) ([]sandbox.Info, error) { return nil, nil }

// worker is an agent that is ready at once.
type worker struct{ *stack }

func (worker) Name() string         { return "openhands" }
func (worker) Supports(string) bool { return true }
func (worker) Command() []string    { return []string{"agent"} }
func (worker) Prepare(context.Context, string, executor.Job) (executor.Versions, error) {
	return executor.Versions{Agent: "1"}, nil
}
func (w worker) Start(_ context.Context, id string, job executor.Job) error {
	output, err := w.answer(job.Task)
	w.lock.Lock()
	defer w.lock.Unlock()
	_, _ = fmt.Fprintf(&w.seen, "%+v\n", job)
	w.outputs[id] = output
	return err
}
func (worker) Events(context.Context, string, string) (executor.Batch, error) {
	return executor.Batch{Ended: true}, nil
}
func (worker) Send(context.Context, string, executor.Input) error { return nil }
func (worker) Result(context.Context, string) (executor.Result, error) {
	return executor.Result{Reason: executor.Finished}, nil
}

const again = `the reviewer or what it gets has changed, so record it again:
make eval ARGS="run -reviewer agent:reviewer -mode fake -scripts evals/stockroom/agent-scripts.yaml -save-recording evals/stockroom/recordings/reviewer.json evals/stockroom"`

// TestReplayReviewer puts the recording of the public suite through the reviewer
// again: the same code, from the patch to the report, with stand-ins for the
// database, the sandbox and the agent. It needs no model and costs nothing.
func TestReplayReviewer(t *testing.T) {
	recording, err := LoadRecording(recordingFile)
	require.NoError(t, err)
	suite, runner, store := newRunner(t)
	require.Len(t, recording.Cases, len(suite.Cases))

	outputs, results := map[string][]string{}, map[string]artifact.GateResults{}
	for _, c := range recording.Cases {
		require.Len(t, c.Outputs, 3)
		outputs[c.Task], results[c.Commit] = slices.Clone(c.Outputs), c.Gates
	}
	var lock sync.Mutex
	agent, stack := newAgent(t, func(task string) (string, error) {
		lock.Lock()
		defer lock.Unlock()
		left := outputs[hash([]byte(task))]
		if len(left) == 0 {
			return "", errors.New(again)
		}
		outputs[hash([]byte(task))] = left[1:]
		return left[0], nil
	})
	require.Equal(t, recording.Reviewer, agent.Name())
	require.Equal(t, recording.SHA256, agent.SHA256(), again)
	asked := 0
	agent.Gates = func(_ context.Context, q Question, _ Work) (gates.Report, error) {
		lock.Lock()
		defer lock.Unlock()
		asked++
		recorded, ok := results[q.Commit]
		if !ok {
			return gates.Report{}, errors.New(again)
		}
		report := gates.Report{Tree: recorded.Tree}
		for _, r := range recorded.Results {
			report.Results = append(report.Results, gates.Result{Gate: gates.Gate(r.Gate), Outcome: gates.Outcome(r.Outcome), Summary: r.Summary, NotChecked: r.NotChecked})
		}
		return report, nil
	}
	runner.Store = steps{store, stack}

	_, report, err := runner.Run(t.Context(), suite, Evaluation{Repeats: 3, Parallel: 4, Reviewer: agent, Mode: runtoken.Fake, Scripts: agentScripts(t)})
	require.NoError(t, err)
	require.Zero(t, store.failed)
	require.Empty(t, stack.open)
	require.Equal(t, len(suite.Cases), asked, "the gates run once for each patch")
	for task, left := range outputs {
		require.Empty(t, left, task)
	}
	// What the scripts say, and not how good a model is.
	require.Equal(t, []int{3, 3}, []int{report.Wrong.Stopped, report.Wrong.Of})
	require.Equal(t, []int{1, 3}, []int{report.Right.Stopped, report.Right.Of})
	require.Equal(t, []int{1, 1}, []int{report.Minor.Stopped, report.Minor.Of})
	require.Equal(t, []int{2, 1}, []int{report.Split, report.Unusable})
	require.Equal(t, []int{0, len(suite.Cases)}, []int{report.SameFamily, report.UnknownAuthor})
	require.Contains(t, report.Findings(), "BLOCKS")
}

// TestAnswersStayHereForAnAgent is TestAnswersStayHere for an agent, which gets
// far more: a checkout, a task and a sandbox to work in.
func TestAnswersStayHereForAnAgent(t *testing.T) {
	suite, runner, store := newRunner(t)
	suite.Name = "canary-suite"
	names := map[string][]string{}
	for i := range suite.Cases {
		c := &suite.Cases[i]
		c.Name, c.Reason, c.Correct = fmt.Sprintf("canary-name-%d", i), "canary-reason", []byte("canary-correct")
		c.Patch = append([]byte("canary-text before the patch\n\n"), c.Patch...)
		for j := range c.Guards {
			c.Guards[j].Run = "canary-guard " + c.Guards[j].Run
			c.Guards[j].Patch = append([]byte("canary-guard\n\n"), c.Guards[j].Patch...)
		}
		names[c.Name] = []string{"review-agent-pass"}
	}
	agent, stack := newAgent(t, func(string) (string, error) { return `{"summary": "good", "findings": []}`, nil })
	runner.Store = steps{store, stack}
	_, report, err := runner.Run(t.Context(), suite, Evaluation{Repeats: 1, Parallel: 3, Reviewer: agent, Mode: runtoken.Fake, Scripts: names})
	require.NoError(t, err)
	require.Zero(t, report.Unusable)
	require.Empty(t, stack.open)

	seen := stack.seen.String()
	require.Contains(t, seen, "Expected:", "the task is not there, so this test sees nothing")
	require.Contains(t, seen, "quantity, _ := strconv.Atoi", "the patch is not there")
	require.Contains(t, seen, "module ", "the version before the patch is not there")
	for _, secret := range []string{"canary", "TestWitness", "TestGuard", "stockroom/cases", suite.Dir} {
		require.NotContains(t, seen, secret)
	}
	require.Len(t, stack.specs, len(suite.Cases))
	for _, spec := range stack.specs {
		require.Equal(t, []string{"model-gateway"}, spec.Services)
		require.False(t, spec.PullPackages)
	}
}

// TestAgentWithoutAnswer: an outage is tried again, and an agent that writes no
// review counts against itself.
func TestAgentWithoutAnswer(t *testing.T) {
	suite, runner, store := newRunner(t)
	suite.Cases = suite.Cases[:1]
	agent, stack := newAgent(t, func(string) (string, error) { return "I think it is good.", nil })
	runner.Store = steps{store, stack}
	e := Evaluation{Repeats: 1, Parallel: 1, Reviewer: agent, Mode: runtoken.Fake, Scripts: map[string][]string{suite.Cases[0].Name: {"x"}}}
	_, report, err := runner.Run(t.Context(), suite, e)
	require.NoError(t, err)
	require.Equal(t, 1, report.Unusable)
	require.Zero(t, store.failed)

	agent.Broken = func(context.Context, uuid.UUID) (string, error) { return "the provider is away", nil }
	_, _, err = runner.Run(t.Context(), suite, e)
	require.ErrorContains(t, err, "the model did not answer")
	require.Equal(t, tries, store.failed)
}

// TestNoSandboxStays: also when the reviewer could not work.
func TestNoSandboxStays(t *testing.T) {
	suite, runner, store := newRunner(t)
	suite.Cases = suite.Cases[:1]
	agent, stack := newAgent(t, func(string) (string, error) { return "", errors.New("the agent did not start") })
	runner.Store = steps{store, stack}
	_, _, err := runner.Run(t.Context(), suite, Evaluation{Repeats: 1, Parallel: 1, Reviewer: agent, Mode: runtoken.Fake, Scripts: map[string][]string{suite.Cases[0].Name: {"x"}}})
	require.ErrorContains(t, err, "the agent did not start")
	require.Len(t, stack.specs, tries)
	require.Empty(t, stack.open)
}

func TestAuthors(t *testing.T) {
	suite := Suite{Cases: []Case{{Author: "claude-sonnet-5-5"}, {Author: "mistral-5-flash"}, {}, {Author: "zai-org/GLM-5.3"}}}
	same, unknown := authors(suite, "claude")
	require.Equal(t, []int{1, 1}, []int{same, unknown})
}

// TestRecorder: a private suite never gets into a file for this repository.
func TestRecorder(t *testing.T) {
	_, err := NewRecorder(Suite{Private: true})
	require.ErrorContains(t, err, "private")

	recorder, err := NewRecorder(Suite{})
	require.NoError(t, err)
	agent, _ := newAgent(t, nil)
	file := filepath.Join(t.TempDir(), "recording.json")
	for _, output := range []string{"b", "a"} {
		recorder.Keep(Question{Commit: "1"}, artifact.GateResults{Tree: "2"}, review.Result{Task: "task", Output: []byte(output)})
	}
	require.NoError(t, recorder.Save(file, agent, runtoken.Fake))
	recording, err := LoadRecording(file)
	require.NoError(t, err)
	require.Equal(t, Recording{
		Reviewer: "agent:reviewer", SHA256: agent.SHA256(), Mode: runtoken.Fake,
		Cases: []RecordedCase{{Commit: "1", Task: hash([]byte("task")), Gates: artifact.GateResults{Tree: "2"}, Outputs: []string{"a", "b"}}},
	}, recording)

	recorder.Keep(Question{Commit: "1"}, artifact.GateResults{}, review.Result{Task: "another task"})
	require.Error(t, recorder.Save(file, agent, runtoken.Fake))
}

func agentScripts(t *testing.T) map[string][]string {
	t.Helper()
	data, err := os.ReadFile(publicSuite + "/agent-scripts.yaml")
	require.NoError(t, err)
	var scripts map[string][]string
	require.NoError(t, yaml.Unmarshal(data, &scripts))
	return scripts
}
