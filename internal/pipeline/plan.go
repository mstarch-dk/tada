package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tada/internal/agentrun"
	"tada/internal/artifact"
	"tada/internal/backlog"
	"tada/internal/executor"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/redact"
	"tada/internal/runcontrol"
)

// The plan that an agent leaves with its change (ADR-0039). It is a claim of the
// agent: nothing here or later may leave out a check because of it, except for a test that gates.AllowedTests allows.

// PlanFile is where an agent writes its plan. It is not in the repository, so it
// is no part of the change.
const PlanFile = executor.Workspace + "/plan.json"

// mostVersions of one plan are kept. The last one always is.
const mostVersions = 100

// planFormat belongs to artifact.ReadPlan, so it is not in the definition of the
// prompt.
// only: the agent makes no change yet.
func planFormat(only bool) string {
	text := fmt.Sprintf(`Leave a plan next to your change. Write it to the file %s, as one JSON object. Start it when you know what you will do, and correct it while you work. It must be complete and true at the end, for all of your work on this item, also when you were asked to correct your work:

{
  "end": "change",
  "summary": "What you change and why, in a few sentences",
  "types": ["bug_fix"],
  "criteria": [
    {"criterion": 1, "tests": [{"file": "path/in/the/repository", "name": "the name of the test"}]},
    {"criterion": 2, "not_shown": "Why no test shows it"}
  ],
  "assumptions": ["What you took for granted without a source, one thing in each text"],
  "changed_tests": [{"file": "path/in/the/repository", "name": "the name of the test", "criterion": 1, "reason": "Why the criterion needs it"}],
  "not_done": ["What belongs to the item and is not in your change"]
}

- "types" has every type of work in your change: %s.
- "criteria" has each acceptance criterion of the work item once, by its number. If the item has none, use the number 0 for the item as a whole. tada looks for each test that you name, and for its result: a criterion counts as shown only if every one of them is in its file and passed. So name the tests that would fail without your change, with the name as in TestX or TestClass::test_x, and write "not_shown" where there is none.
- "changed_tests" has each test from before your change that you change or remove, or that uses something that you change, such as a helper. New tests, and new assertions in a test, do not belong there. Write the name as in TestX or TestClass::test_x. Only for a file with data of tests, leave the name out. Such a test may only differ if the acceptance criterion with this number asks for it, and never in a refactoring. If you rename something of the product, the tests may use its new name without an entry here, if nothing else in them differs.
- A list can be empty, but not missing.

Apart from that, the checks run whatever the file says, and a person reads it.

If the task needs no change, or cannot be done as described, leave the repository as it is and write only why. Your work then ends the run:

- {"end": "question", "summary": "...", "questions": [{"id": "short-name", "text": "The question", "reason": "What depends on the answer", "options": ["An answer to choose from"]}]} if no reading of the item is sensible without an answer. If one is, take it, and write it down in "assumptions". You can leave out "options".
- {"end": "split", "summary": "...", "reason": "Why it is too large for one change", "drafts": ["The numbers of the drafts"]} if the item is too large. First propose each part with the tool backlog_propose, and name the numbers that it gives you. Without that tool, do what you can and say the rest in "not_done".
- {"end": "nothing_to_do", "summary": "...", "reason": "Why, and what you ran to see it"} if the repository already does what the item asks for.

Check that the file is valid JSON before you finish.
`, PlanFile, strings.Join(backlog.Works(), ", "))
	if only {
		text += `
This time, make only the plan. A person reads it before the work begins. Read the code, and run what you need to understand it, but make no change of the repository: it would be thrown away. Write the plan as above with "end": "change", for the change that you would make. The tests in it are those that you would write. Add these two lists:

- "steps": what you would do, in order, each as {"description": "...", "files": ["path/in/the/repository"]}.
- "risks": what could go wrong, and what you are not sure about.

If you need an answer to make a sensible plan, end with a question instead. You get the answer, and then make the plan. Where the task says to write a test or to change something, that is for later.
`
	}
	return text
}

// planOf keeps what the agent of a step writes in its plan.
func (a *Activities) planOf(in StepInput, step uuid.UUID, only bool) *agentrun.Plan {
	return &agentrun.Plan{
		File: PlanFile, Format: planFormat(only),
		Seen: func(ctx context.Context, content []byte, problem string) error {
			return a.seePlan(ctx, step, content, problem, false)
		},
		Take: func(ctx context.Context, content []byte, problem string, patch []byte) (ended, failure string, err error) {
			return a.takePlan(ctx, in, step, only, content, problem, patch)
		},
	}
}

// readPlan returns the plan as tada stores it. One that is missing or wrong
// becomes an empty plan with its problem, and never an earlier one.
func readPlan(content []byte, problem string) (artifact.Plan, error) {
	if problem == "" {
		plan, err := artifact.ReadPlan(content, func(s string) string { s, _ = clean(s); return strings.TrimSpace(s) })
		var invalid *artifact.InvalidError
		if err == nil || !errors.As(err, &invalid) {
			return plan, err
		}
		problem = err.Error()
	}
	return artifact.UnusablePlan(shorten(redact.Text(problem, nil), 1500)), nil
}

// seePlan stores a version of the plan with the time of now.
func (a *Activities) seePlan(ctx context.Context, step uuid.UUID, content []byte, problem string, last bool) error {
	plan, err := readPlan(content, problem)
	if err != nil {
		return err
	}
	q := db.New(a.Pool)
	if !last {
		count, err := q.CountPlanVersions(ctx, pg.UUID(step))
		if err != nil || count >= mostVersions {
			return err
		}
	}
	sum := sha256.Sum256(append([]byte(problem), content...))
	version := db.AddPlanVersionParams{StepID: pg.UUID(step), Sha256: hex.EncodeToString(sum[:]), Problem: pg.Text(plan.Problem)}
	if plan.Problem == "" {
		if version.Content, err = artifact.Marshal(plan); err != nil {
			return err
		}
	}
	return q.AddPlanVersion(ctx, version)
}

// takePlan writes the artifact plan of an agent that has finished, and decides
// whether the agent can end the run like this.
func (a *Activities) takePlan(ctx context.Context, in StepInput, step uuid.UUID, only bool, content []byte, problem string, patch []byte) (ended, failure string, err error) {
	if err := a.seePlan(ctx, step, content, problem, true); err != nil {
		return "", "", err
	}
	plan, err := readPlan(content, problem)
	if err != nil {
		return "", "", err
	}
	_, err = a.artifacts().Write(ctx, step, plan)
	var invalid *artifact.InvalidError
	if errors.As(err, &invalid) || errors.Is(err, artifact.ErrWritten) {
		return "", "the plan cannot be handed to the next step: " + err.Error(), nil
	}
	if err != nil {
		return "", "", err
	}
	if plan.End == artifact.EndSplit {
		if problem, err = backlog.CheckSplit(ctx, db.New(a.Pool), in.Run, plan.Drafts); err != nil {
			return "", "", err
		}
	}
	if only && plan.End == artifact.EndChange && plan.Problem == "" {
		return endPlan, "", nil // whatever it has changed is not kept
	}
	if len(in.Plan.Conflict) > 0 && len(patch) == 0 && plan.End != artifact.EndQuestion {
		if failure, err := a.stillInConflict(ctx, in); err != nil || failure != "" {
			return "", failure, err
		}
	}
	if in.Unfinished && len(patch) == 0 && in.Head.Tree != in.Plan.begins().Tree && !slices.Contains([]string{artifact.EndQuestion, artifact.EndSplit, artifact.EndNothingToDo}, plan.End) {
		// The agent before the pause had done the work, and this one agrees. Also
		// after a finding of the reviewer: the next steps need the new difference.
		repository, err := db.New(a.Pool).GetRun(ctx, pg.UUID(in.Run))
		if err != nil {
			return "", "", err
		}
		failure, err := a.keepDiff(ctx, in, step, repository.StagingName, nil, "")
		return endUnchanged, failure, err
	}
	if (in.Review.blocks() || len(in.TimedOut) > 0) && len(patch) == 0 && plan.End == artifact.EndChange && plan.Problem == "" {
		return endUnchanged, "", nil // the agent says why in its plan, and the reviewer or the gates look again
	}
	ended, failure = howEnded(plan, len(patch) > 0, in.Head != in.Plan.begins(), problem)
	if ended == artifact.EndSplit && in.Plan.Change != nil {
		return "", "the agent proposes to split the item, but its change waits for a decision already", nil
	}
	if in.Plan.Head == nil || ended == "" {
		return ended, failure, nil
	}
	if ended == artifact.EndSplit {
		return "", "the agent proposes to split the item, but its change is a pull request already", nil
	}
	return ended, failure, a.keepAnswer(ctx, in, step, plan)
}

// howEnded says how the plan of an agent ends the run, or why it cannot. now is
// a change of this try, earlier one of a try before, and drafts what is wrong
// with those of a proposal.
func howEnded(plan artifact.Plan, now, earlier bool, drafts string) (ended, failure string) {
	switch plan.End {
	case artifact.EndQuestion:
		return plan.End, ""
	case artifact.EndSplit:
		if drafts != "" {
			return "", "the agent proposes to split the item, but not into drafts that tada can use: " + drafts
		}
		return plan.End, ""
	case artifact.EndNothingToDo:
		// Its item is declined, so nothing may speak against it.
		if now || earlier {
			return "", "the agent says that there is nothing to do, but it has made a change: " + plan.Reason
		}
		return plan.End, ""
	}
	switch {
	case now:
		return "", ""
	case plan.Problem != "":
		return "", "the agent finished without a change, and tada cannot use its plan: " + plan.Problem
	}
	return "", "the agent finished without a change, but its plan has one: " + plan.Summary
}

// endOfRun is what a run says about the end of a plan.
var endOfRun = map[string]runcontrol.End{
	artifact.EndQuestion: runcontrol.Question, artifact.EndSplit: runcontrol.Split, artifact.EndNothingToDo: runcontrol.NotNeeded,
}

// endWith ends a run whose agent ended it without a change, and moves its item.
func (a *Activities) endWith(ctx context.Context, e Ending) (paused string, err error) {
	content, err := db.New(a.Pool).GetEndingPlan(ctx, db.GetEndingPlanParams{RunID: pg.UUID(e.Run), EndedWith: e.With})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	var plan artifact.Plan
	if err != nil || json.Unmarshal(content, &plan) != nil || plan.End != e.With { // trying again cannot help
		return runcontrol.Finish(ctx, a.Pool, e.Run, "failed", "tada does not find the plan with which the agent ended the run: "+e.With)
	}
	return runcontrol.FinishWith(ctx, a.Pool, e.Run, endOfRun[plan.End], func(q *db.Queries) (string, error) {
		if f, err := followupOf(ctx, q, e.Run); err != nil || f != nil {
			return endFollowup(plan), err
		}
		if d, err := roundBefore(ctx, q, e.Run); err != nil || d != nil {
			return endRound(plan), err
		}
		return backlog.Settle(ctx, q, e.Run, plan)
	})
}

func storedPlan(content []byte) (plan artifact.Plan, err error) {
	return plan, json.Unmarshal(content, &plan)
}

// planText is the plan of the try before, for the agent that writes it again.
func planText(content []byte) (string, error) {
	var plan artifact.Plan
	if err := json.Unmarshal(content, &plan); err != nil {
		return "", err
	}
	if plan.Problem != "" {
		return "tada could not use the plan of the try before: " + plan.Problem, nil
	}
	return plan.Text()
}
