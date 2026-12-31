package pipeline

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tada/internal/artifact"
	"tada/internal/backlog"
	"tada/internal/definition"
	"tada/internal/gates"
	"tada/internal/gates/rule"
	"tada/internal/gen/db"
	"tada/internal/gitclone"
	"tada/internal/pg"
	"tada/internal/promotion"
	"tada/internal/redact"
	"tada/internal/runcontrol"
	"tada/internal/runcreds"
)

// What the steps of a run hand to each other, as typed artifacts (ADR-0033).

// The names of the results for a commit that was refused before the gates.
const (
	protectedFiles = "protected_files" // by staging: no agent may change the file
	conflictMarks  = "conflict_marks"  // of git, in a file that the agent had to repair
	changeSize     = "change_size"     // over changelimits
	unusablePatch  = "unusable_patch"  // of an agent that a pause stopped
)

func (a *Activities) artifacts() *artifact.Store {
	return &artifact.Store{Pool: a.Pool, Objects: a.Objects}
}

// begin fixes the inputs of a step and returns them. A step that has ended
// already, by an earlier call, needs none: what it found is stored.
func (a *Activities) begin(ctx context.Context, step uuid.UUID, inputs definition.Inputs, untrusted bool) (refs []artifact.Ref, ended bool, err error) {
	refs, err = a.artifacts().Begin(ctx, step, inputs, untrusted)
	if errors.Is(err, artifact.ErrNotActive) {
		return nil, true, nil
	}
	return refs, false, err
}

// agentOf returns the definition of the agent of a step and its prompt. This
// worker can be newer than the run, so it checks the agent again.
func agentOf(set *definition.Set, in StepInput) (definition.Agent, definition.Prompt, error) {
	name := cmp.Or(in.Definition, "implementer")
	agent, ok := set.Agents[name]
	if !ok {
		return agent, definition.Prompt{}, person("there is no agent %s any more", name)
	}
	check := supportedAgent
	if slices.Contains(agent.Outputs, definition.Drafts) {
		check = supportedPlanner
	}
	if err := check(agent); err != nil {
		return agent, definition.Prompt{}, person("%v", err)
	}
	return agent, set.Prompts[agent.Prompt], nil
}

// inputs returns the texts for the prompt of an agent: what its definition names
// as inputs, and nothing else.
func (a *Activities) inputs(ctx context.Context, in StepInput, step uuid.UUID, run db.GetRunRow, agent definition.Agent) (texts map[definition.Artifact]string, ended bool, err error) {
	texts = map[definition.Artifact]string{}
	if _, ok := agent.Inputs[definition.WorkItem]; ok || !in.Plan.Typed {
		body := run.Body
		if slices.Contains(agent.Outputs, definition.Drafts) {
			body = backlog.Numbered(body)
		}
		texts[definition.WorkItem] = workItemText(run.Title, body, run.Backlog)
	}
	if reworks(agent) {
		texts[definition.Request], texts[definition.Drafts], err = backlog.PlanFor(ctx, db.New(a.Pool), in.Run)
		if err != nil {
			return nil, false, err
		}
	}
	if !in.Plan.Typed {
		feedback, err := a.feedback(ctx, in)
		if feedback != "" {
			texts[definition.GateResults] = feedback
		}
		return texts, false, err
	}
	if _, ok := agent.Inputs[definition.Answers]; ok {
		answers, err := a.answersText(ctx, in.Run)
		if err != nil {
			return nil, false, err
		}
		if answers != "" {
			texts[definition.Answers] = answers
		}
	}
	var f *db.PullFollowup
	if in.Plan.Head != nil {
		if f, err = followupOf(ctx, db.New(a.Pool), in.Run); err != nil {
			return nil, false, err
		}
	}
	if _, ok := agent.Inputs[definition.PRFeedback]; ok && f != nil {
		if texts[definition.PRFeedback], err = a.feedbackText(ctx, in); err != nil {
			return nil, false, err
		}
	}
	refs, ended, err := a.begin(ctx, step, agent.Inputs, agent.Trifecta.UntrustedContent)
	if err != nil || ended {
		return nil, ended, err
	}
	for _, ref := range refs {
		_, content, err := a.artifacts().Read(ctx, in.Run, step, ref.ID)
		if err != nil {
			return nil, false, err
		}
		if ref.Kind == definition.ReviewFindings {
			texts[ref.Kind], err = findingsText(content, in.Head.Tree)
		} else {
			texts[ref.Kind], err = inputText(ref.Kind, content)
		}
		if err != nil {
			return nil, false, fmt.Errorf("artifact %s: %w", ref.ID, err)
		}
	}
	if _, ok := agent.Inputs[definition.Plan]; ok && f != nil && texts[definition.Plan] == "" { // the first try: the plan is of the run before
		plan, err := a.lastPlanOf(ctx, *f)
		if err != nil {
			return nil, false, err
		}
		if plan != "" {
			texts[definition.Plan] = plan
		}
	}
	return texts, false, nil
}

// tryLimits of one step of an agent.
type tryLimits struct {
	calls       int
	time, quiet time.Duration
}

// limits are those that the run was started with, or the budget of the agent if
// that is lower.
func (a *Activities) limits(ctx context.Context, in StepInput, step uuid.UUID, run db.GetRunRow, agent definition.Agent) (tryLimits, error) {
	limits := tryLimits{int(run.StepLimit), time.Duration(run.TrySeconds) * time.Second, time.Duration(run.QuietSeconds) * time.Second}
	if !in.Plan.Typed {
		return limits, nil
	}
	budget := agent.Budget
	limits.calls = min(limits.calls, budget.ModelCalls)
	limits.time = min(limits.time, time.Duration(budget.Minutes)*time.Minute)
	limits.quiet = min(limits.quiet, time.Duration(budget.QuietMinutes)*time.Minute)
	return limits, runcontrol.LimitStep(ctx, a.Pool, step, budget)
}

// keepDiff writes the change of an agent as an artifact: everything between the
// base of the run and the commit that Commit will make. problem says that the
// change cannot be handed over. said is what a person says about theirs.
func (a *Activities) keepDiff(ctx context.Context, in StepInput, step uuid.UUID, repository string, patch []byte, said string) (problem string, err error) {
	c, _, remove, err := a.clone(ctx, a.remote(repository, runcreds.Branch(in.Run)))
	if err != nil {
		return "", err
	}
	defer remove()
	in.Source = in.Attempt // as Commit gets it
	commit := in.Head
	if len(patch) > 0 || !in.Unfinished && !in.Handed { // otherwise the agent before the pause has done everything, or the person changed nothing
		commit, err = write(ctx, c, in, patch)
	}
	if errors.Is(err, gitclone.ErrRefused) {
		return "", nil // Commit refuses it too, and tells the agent or a person
	}
	if err != nil {
		return "", err
	}
	diff := artifact.Diff{Base: in.Plan.Base.Commit, Commit: commit.Commit, Tree: commit.Tree}
	if commit.Tree == in.Plan.Base.Tree {
		diff.Base = in.Head.Commit // this try took everything back
	}
	files, err := c.Changed(ctx, diff.Base, diff.Commit)
	if err != nil {
		return "", err
	}
	for _, file := range files {
		diff.Files = append(diff.Files, file.Path)
	}
	whole, err := c.Patch(ctx, diff.Base, diff.Commit)
	if err != nil {
		return "", err
	}
	diff.SetPatch(whole)
	text, err := db.New(a.Pool).GetLastAnswer(ctx, pg.UUID(step))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if in.Handed {
		text = said
	}
	diff.Explanation = shorten(redact.Text(text, nil), 60000)
	_, err = a.artifacts().Write(ctx, step, diff)
	var invalid *artifact.InvalidError
	if errors.As(err, &invalid) || errors.Is(err, artifact.ErrWritten) {
		return "the change cannot be handed to the next step: " + err.Error(), nil
	}
	return "", err
}

// plan returns the gates of a step and what they have to know about the work, and
// fixes the inputs of the step: what one of them reads.
func (a *Activities) plan(ctx context.Context, in StepInput, step uuid.UUID, run db.GetRunRow) (*gates.Plan, gates.Work, error) {
	var work gates.Work
	inputs := definition.Inputs{definition.Diff: definition.Required}
	plan, err := gates.Phase1()
	if len(in.Stages) > 0 {
		followed, failed := a.version(ctx, in.Plan.Definitions)
		if failed != nil {
			return nil, work, failed
		}
		if plan, err = gates.NewPlan(in.Stages, followed.Set.Gates); err != nil {
			err = person("the gates of the step %s: %v", in.Name, err)
		}
		inputs = gateInputs(in.Stages, followed.Set.Gates)
	}
	if err != nil || !in.Plan.Typed {
		return plan, work, err
	}
	// The gates run the code of the change. It is as trusted as the diff; without
	// one, nobody knows.
	_, reads := inputs[definition.Diff]
	refs, _, err := a.begin(ctx, step, inputs, !reads)
	if err != nil {
		return nil, work, err
	}
	if work, err = a.workOf(ctx, run); err != nil {
		return nil, work, err
	}
	at := slices.IndexFunc(refs, func(ref artifact.Ref) bool { return ref.Kind == definition.Plan })
	if at < 0 {
		return plan, work, nil
	}
	_, content, err := a.artifacts().Read(ctx, in.Run, step, refs[at].ID)
	if err != nil {
		return nil, work, err
	}
	if refs[at].Version < 2 { // a plan from before this one had other fields
		return plan, work, nil
	}
	work.Plan = &artifact.Plan{}
	return plan, work, json.Unmarshal(content, work.Plan)
}

// workOf is what the gates have to know about the work of a run, without the plan
// of the agent.
func (a *Activities) workOf(ctx context.Context, run db.GetRunRow) (work gates.Work, err error) {
	// From the backlog, and not from what the agent says about the item.
	var criteria []backlog.Criterion
	if work.Type, criteria, err = backlog.WorkOf(ctx, db.New(a.Pool), run.WorkItemID.Bytes); err != nil {
		return work, err
	}
	work.Texts = map[int]string{}
	for _, c := range criteria {
		work.Criteria, work.Texts[int(c.Number)] = append(work.Criteria, int(c.Number)), c.Text
	}
	settings, err := parseSettings(run.Settings)
	if err != nil {
		return work, err
	}
	if settings.Pipeline == workName { // the type that a person confirmed for this run
		work.Type = run.WorkType
	}
	return work, nil
}

// reviewed returns what the reviewer found in the change, or nothing. In old
// histories, staging can have moved since then: that was another tree than the one of the delivery, which
// only the gates have judged.
func (a *Activities) reviewed(ctx context.Context, in StepInput, step uuid.UUID) (review artifact.ReviewFindings, err error) {
	if !in.Plan.Typed {
		return review, nil
	}
	refs, _, err := a.begin(ctx, step, definition.Inputs{definition.ReviewFindings: definition.Optional}, false)
	if err != nil || len(refs) == 0 {
		return review, err
	}
	_, content, err := a.artifacts().Read(ctx, in.Run, step, refs[0].ID)
	if err != nil {
		return review, err
	}
	if err := json.Unmarshal(content, &review); err != nil {
		return review, err
	}
	if in.Review == nil || in.Review.Missing != "" || review.Tree != in.Review.Tree { // it judged an earlier try
		return artifact.ReviewFindings{}, nil
	}
	if in.Review.Another.done(review.Tree) == 0 {
		return review, nil
	}
	// The newest one is the second. What the first one said counts as much.
	row, err := a.find(ctx, in.Run, in.Review.Step, in.Review.Attempt)
	if err != nil {
		return review, err
	}
	var first artifact.ReviewFindings
	if content, err = a.artifacts().Written(ctx, row.ID.Bytes, definition.ReviewFindings); err != nil {
		return review, err
	}
	if err := json.Unmarshal(content, &first); err != nil {
		return review, err
	}
	if first.Tree != review.Tree {
		return review, fmt.Errorf("the two reviews are about the trees %s and %s", first.Tree, review.Tree)
	}
	return both(first, review), nil
}

// both puts two reviews of one tree together. Each finding stays, and where the two
// differ about a criterion or a warning, the one that doubts counts. An answer that
// only one of them gave is an answer.
func both(first, second artifact.ReviewFindings) artifact.ReviewFindings {
	all := artifact.ReviewFindings{
		Tree:       first.Tree,
		Summary:    shorten("First reviewer: "+first.Summary, 4900) + "\n\n" + shorten("Second reviewer: "+second.Summary, 4900),
		Findings:   slices.Concat([]artifact.Finding{}, first.Findings, second.Findings),
		NotChecked: slices.Concat([]string{}, first.NotChecked, second.NotChecked),
		Criteria:   slices.Clone(first.Criteria), Warnings: slices.Clone(first.Warnings),
	}
	for _, c := range second.Criteria {
		at := slices.IndexFunc(all.Criteria, func(f artifact.CriterionReview) bool { return f.Criterion == c.Criterion })
		switch {
		case at < 0:
			all.Criteria = append(all.Criteria, c)
		case all.Criteria[at].Fits && !c.Fits:
			all.Criteria[at] = c
		}
	}
	for _, w := range second.Warnings {
		at := slices.IndexFunc(all.Warnings, func(f artifact.WarningReview) bool { return f.Gate == w.Gate })
		switch {
		case at < 0:
			all.Warnings = append(all.Warnings, w)
		case all.Warnings[at].Acceptable && !w.Acceptable:
			all.Warnings[at] = w
		}
	}
	return all
}

// tierOf is the tier for the promotion. Nil: the gates ran before there were tiers.
func tierOf(tree string, found *gates.Tier) *promotion.Tier {
	if found == nil {
		return nil
	}
	return &promotion.Tier{Tree: tree, Tier: *found}
}

// required is what a change of the pipeline work had to show, for the promotion
// (ADR-0039), and the value of runs.review. The other pipelines store nothing, and
// the promotion asks them for its fixed list of gates.
func (a *Activities) required(ctx context.Context, in StepInput, run db.GetRunRow, found gates.Findings, review artifact.ReviewFindings, unaccepted []string) (r *promotion.Requirements, verdict string, err error) {
	settings, err := parseSettings(run.Settings)
	if err != nil {
		return nil, "", err
	}
	if verdict = in.Review.verdict(); settings.Pipeline != workName {
		return nil, verdict, nil
	}
	followed, err := a.version(ctx, in.Plan.Definitions)
	if err != nil {
		return nil, "", err
	}
	flow, err := flowOf(followed, workName, in.Plan.Head != nil)
	if err != nil {
		return nil, "", err
	}
	r = &promotion.Requirements{Tree: in.Tree, Unaccepted: unaccepted, Gates: []promotion.RequiredGate{}, Reviewer: in.Review != nil || len(flow.Reviewers) > 0}
	if r.Reviewer {
		if in.Review.notDue(in.Tree) || in.Review == nil && flow.OptionalReview && !reviewDue(run.ReviewPolicy, found.Tier) {
			r.NotDue = true
		}
		if found.TestIntegrity != nil {
			r.ChangedTests = len(found.TestIntegrity.Changed)
		}
	}
	// A person decides about this warning in any case. The word of a reviewer must not
	// make a draft of the change, which would go to GitHub before that.
	if found.TestIntegrity != nil && len(found.TestIntegrity.Unread) > 0 {
		r.UnreadTests = len(found.TestIntegrity.Unread)
		r.Unaccepted = slices.DeleteFunc(slices.Clone(r.Unaccepted), func(gate string) bool {
			return slices.ContainsFunc(found.Applied, func(g gates.Applied) bool { return string(g.Gate) == gate && g.Check == gates.TestIntegrity })
		})
	}
	if r.Reviewer && !r.NotDue && (in.Review == nil || in.Review.Tree != in.Tree) { // it judged nothing, or another change
		verdict = reviewNone
	}
	if r.Reviewer && !r.NotDue { // from the report of the gates for this tree, and not from the workflow
		r.Reviews, r.Reviewed = 1, in.Review.done(in.Tree)
		if found.Tier != nil && found.Tier.AnotherReview {
			r.Reviews = 2
		}
	}
	for _, g := range found.Applied {
		r.Gates = append(r.Gates, promotion.RequiredGate{Gate: string(g.Gate), Check: string(g.Check)})
	}
	for _, g := range found.NotApplied {
		r.NotApplied = append(r.NotApplied, promotion.SkippedGate{Gate: string(g.Gate), When: g.When, Why: g.Why})
	}
	for _, gate := range found.NotRun {
		r.NotRun = append(r.NotRun, string(gate))
	}
	if verdict != reviewNone {
		for _, c := range review.Criteria {
			if !c.Fits {
				r.Doubted = append(r.Doubted, c.Criterion)
			}
		}
	}
	return r, verdict, nil
}

// criteriaOf puts what the gate criteria found together with what the reviewer
// thinks of the tests. A reviewer can only take away: a criterion whose tests do
// not fit is not shown, and one without a test stays so whatever it says.
func criteriaOf(found *rule.Criteria, review artifact.ReviewFindings) *promotion.Criteria {
	if found == nil {
		return nil
	}
	all := &promotion.Criteria{Criteria: []promotion.Criterion{}, Unknown: found.Unknown}
	for _, c := range found.Criteria {
		one := promotion.Criterion{Criterion: c}
		at := slices.IndexFunc(review.Criteria, func(r artifact.CriterionReview) bool { return r.Criterion == c.Number })
		if at >= 0 && c.Shown {
			one.Review = &promotion.Judgement{Fits: review.Criteria[at].Fits, Explanation: review.Criteria[at].Explanation}
			if !one.Review.Fits {
				one.Shown, one.Why = false, "The reviewer finds that the tests do not fit it."
			}
		}
		all.Criteria = append(all.Criteria, one)
	}
	return all
}

func gateInputs(stages [][]string, all map[string]definition.Gate) definition.Inputs {
	inputs := definition.Inputs{}
	for _, stage := range stages {
		for _, gate := range stage {
			for name, need := range all[gate].Inputs {
				if inputs[name] != definition.Required {
					inputs[name] = need
				}
			}
		}
	}
	return inputs
}

// keepRefusal writes the results of a commit that was refused, so that the next
// try reads them like those of the gates.
func (a *Activities) keepRefusal(ctx context.Context, in StepInput, step uuid.UUID, tree, check, refused string) error {
	if !in.Plan.Typed {
		return nil
	}
	inputs, untrusted := definition.Inputs{definition.Diff: definition.Required}, false
	if check == changeSize || in.Unfinished { // then keepDiff wrote none, and the names of the files are from the agent
		inputs, untrusted = definition.Inputs{}, true
	}
	_, ended, err := a.begin(ctx, step, inputs, untrusted)
	if err != nil || ended {
		return err
	}
	_, err = a.artifacts().Write(ctx, step, artifact.GateResults{Tree: tree, Results: []artifact.GateResult{{
		Gate: check, Outcome: string(gates.Failed), Summary: refused, NotChecked: []string{}, Feedback: refused,
	}}})
	return err
}
