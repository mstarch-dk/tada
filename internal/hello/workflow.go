// Package hello is the thinnest path through the whole platform: a workflow
// whose activity uses every backing service. The end-to-end test starts it.
package hello

import (
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

// TaskQueue is where the worker takes workflows from.
const TaskQueue = "orchestrator"

// Input says who to greet and which repository in the staging Forgejo gets a
// branch, as owner/name.
type Input struct {
	Name       string
	Repository string
}

// Workflow runs the activity Record. A change to it must still replay the
// history in testdata; see TestReplay.
func Workflow(ctx workflow.Context, in Input) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Second,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 5},
	})
	var activities *Activities // only names the method
	return workflow.ExecuteActivity(ctx, activities.Record, in).Get(ctx, nil)
}
