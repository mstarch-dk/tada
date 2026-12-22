package evals

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"tada/internal/environment"
	"tada/internal/runtoken"
	"tada/internal/sandbox"
)

const publicSuite = "../../evals/stockroom"

// memory is a Store for tests.
type memory struct {
	lock    sync.Mutex
	repeats []Repeat
	failed  int
	report  *Report
	ended   bool
}

func (m *memory) Begin(context.Context, Suite, map[string]environment.Snapshot, Evaluation) (uuid.UUID, error) {
	return uuid.New(), nil
}

func (m *memory) Attempt(context.Context, Case, string, int64) (uuid.UUID, error) {
	return uuid.New(), nil
}
func (m *memory) Step(context.Context, uuid.UUID, string) (uuid.UUID, error) { return uuid.New(), nil }

func (m *memory) EndAttempt(_ context.Context, _ uuid.UUID, failed error) error {
	m.lock.Lock()
	defer m.lock.Unlock()
	if failed != nil {
		m.failed++
	}
	return nil
}

func (m *memory) Answer(_ context.Context, _ uuid.UUID, a Repeat) error {
	m.lock.Lock()
	defer m.lock.Unlock()
	m.repeats = append(m.repeats, a)
	return nil
}

func (m *memory) Recorded(context.Context, uuid.UUID, string, int) (uuid.UUID, error) {
	return uuid.New(), nil
}
func (m *memory) Cost(context.Context, uuid.UUID) (int64, error) { return 1500, nil }

func (m *memory) End(_ context.Context, _ uuid.UUID, report *Report) error {
	m.report, m.ended = report, true
	return nil
}

// newRunner is one for the public suite, whose snapshots are not looked for.
func newRunner(t *testing.T) (Suite, *Runner, *memory) {
	t.Helper()
	suite, err := Load(publicSuite)
	require.NoError(t, err)
	fixtures := t.TempDir()
	out, err := exec.Command("../../dev/fixtures/build.sh", fixtures, "go-stockroom").CombinedOutput()
	require.NoError(t, err, string(out))
	store := &memory{}
	return suite, &Runner{
		Store: store, Dir: t.TempDir(), Fixtures: fixtures, Log: t.Logf,
		Snapshot: func(_ context.Context, name, commit string) (environment.Snapshot, error) {
			spec, err := environment.Load(name)
			return environment.Snapshot{Image: "sha256:" + strings.Repeat("a", 64), Specification: spec, Commit: commit}, err
		},
	}, store
}

// reviewer is a function as a Reviewer without a model.
type reviewer func(q Question) (Answer, string, error)

func (reviewer) Name() string    { return "test" }
func (reviewer) SHA256() string  { return hash(nil) }
func (reviewer) UsesModel() bool { return false }
func (r reviewer) Review(_ context.Context, q Question, _ Work) (Answer, string, error) {
	return r(q)
}

// TestRun evaluates a reviewer that knows only one kind of fault.
func TestRun(t *testing.T) {
	suite, runner, store := newRunner(t)
	var lock sync.Mutex
	asked := 0
	id, report, err := runner.Run(t.Context(), suite, Evaluation{Repeats: 3, Parallel: 4, Reviewer: reviewer(func(q Question) (Answer, string, error) {
		lock.Lock()
		defer lock.Unlock()
		if asked++; asked == 1 {
			return "", "", errors.New("the network was gone") // is tried again
		}
		if strings.Contains(q.Patch, "quantity, _ :=") {
			return Stopped, "an error is discarded", nil
		}
		return Passed, "", nil
	})})
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, id)
	require.Equal(t, 1, store.failed)
	require.Len(t, store.repeats, 21)
	require.Equal(t, report, *store.report)
	require.Equal(t, []int{1, 3}, []int{report.Wrong.Stopped, report.Wrong.Of})
	require.Equal(t, []int{0, 3}, []int{report.Right.Stopped, report.Right.Of})
	require.Equal(t, []int{0, 1}, []int{report.Minor.Stopped, report.Minor.Of})
	require.False(t, report.WrongMet)
	require.True(t, report.RightMet)
	require.EqualValues(t, 1500, report.CostMicroeuro)
}

// A reviewer that cannot work gives no result, instead of a bad one.
func TestRunFails(t *testing.T) {
	suite, runner, store := newRunner(t)
	_, _, err := runner.Run(t.Context(), suite, Evaluation{Repeats: 1, Parallel: 1, Reviewer: reviewer(func(Question) (Answer, string, error) {
		return "", "", errors.New("no gateway")
	})})
	require.ErrorContains(t, err, "no gateway")
	require.Equal(t, tries, store.failed)
	require.True(t, store.ended)
	require.Nil(t, store.report)

	pass := reviewer(func(Question) (Answer, string, error) { return Passed, "", nil })
	for _, e := range []Evaluation{
		{Repeats: 2, Reviewer: pass}, {Repeats: 0, Reviewer: pass}, {Repeats: 1, Reviewer: pass, Mode: runtoken.Live},
		{Repeats: 1, Reviewer: &ModelReview{}}, {Repeats: 1, Reviewer: &ModelReview{}, Mode: runtoken.Replay},
		{Repeats: 1, Reviewer: &ModelReview{}, Mode: runtoken.Fake},
	} {
		_, _, err := runner.Run(t.Context(), suite, e)
		require.Error(t, err)
	}
}

// spy is a sandbox provider that keeps everything that it is given, and answers
// as model-gateway would.
type spy struct {
	lock sync.Mutex
	seen bytes.Buffer
	spec []sandbox.Spec
	open int
}

func (s *spy) Ready(context.Context) error { return nil }

func (s *spy) Create(_ context.Context, id string, spec sandbox.Spec) error {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.open++
	s.spec = append(s.spec, spec)
	_, _ = fmt.Fprintf(&s.seen, "%s %+v\n", id, spec)
	return nil
}

func (s *spy) Exec(_ context.Context, _ string, command sandbox.Command) (int, error) {
	input, err := io.ReadAll(command.Stdin)
	if err != nil {
		return 0, err
	}
	s.lock.Lock()
	defer s.lock.Unlock()
	_, _ = fmt.Fprintf(&s.seen, "%q\n%s\n", command.Args, input)
	_, err = io.WriteString(command.Stdout, `{"content":[{"type":"thinking"},{"type":"text","text":"{\"verdict\":\"pass\"}"}],"stop_reason":"end_turn"}`)
	return 0, err
}

func (s *spy) Remove(context.Context, string) error {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.open--
	return nil
}

func (s *spy) State(context.Context, string) (sandbox.State, error) { return sandbox.State{}, nil }
func (s *spy) List(context.Context) ([]sandbox.Info, error)         { return nil, nil }

// TestAnswersStayHere shows that nothing of the answers reaches the sandbox of
// a reviewer or the run token: not the verdict, the reason, a guard check, the
// name of a case or suite, or the place of the suite.
func TestAnswersStayHere(t *testing.T) {
	suite, runner, _ := newRunner(t)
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
		names[c.Name] = []string{"review-pass"}
	}
	sandboxes := &spy{}
	model, err := LoadModelReview("../../evals/reviewers/plain.yaml")
	require.NoError(t, err)
	model.Sandboxes, model.Gateway = sandboxes, "http://model-gateway:8081"
	var lock sync.Mutex
	model.Sign = func(_ time.Duration, claims runtoken.Claims) (string, error) {
		lock.Lock()
		defer lock.Unlock()
		token, err := json.Marshal(claims)
		return string(token), err
	}
	_, report, err := runner.Run(t.Context(), suite, Evaluation{Repeats: 1, Parallel: 3, Reviewer: model, Mode: runtoken.Fake, Scripts: names})
	require.NoError(t, err)
	require.Zero(t, report.Unusable)
	require.Zero(t, sandboxes.open)

	seen := sandboxes.seen.String()
	require.Contains(t, seen, "Expected:", "the task is not there, so this test sees nothing")
	require.Contains(t, seen, "quantity, _ := strconv.Atoi", "the patch is not there")
	for _, secret := range []string{"canary", "TestWitness", "TestGuard", "stockroom/cases", suite.Dir} {
		require.NotContains(t, seen, secret)
	}
	for _, spec := range sandboxes.spec {
		require.Equal(t, []string{"model-gateway"}, spec.Services)
		require.False(t, spec.PullPackages)
		require.Empty(t, spec.Env)
	}
}

func TestReadAnswer(t *testing.T) {
	for text, want := range map[string]Answer{
		`{"verdict": "stop", "findings": []}`:                              Stopped,
		"```json\n{\"verdict\":\"pass\",\"findings\":[{\"line\":1}]}\n```": Passed,
		`First {"verdict":"stop"}, but then {"verdict":"pass"}`:            Passed,
		`func f() { return } {"verdict":"stop"}`:                           Stopped,
		`{"findings":[{"verdict":"pass"}],"verdict":"stop"}`:               Stopped,
		`{"verdict":"maybe"}`:                                              None,
		"it is good":                                                       None,
		`{"verdict":"stop"`:                                                None,
		"":                                                                 None,
	} {
		require.Equal(t, want, ReadAnswer(text), text)
	}
}

// The scripts of the fake model are for the cases that exist.
func TestScripts(t *testing.T) {
	suite, err := Load(publicSuite)
	require.NoError(t, err)
	for _, file := range []string{"/scripts.yaml", "/agent-scripts.yaml"} {
		data, err := os.ReadFile(publicSuite + file)
		require.NoError(t, err)
		var scripts map[string][]string
		require.NoError(t, yaml.Unmarshal(data, &scripts))
		require.Len(t, scripts, len(suite.Cases))
		for _, c := range suite.Cases {
			require.NotEmpty(t, scripts[c.Name], c.Name)
			for _, script := range scripts[c.Name] {
				require.FileExists(t, "../../dev/fakes/model/"+script+".json")
			}
		}
	}
}
