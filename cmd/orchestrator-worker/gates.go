package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"tada/internal/gates"
	"tada/internal/pipeline"
)

// flowGates connects the gates to the flow.
type flowGates struct {
	runner *gates.Runner
	store  gates.Store
}

func change(c pipeline.Change) gates.Change {
	return gates.Change{Step: c.Step, Repository: gates.Repository(c.Clone), Base: c.Base, Commit: c.Commit, Snapshot: c.Snapshot, Pull: c.Pull, Plan: c.Plan, Work: c.Work, Tiers: c.Tiers, Last: c.Last, TimedOut: c.TimedOut}
}

func (g flowGates) Baseline(ctx context.Context, c pipeline.Change) (string, error) {
	_, err := g.runner.Baseline(ctx, change(c))
	if errors.Is(err, gates.ErrMainBroken) {
		return err.Error(), nil
	}
	return "", err
}

func (g flowGates) Judge(ctx context.Context, c pipeline.Change) (pipeline.Verdict, error) {
	report, err := g.runner.Run(ctx, change(c))
	if err != nil {
		return pipeline.Verdict{}, err
	}
	var bad []string
	for _, result := range report.Results {
		if !result.Outcome.Good() {
			bad = append(bad, fmt.Sprintf("%s: %s", result.Gate, result.Summary))
		}
	}
	// The flow counts the tries, so only the answer to the first one matters.
	var open []string
	if c.Last {
		for _, gate := range report.Open() {
			open = append(open, string(gate))
		}
	}
	var timedOut []string
	for _, gate := range report.TimedOut() {
		timedOut = append(timedOut, string(gate))
	}
	return pipeline.Verdict{
		TimedOut: timedOut,
		Safe:     report.Safe(), Open: open, Passed: report.Passed(), Tree: report.Tree, Stop: report.Decide(1) == gates.ToPerson, Summary: strings.Join(bad, "; "),
		AnotherReview: report.Tier != nil && report.Tier.AnotherReview,
	}, nil
}

func (g flowGates) Findings(ctx context.Context, run uuid.UUID, tree string) (gates.Findings, error) {
	return g.store.Findings(ctx, run, tree)
}

func (g flowGates) SecretsIn(ctx context.Context, c pipeline.Change, texts []string) ([]bool, error) {
	return g.runner.SecretsIn(ctx, change(c), texts)
}

func (g flowGates) Feedback(ctx context.Context, step uuid.UUID) (string, error) {
	report, err := g.store.Begin(ctx, step) // a step that has ended has its report
	if err != nil {
		return "", err
	}
	if report == nil {
		return "", fmt.Errorf("the gates of step %s have no report", step)
	}
	return report.Feedback(), nil
}
