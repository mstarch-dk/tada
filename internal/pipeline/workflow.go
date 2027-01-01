package pipeline

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"tada/internal/agentrun"
	"tada/internal/definition"
)

// Problems that another call of the same activity cannot solve.
const (
	// runEnded: somebody has stopped the run.
	runEnded = "RunEnded"
	// needsPerson: the message says why.
	needsPerson = "NeedsPerson"
	// tooHard is needsPerson for work that was not good enough or cost too much.
	// That says nothing against the repository.
	tooHard = "TooHard"
)

// Point is where the work begins or stands. Everything here is a reference,
// because Temporal keeps it.
type Point struct {
	Commit string
	Tree   string
}

// Plan is what stays the same during a run.
type Plan struct {
	Base Point
	// Head is the end of the pull request, where the agent of a follow-up begins. Nil
	// in every other run: it begins at Base.
	Head *Point `json:",omitempty"`
	// Change is the change with which a round of a review begins (round.go). Nil in
	// every other run. The run has made it, as far as its steps can tell.
	Change *Point `json:",omitempty"`
	// Conflict are the files in which the pull request and Base, the main of now, did
	// not fit together. Then Head is the merge of both, with the marks of git.
	Conflict []string `json:",omitempty"`
	// Product has the files with instructions for agents. It is the base, except in
	// a run from before every change stood alone.
	Product string
	// Image is the snapshot for the agent and the gates.
	Image string
	// Pipeline is what the run began with, for its manifests. Nil in runs from
	// before TASK-21.4.
	Pipeline *agentrun.Definition `json:",omitempty"`
	// Definitions is the version of the definitions that the run follows to its end.
	// 0 in a run from before TASK-21.34, which follows the newest one.
	Definitions int `json:",omitempty"`
	// Typed says that the steps hand over typed artifacts, and that the budgets
	// of the definitions count. Not so in runs from before TASK-21.26.
	Typed bool `json:",omitempty"`
}

// StepInput says which step to do. The same input always means the same step.
type StepInput struct {
	Run     uuid.UUID
	Attempt int
	// Name of the step of an agent or of gates, from the definition. Empty in the
	// workflow BugFix, whose steps have fixed names.
	Name string `json:",omitempty"`
	// Definition of the agent of this step, and Stages of its gates. Empty in the
	// workflow BugFix, which has the implementer and the gates of phase 1.
	Definition string     `json:",omitempty"`
	Stages     [][]string `json:",omitempty"`
	// Tiers are the rules for the tier of the change, for its gates.
	Tiers *definition.Tiers `json:",omitempty"`
	Plan  Plan
	// Head is the end of the branch of the run.
	Head Point
	// Onto is only for old histories: a newer staging on which the change was judged.
	Onto string
	// Tree is the one that passed the gates, for the delivery.
	Tree string
	// From is the step with the input of this one, and Source its attempt.
	From   string
	Source int
	// Agent is the step whose agent made the change, for its explanation.
	Agent string `json:",omitempty"`
	// Awaits: an await_input follows this step of an agent, so the run can wait
	// for a person. runs.mode says whether it does.
	Awaits bool `json:",omitempty"`
	// Last: no agent works after these gates.
	Last bool `json:",omitempty"`
	// Review is what a reviewer said about the newest change. Nil if none has
	// worked on it yet.
	Review *Review `json:",omitempty"`
	// Unfinished: Head has work of an agent that was stopped by a pause, and no
	// agent has finished it. For Commit: the patch is from such an agent.
	Unfinished bool `json:",omitempty"`
	// Handed: a person made the newest change, after they had taken the run over.
	// For Commit: the patch is theirs.
	Handed bool `json:",omitempty"`
	// TimedOut is that of the last verdict about Head. The gates may judge the same
	// change again then.
	TimedOut []string `json:",omitempty"`
	// Unready is for Deliver, after the last try: why the change is not good enough.
	// Then it can only become a draft, and otherwise nothing is delivered.
	Unready string `json:",omitempty"`
}

// Committed is the work of an agent on the branch of the run.
type Committed struct {
	Head Point
	// Refused says that a file changed that no agent may change, or that the change
	// is too large. Nothing was pushed then.
	Refused string
}

// Delivery is the change of a run, for a person to decide about.
type Delivery struct {
	Staging Point
	// Moved is only for old histories: the new end of staging, when another change
	// was faster. Now each change stands alone, so it is always empty.
	Moved string
	// Draft says what is missing in a change that becomes a draft. Empty: it is
	// none, and with StepInput.Unready nothing was delivered.
	Draft string `json:",omitempty"`
}

// Ending of a run.
type Ending struct {
	Run    uuid.UUID
	Status string // succeeded, failed for a person, or stopped with With
	Reason string // or what a planner has made
	// With is how the agent ended the run without a change, as in
	// agentrun.Outcome.Ended. Empty for every other end. The plan has the rest.
	With string `json:",omitempty"`
	// Draft: the run succeeded with a change that is not finished.
	Draft bool `json:",omitempty"`
	// TooHard: the run failed, and nothing speaks against the repository.
	TooHard bool `json:",omitempty"`
}

// activities are tried this often, 15 times in about 20 minutes. Then a person
// looks.
func activities(ctx workflow.Context, limit time.Duration, attempts int32) workflow.Context {
	return workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: limit,
		HeartbeatTimeout:    30 * time.Second, // a killed worker is noticed after this time
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval: 2 * time.Second, BackoffCoefficient: 2, MaximumInterval: 2 * time.Minute,
			MaximumAttempts: attempts,
		},
	})
}

// BugFix is the fixed flow of phase 1. It is only here for runs that began with
// it: new ones use Pipeline. Do not change it, or their histories, such as those
// in testdata, no longer replay.
func BugFix(ctx workflow.Context, run uuid.UUID) error {
	return end(ctx, Ending{Run: run}, flow(ctx, run))
}

// end ends the run. ending has what is known about it without a problem, and err
// is why a person has to take over, or nil.
func end(ctx workflow.Context, ending Ending, err error) error {
	ending.Status = "succeeded"
	if ending.With != "" {
		ending.Status = "stopped"
	}
	if err != nil {
		ending = Ending{Run: ending.Run, Status: "failed", Reason: reason(err), TooHard: isTooHard(err)}
	}
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 5 * time.Minute,
		HeartbeatTimeout:    30 * time.Second,
		RetryPolicy:         &temporal.RetryPolicy{MaximumInterval: 2 * time.Minute}, // until it works
	})
	var a *Activities
	return workflow.ExecuteActivity(ctx, a.End, ending).Get(ctx, nil)
}

func reason(err error) string {
	var known *temporal.ApplicationError
	if errors.As(err, &known) && (known.Type() == needsPerson || known.Type() == tooHard) {
		return known.Message()
	}
	var child *temporal.ChildWorkflowExecutionError
	if errors.As(err, &child) && child.Unwrap() != nil {
		err = child.Unwrap() // without the names and ids of the workflow
	}
	return "tada could not go on: " + err.Error()
}

func person(format string, args ...any) error {
	return temporal.NewNonRetryableApplicationError(fmt.Sprintf(format, args...), needsPerson, nil)
}

// hard is person for work that was too hard.
func hard(format string, args ...any) error {
	return temporal.NewNonRetryableApplicationError(fmt.Sprintf(format, args...), tooHard, nil)
}

func isTooHard(err error) bool {
	var known *temporal.ApplicationError
	return errors.As(err, &known) && known.Type() == tooHard
}

func flow(ctx workflow.Context, run uuid.UUID) error {
	var a *Activities
	short, long := activities(ctx, 15*time.Minute, 15), activities(ctx, 6*time.Hour, 15)
	// Hostile code can end its own sandbox, which looks like a gate that broke.
	judging := activities(ctx, 6*time.Hour, gateAttempts)

	var plan Plan
	if err := workflow.ExecuteActivity(short, a.Start, run, 0).Get(ctx, &plan); err != nil {
		return err
	}
	// How often each step ran. The attempt of a step is its number in the run.
	count := map[string]int{}
	in := StepInput{Run: run, Plan: plan, Head: plan.Base}
	do := func(ctx workflow.Context, step string, activity, result any) error {
		count[step]++
		in.Attempt = count[step]
		return workflow.ExecuteActivity(ctx, activity, in).Get(ctx, result)
	}

	if err := do(judging, stepBaseline, a.Baseline, nil); err != nil {
		return err
	}
	for try, lost := 1, 0; ; try++ {
		for { // in.From and in.Source have the feedback of the last try
			var outcome agentrun.Outcome
			if err := do(long, stepImplement, a.Implement, &outcome); err != nil {
				return err
			}
			if outcome.Reason == agentrun.Finished {
				break
			}
			if lost++; outcome.Reason != agentrun.SandboxLost || lost > maxLost {
				return person("the agent did not finish (%s): %s", outcome.Reason, outcome.Detail)
			}
		}

		in.From, in.Source = stepImplement, count[stepImplement]
		var committed Committed
		if err := do(short, stepCommit, a.Commit, &committed); err != nil {
			return err
		}
		problem := committed.Refused
		in.From, in.Source = stepCommit, count[stepCommit]
		if problem == "" {
			in.Head = committed.Head
			verdict, err := judge(short, judging, &in, do)
			if err != nil || verdict.Passed {
				return err
			}
			if verdict.Stop {
				return person("the gates refused the change: %s", verdict.Summary)
			}
			problem = verdict.Summary
			in.From, in.Source = stepGates, count[stepGates]
		}
		if try >= maxTries {
			return person("the change was not good enough after %d tries of the agent: %s", try, problem)
		}
	}
}

// judge brings the change to staging if it passes the gates.
func judge(short, judging workflow.Context, in *StepInput, do func(workflow.Context, string, any, any) error) (Verdict, error) {
	var a *Activities
	for updates := 0; ; updates++ {
		var verdict Verdict
		if err := do(judging, stepGates, a.Judge, &verdict); err != nil {
			return Verdict{}, err
		}
		if !verdict.Passed {
			if in.Onto != "" {
				// The agent has not seen the newer staging, so it cannot repair this.
				return Verdict{}, person("the change passed the gates, but not together with a newer change in staging: %s", verdict.Summary)
			}
			return verdict, nil
		}
		in.Tree = verdict.Tree
		var delivery Delivery
		if err := do(short, stepDeliver, a.Deliver, &delivery); err != nil || delivery.Moved == "" {
			return verdict, err
		}
		// Staging would get another tree than the one that was judged. So the
		// gates judge the change again, on the newer staging.
		if updates >= maxUpdates {
			return Verdict{}, person("staging moved %d times while the gates ran", updates+1)
		}
		in.Onto = delivery.Moved
		if err := do(judging, stepBaseline, a.Baseline, nil); err != nil {
			return Verdict{}, err
		}
	}
}
