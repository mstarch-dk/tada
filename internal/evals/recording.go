package evals

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"sync"

	"tada/internal/artifact"
	"tada/internal/review"
)

// Recording has what an AgentReview read and wrote about a public suite, so that
// `make test` can put it through the same code without a sandbox, a gateway or
// costs. It replays the reviewer around its agent. For the agent itself there is
// the mode replay of model-gateway, which needs the stack.
type Recording struct {
	Reviewer string `json:"reviewer"`
	// SHA256 is that of the reviewer. With another one, record again.
	SHA256 string `json:"sha256"`
	// Mode of model-gateway: fake means that scripts answered and no model.
	Mode  string         `json:"mode"`
	Cases []RecordedCase `json:"cases"`
}

// RecordedCase is one patch.
type RecordedCase struct {
	Commit string `json:"commit"` // of the patch, on the version before it
	// Task is the hash of what the agent got.
	Task  string               `json:"task_sha256"`
	Gates artifact.GateResults `json:"gates"`
	// Outputs has the file of each repeat, or an empty text if there was none.
	Outputs []string `json:"outputs"`
}

// Recorder collects a Recording. Its Keep is for AgentReview.
type Recorder struct {
	lock  sync.Mutex
	cases map[string]*RecordedCase
	err   error
}

// NewRecorder refuses a private suite: a recording has the patch and what is
// wrong with it, and this one is made to be committed (ADR-0031).
func NewRecorder(suite Suite) (*Recorder, error) {
	if suite.Private {
		return nil, errors.New("a private suite is never recorded into a file")
	}
	return &Recorder{cases: map[string]*RecordedCase{}}, nil
}

// Keep adds a review.
func (r *Recorder) Keep(q Question, results artifact.GateResults, result review.Result) {
	r.lock.Lock()
	defer r.lock.Unlock()
	c := r.cases[q.Commit]
	if c == nil {
		c = &RecordedCase{Commit: q.Commit, Task: hash([]byte(result.Task)), Gates: results}
		r.cases[q.Commit] = c
	}
	if c.Task != hash([]byte(result.Task)) {
		r.err = errors.New("two repeats of a case got another task, so this cannot be replayed")
	}
	c.Outputs = append(c.Outputs, string(result.Output))
}

// Save writes the file. The order of the repeats is not kept.
func (r *Recorder) Save(file string, reviewer Reviewer, mode string) error {
	r.lock.Lock()
	defer r.lock.Unlock()
	if r.err != nil {
		return r.err
	}
	recording := Recording{Reviewer: reviewer.Name(), SHA256: reviewer.SHA256(), Mode: mode}
	for _, commit := range slices.Sorted(maps.Keys(r.cases)) {
		c := *r.cases[commit]
		slices.Sort(c.Outputs)
		recording.Cases = append(recording.Cases, c)
	}
	data, err := json.MarshalIndent(recording, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, append(data, '\n'), 0o644) //nolint:gosec // it is public
}

// LoadRecording reads what Save wrote.
func LoadRecording(file string) (Recording, error) {
	var recording Recording
	data, err := os.ReadFile(file)
	if err == nil {
		err = json.Unmarshal(data, &recording)
	}
	if err != nil {
		return Recording{}, fmt.Errorf("the recording: %w", err)
	}
	return recording, nil
}
