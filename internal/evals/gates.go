package evals

import (
	"context"
	"fmt"
	"strings"

	"tada/internal/gates"
)

// stepGates is the step of a run with the report of the gates.
const stepGates = "gates"

// GatesOfPhase1 is the first set of gates (ADR-0034) as a reviewer: it stops a patch that
// a gate fails. It asks no model.
type GatesOfPhase1 struct{ Runner *gates.Runner }

var _ Reviewer = GatesOfPhase1{}

// Name implements Reviewer.
func (GatesOfPhase1) Name() string { return "gates" }

// SHA256 implements Reviewer. The gates are code, so the version of tada, which
// each evaluation has, says the rest.
func (GatesOfPhase1) SHA256() string { return hash(fmt.Append(nil, gates.All)) }

// UsesModel implements Reviewer.
func (GatesOfPhase1) UsesModel() bool { return false }

// Report runs the gates. The tests of the version before the patch run only once
// for each snapshot.
func (g GatesOfPhase1) Report(ctx context.Context, q Question, w Work) (gates.Report, error) {
	change := gates.Change{Repository: gates.Repository(q.Dir), Base: q.Base, Commit: q.Commit, Snapshot: q.Snapshot}
	var err error
	if change.Step, err = w.Step(ctx, "baseline"); err != nil {
		return gates.Report{}, err
	}
	if _, err := g.Runner.Baseline(ctx, change); err != nil {
		return gates.Report{}, err
	}
	if change.Step, err = w.Step(ctx, stepGates); err != nil {
		return gates.Report{}, err
	}
	return g.Runner.Run(ctx, change)
}

// Review implements Reviewer.
func (g GatesOfPhase1) Review(ctx context.Context, q Question, w Work) (Answer, string, error) {
	report, err := g.Report(ctx, q, w)
	if err != nil {
		return "", "", err
	}
	if report.Passed() {
		return Passed, "every gate passed", nil
	}
	var failed []string
	for _, result := range report.Results {
		if !result.Outcome.Good() {
			failed = append(failed, fmt.Sprintf("%s: %s", result.Gate, result.Summary))
		}
	}
	return Stopped, shorten(strings.Join(failed, "\n")), nil
}
