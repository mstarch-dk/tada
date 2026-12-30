package pipeline

import (
	"context"

	"github.com/google/uuid"

	"tada/internal/definition"
	"tada/internal/environment"
	"tada/internal/gates"
)

// Gates decide whether a change is good enough for a person to look at. All
// calls can be repeated with the same step.
type Gates interface {
	// Baseline records how the tests of change.Base go, before anything is
	// compared with them, and ends the step. broken says why nothing can be
	// judged; then a person must look.
	Baseline(ctx context.Context, change Change) (broken string, err error)
	// Judge runs the gates of change.Plan, and ends the step. If the inputs of the
	// step are fixed, it writes the artifact gate-results with that. An error means that a gate could
	// not work, and not that the change is bad.
	Judge(ctx context.Context, change Change) (Verdict, error)
	// Findings returns what Judge found in the change of a run, for the approver.
	Findings(ctx context.Context, run uuid.UUID, tree string) (gates.Findings, error)
	// SecretsIn says of each text whether it looks like it has a secret. The step of
	// the change runs, and does not end.
	SecretsIn(ctx context.Context, change Change, texts []string) ([]bool, error)
	// Feedback tells the agent what a step found, after Judge. Only for a run from
	// before TASK-21.26, whose gates wrote no artifact.
	Feedback(ctx context.Context, step uuid.UUID) (string, error)
}

// Change is what the gates judge.
type Change struct {
	// Step is a running step. Its id is the start of the ids of the sandboxes.
	Step uuid.UUID
	// Clone is a bare repository of tada with both commits.
	Clone        string
	Base, Commit string
	Snapshot     environment.Snapshot
	// Pull: the gates may pull packages, as the run may. Otherwise they could not
	// install what it added.
	Pull bool
	// Plan has the gates that Judge runs. Nil for Baseline.
	Plan *gates.Plan
	// Work says what the change is for, with the plan of the agent. Only for Judge.
	Work gates.Work
	// Tiers are the rules for the tier of the change. Only for Judge.
	Tiers *definition.Tiers
	// Last: the agent gets no other try. Only for Judge.
	Last bool
	// TimedOut is that of the last verdict about this change. Only for Judge.
	TimedOut []string
}

// Verdict of all gates about one tree.
type Verdict struct {
	Passed bool
	Tree   string
	// Stop means that another try cannot help.
	Stop bool
	// Safe: the checks passed without which nothing is shown on GitHub. So the
	// change can become a draft if no later try is better.
	Safe bool `json:",omitempty"`
	// Open are the gates that failed and that a person can approve in spite of,
	// after the last try and if nothing else failed.
	Open []string `json:",omitempty"`
	// Summary is for people. It can have text from untrusted code in it.
	Summary string
	// TimedOut are the gates that failed, if all of them did only because their tests
	// reached the time limit. Then nothing speaks for or against the change.
	TimedOut []string `json:",omitempty"`
	// AnotherReview: the tier of this tree asks for a second review.
	AnotherReview bool `json:",omitempty"`
}
