package bugfix

import (
	"context"

	"github.com/google/uuid"

	"tada/internal/environment"
)

// Gates decide whether a change is good enough for a person to look at. All
// calls can be repeated with the same step.
type Gates interface {
	// Baseline records how the tests of change.Base go, before anything is
	// compared with them, and ends the step. broken says why nothing can be
	// judged; then a person must look.
	Baseline(ctx context.Context, change Change) (broken string, err error)
	// Judge runs all gates and ends the step. An error means that a gate could
	// not work, and not that the change is bad.
	Judge(ctx context.Context, change Change) (Verdict, error)
	// Feedback tells the agent what a step found, after Judge.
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
}

// Verdict of all gates about one tree.
type Verdict struct {
	Passed bool
	Tree   string
	// Stop means that another try cannot help.
	Stop bool
	// Summary is for people. It can have text from untrusted code in it.
	Summary string
}
