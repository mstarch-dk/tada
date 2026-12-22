package evals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"tada/internal/agentrun"
	"tada/internal/agentrunner"
	"tada/internal/artifact"
	"tada/internal/definition"
	"tada/internal/gates"
	"tada/internal/review"
	"tada/internal/runtoken"
)

// AgentReview is an agent from a definition as a reviewer, as a pipeline runs
// it: the gates first, and then the agent with their results and the diff. It
// stops a patch when a finding blocks. What the gates say does not count: that
// is another reviewer.
type AgentReview struct {
	Agent  definition.Agent
	Prompt definition.Prompt
	// Runs has no Issuer: each repeat has its own credentials.
	Runs      agentrun.Runner
	Artifacts review.Artifacts
	// Gates returns the report about the patch of a question.
	Gates func(ctx context.Context, q Question, w Work) (gates.Report, error)
	// About returns the data level of a run, for its manifest.
	About func(ctx context.Context, run uuid.UUID) (level string, err error)
	// Broken says why the last call of a model failed, or nothing if it did not.
	Broken func(ctx context.Context, step uuid.UUID) (string, error)
	Sign   func(lifetime time.Duration, claims runtoken.Claims) (string, error)
	// Keep gets every review, for a recording. Nil for none.
	Keep func(q Question, results artifact.GateResults, r review.Result)

	lock    sync.Mutex
	reports map[string]*judged // by the commit of the patch
}

type judged struct {
	sync.Mutex
	report *gates.Report
}

var _ Reviewer = (*AgentReview)(nil)

// Name implements Reviewer.
func (a *AgentReview) Name() string { return "agent:" + a.Agent.Name }

// SHA256 implements Reviewer. An empty task has the form of the answer. The
// program and its version are in the manifest of each run.
func (a *AgentReview) SHA256() string {
	task, _ := review.Task(a.Prompt, review.Input{})        //nolint:errcheck // Check was called before
	data, _ := json.Marshal([]any{a.Agent, a.Prompt, task}) //nolint:errchkjson // only texts and numbers
	return hash(data)
}

// UsesModel implements Reviewer.
func (a *AgentReview) UsesModel() bool { return true }

// Family is that of the model.
func (a *AgentReview) Family() string { return definition.Known.Models[a.Agent.Model.Primary] }

// Review implements Reviewer.
func (a *AgentReview) Review(ctx context.Context, q Question, w Work) (_ Answer, _ string, err error) {
	report, err := a.report(ctx, q, w)
	if err != nil {
		return "", "", fmt.Errorf("gates: %w", err)
	}
	results, err := a.handOver(ctx, q, w, report)
	if err != nil {
		return "", "", err
	}
	step, err := w.Step(ctx, "review")
	if err != nil {
		return "", "", err
	}
	// A repeat that could not work is tried again as another run, so nobody comes
	// back to this sandbox. After any other end it is gone already.
	defer func() {
		if err != nil {
			ending, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
			defer cancel()
			err = errors.Join(err, a.Runs.Sandboxes.Remove(ending, step.String()))
		}
	}()
	level, err := a.About(ctx, w.Run)
	if err != nil {
		return "", "", err
	}
	instructions, err := contextFiles(ctx, q)
	if err != nil {
		return "", "", err
	}
	runs := a.Runs
	runs.Issuer = issuer{a, w.Claims}
	reviewer := review.Reviewer{Agent: a.Agent, Prompt: a.Prompt, Runs: &runs, Artifacts: a.Artifacts}
	result, err := reviewer.Review(ctx, review.Job{
		Run: w.Run, Step: step, Title: q.Title, Body: q.Body, Snapshot: q.Snapshot, Context: instructions,
		Files:       func(ctx context.Context, to io.Writer) error { return q.Clone.Archive(ctx, q.Base, to) },
		GatewayMode: w.Claims.Mode, DataLevel: level,
	})
	if err != nil {
		return "", "", err
	}
	switch result.Reason {
	case agentrun.Finished:
	case agentrun.OverLimit, agentrun.Failed:
		// A provider that is away, or a replay without a recording, says nothing
		// about the reviewer.
		if broken, err := a.Broken(ctx, step); err != nil || broken != "" {
			return "", "", errors.Join(err, fmt.Errorf("the model did not answer: %s", broken))
		}
		a.keep(q, results, result)
		return None, shorten("there is no review: " + result.Detail), nil
	default:
		return "", "", fmt.Errorf("the agent did not finish (%s): %s", result.Reason, result.Detail)
	}
	a.keep(q, results, result)
	return a.verdict(ctx, w)
}

func (a *AgentReview) keep(q Question, results artifact.GateResults, r review.Result) {
	if a.Keep != nil {
		a.Keep(q, results, r)
	}
}

// report asks for the results of the gates once for each patch: they do not
// change, and the tests of a repository can take many minutes.
func (a *AgentReview) report(ctx context.Context, q Question, w Work) (gates.Report, error) {
	a.lock.Lock()
	if a.reports == nil {
		a.reports = map[string]*judged{}
	}
	j := a.reports[q.Commit]
	if j == nil {
		j = &judged{}
		a.reports[q.Commit] = j
	}
	a.lock.Unlock()
	j.Lock()
	defer j.Unlock()
	if j.report != nil {
		return *j.report, nil
	}
	report, err := a.Gates(ctx, q, w)
	if err == nil {
		j.report = &report
	}
	return report, err
}

// handOver writes what the reviewer reads, in a step of tada.
func (a *AgentReview) handOver(ctx context.Context, q Question, w Work, report gates.Report) (artifact.GateResults, error) {
	about, err := q.Clone.Read(ctx, q.Commit)
	if err != nil {
		return artifact.GateResults{}, err
	}
	files, err := q.Clone.Changed(ctx, q.Base, q.Commit)
	if err != nil {
		return artifact.GateResults{}, err
	}
	if report.Tree != about.Tree {
		return artifact.GateResults{}, errors.New("the report of the gates is about another change")
	}
	diff := artifact.Diff{Base: q.Base, Commit: q.Commit, Tree: about.Tree}
	for _, file := range files {
		diff.Files = append(diff.Files, file.Path)
	}
	diff.SetPatch([]byte(q.Patch))
	results := gateResults(report)

	step, err := w.Step(ctx, "handover")
	if err != nil {
		return results, err
	}
	// Somebody outside tada wrote the patch, and its code ran in the gates.
	if _, err := a.Artifacts.Begin(ctx, step, nil, true); err != nil {
		return results, err
	}
	for _, content := range []artifact.Content{diff, results} {
		if _, err := a.Artifacts.Write(ctx, step, content); err != nil {
			return results, err
		}
	}
	return results, nil
}

// gateResults is the report without the commands, whose output is long and has
// durations, which would make each replay another question.
func gateResults(report gates.Report) artifact.GateResults {
	results := artifact.GateResults{Tree: report.Tree}
	for _, r := range report.Results {
		result := artifact.GateResult{Gate: string(r.Gate), Outcome: string(r.Outcome), Summary: strings.TrimSpace(r.Summary), NotChecked: r.NotChecked}
		if runes := []rune(result.Summary); len(runes) > 10000 {
			result.Summary = string(runes[:9999]) + "…"
		}
		if result.Summary == "" {
			result.Summary = result.Outcome
		}
		if result.NotChecked == nil {
			result.NotChecked = []string{}
		}
		results.Results = append(results.Results, result)
	}
	if n := len(results.Results); n > 0 {
		for _, gate := range report.NotRun {
			results.Results[n-1].NotChecked = append(slices.Clip(results.Results[n-1].NotChecked), fmt.Sprintf("the gate %s did not run, because this one failed", gate))
		}
	}
	return results
}

// verdict reads the findings as the next step of a pipeline does.
func (a *AgentReview) verdict(ctx context.Context, w Work) (Answer, string, error) {
	step, err := w.Step(ctx, "verdict")
	if err != nil {
		return "", "", err
	}
	refs, err := a.Artifacts.Begin(ctx, step, definition.Inputs{definition.ReviewFindings: definition.Required}, false)
	if err != nil {
		return "", "", err
	}
	if len(refs) != 1 {
		return "", "", errors.New("the reviewer finished and there are no findings")
	}
	_, content, err := a.Artifacts.Read(ctx, w.Run, step, refs[0].ID)
	if err != nil {
		return "", "", err
	}
	var findings artifact.ReviewFindings
	if err := json.Unmarshal(content, &findings); err != nil {
		return "", "", err
	}
	answer := Passed
	if review.Stops(findings) {
		answer = Stopped
	}
	return answer, shorten(review.Text(findings)), nil
}

// issuer gives the agent a token for model-gateway, and none for git.
type issuer struct {
	review *AgentReview
	claims runtoken.Claims
}

// Credentials implements agentrun.Issuer.
func (i issuer) Credentials(_ context.Context, step uuid.UUID) (agentrun.Credentials, error) {
	claims := i.claims
	claims.StepID, claims.Models = step, []string{i.review.Agent.Model.Primary}
	token, err := i.review.Sign(time.Duration(i.review.Agent.Budget.Minutes)*time.Minute+10*time.Minute, claims)
	return agentrun.Credentials{ModelToken: token}, err
}

// contextFiles are the instructions for agents in the version before the patch.
func contextFiles(ctx context.Context, q Question) (map[string]string, error) {
	all, err := q.Clone.List(ctx, q.Base)
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, file := range all {
		if !agentrunner.IsContext(file.Path) || !strings.HasPrefix(file.NewMode, "100") {
			continue
		}
		if files[file.Path], err = q.Clone.Content(ctx, file, 256<<10); err != nil {
			return nil, fmt.Errorf("the instructions for agents in %q: %w", file.Path, err)
		}
	}
	return files, nil
}
