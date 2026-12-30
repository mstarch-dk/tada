package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/artifact"
	"tada/internal/auth"
	"tada/internal/definition"
	"tada/internal/gen/db"
	"tada/internal/gitclone"
	"tada/internal/pg"
	"tada/internal/promotion"
	"tada/internal/redact"
	"tada/internal/runcontrol"
	"tada/internal/runcreds"
)

// The follow-up of an open pull request (TASK-21.19): another run on the same item,
// which begins at the end of the pull request and does the steps of pr_followup. It
// has its own gates, its own review, its own limits and its own change, so nothing
// of the first run counts for it. internal/promotion keeps what was said, and puts
// the change on the pull request.

// quietSeconds must pass after the last remark, so that one run answers all of them.
const quietSeconds = 300

// mostFeedback characters go to the agent.
const mostFeedback = 50000

// followupStep returns the step pr_followup of a pipeline. It is the last one.
func followupStep(pipeline definition.Pipeline) (definition.Step, bool) {
	if n := len(pipeline.Steps); n > 0 && pipeline.Steps[n-1].Kind == definition.PRFollowup {
		return pipeline.Steps[n-1], true
	}
	return definition.Step{}, false
}

// part returns the pipeline with the steps that one run does: those of a follow-up,
// or all the others.
func part(pipeline definition.Pipeline, followup bool) definition.Pipeline {
	step, ok := followupStep(pipeline)
	switch {
	case ok && followup:
		pipeline.Steps = step.Steps
	case ok:
		pipeline.Steps = pipeline.Steps[:len(pipeline.Steps)-1]
	}
	return pipeline
}

func followupOf(ctx context.Context, q *db.Queries, run uuid.UUID) (*db.PullFollowup, error) {
	f, err := q.GetFollowup(ctx, pg.UUID(run))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // most runs are none
	}
	return &f, err
}

// startFollowups makes a run for each open pull request about which something was
// said, and stops those whose pull request is not open any more. The new runs wait
// for their place, like every other one.
func startFollowups(ctx context.Context, pool *pgxpool.Pool, set *definition.Set) (problems error) {
	q := db.New(pool)
	gone, err := q.ListFollowupsToStop(ctx)
	if err != nil {
		return err
	}
	for _, f := range gone {
		_, err := runcontrol.Stop(ctx, pool, runcontrol.Target{Run: f.RunID.Bytes}, runcontrol.By{Service: workerService}, fmt.Sprintf("the pull request %d is not open any more", f.PullRequestNumber))
		if !errors.Is(err, runcontrol.ErrEnded) {
			problems = errors.Join(problems, err)
		}
	}
	pulls, err := q.ListPullsToAnswer(ctx, quietSeconds)
	if err != nil {
		return errors.Join(problems, err)
	}
	for _, seen := range pulls {
		if err := startFollowup(ctx, pool, set, seen); err != nil {
			problems = errors.Join(problems, fmt.Errorf("pull request %d of the run %s: %w", seen.PullRequestNumber, uuid.UUID(seen.RunID.Bytes), err))
		}
	}
	return problems
}

// mayFollow says how many rounds the pipeline allows, or 0 if nothing can start.
func mayFollow(set *definition.Set, p db.ListPullsToAnswerRow) (rounds int32, err error) {
	settings, err := parseSettings(p.Settings)
	if err != nil {
		return 0, err
	}
	step, ok := followupStep(set.Pipelines[settings.pipeline()])
	if !ok || int(p.Followups) >= step.MaxRounds {
		return 0, nil // internal/promotion says so on the pull request
	}
	person := auth.Caller{ID: p.StartedBy.Bytes}
	for _, role := range p.Roles {
		person.Roles = append(person.Roles, auth.Role(role))
	}
	if person.May(auth.StartRun) != nil {
		return 0, errors.New("nothing answers it, because the person who started its run may not start one any more")
	}
	return int32(step.MaxRounds), settings.check(p.DataLevel, p.RealModelInWork) //nolint:gosec // the schema has a limit
}

func startFollowup(ctx context.Context, pool *pgxpool.Pool, set *definition.Set, seen db.ListPullsToAnswerRow) error {
	if rounds, err := mayFollow(set, seen); err != nil || rounds == 0 {
		return err
	}
	return runcontrol.Alone(ctx, pool, func(q *db.Queries) error {
		if _, err := q.LockBacklog(ctx, seen.RepositoryID); err != nil {
			return err
		}
		pulls, err := q.ListPullsToAnswer(ctx, quietSeconds) // with the lock: another worker can have been faster
		if err != nil {
			return err
		}
		at := slices.IndexFunc(pulls, func(p db.ListPullsToAnswerRow) bool { return p.RunID == seen.RunID })
		if at < 0 {
			return nil
		}
		p := pulls[at]
		rounds, err := mayFollow(set, p)
		if err != nil || rounds == 0 {
			return err
		}
		run, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if err := q.CreateFollowupRun(ctx, db.CreateFollowupRunParams{ID: pg.UUID(run), OfRunID: p.RunID}); err != nil {
			return err
		}
		if err := q.CreateFollowup(ctx, db.CreateFollowupParams{
			RunID: pg.UUID(run), OfRunID: p.RunID, RepositoryID: p.RepositoryID, PullRequestNumber: p.PullRequestNumber, Number: p.Followups + 1, Rounds: rounds, HeadCommit: p.HeadCommit,
		}); err != nil {
			return err
		}
		remarks, err := q.TakeFeedback(ctx, pg.UUID(run))
		if err != nil {
			return err
		}
		if err := errors.Join(q.ActAs(ctx, db.ActAsParams{Kind: "tada"}), q.StartWorkItem(ctx, p.WorkItemID)); err != nil {
			return err
		}
		about, err := json.Marshal(map[string]any{"pull_request": p.PullRequestNumber, "of_run": uuid.UUID(p.RunID.Bytes), "round": p.Followups + 1, "rounds": rounds, "remarks": remarks})
		if err != nil {
			return err
		}
		log.Printf("the run %s answers what was said about the pull request %d", run, p.PullRequestNumber)
		return q.WriteEvent(ctx, db.WriteEventParams{
			Type: "run.started", Service: workerService, PersonID: p.StartedBy, RepositoryID: p.RepositoryID, WorkItemID: p.WorkItemID, RunID: pg.UUID(run), Data: about,
		})
	})
}

// startAt is where a follow-up begins: at the end of its pull request. Its base is
// the newest commit of main in there, so the gates judge the whole change. If the
// pull request is in conflict with the main of now, that is the base, and the run
// begins with both merged.
func (a *Activities) startAt(ctx context.Context, id uuid.UUID, run db.GetRunRow, plan *Plan) error {
	q := db.New(a.Pool)
	f, err := q.BeginFollowup(ctx, pg.UUID(id))
	if err != nil {
		return err
	}
	kept := a.remote(run.StagingName, promotion.PullRef(f.PullRequestNumber, f.HeadCommit))
	kept.Hidden = true
	c, _, remove, err := a.clone(ctx, a.remote(run.StagingName, mainBranch), kept)
	if errors.Is(err, gitclone.ErrNoBranch) {
		return person("Forgejo does not have the branch of pull request %d any more", f.PullRequestNumber)
	}
	if err != nil {
		return err
	}
	defer remove()
	head, err := point(ctx, c, "refs/tada/1")
	if err != nil {
		return err
	}
	if head.Commit != f.HeadCommit { // integrations brought it, and nobody else may
		return person("the copy of pull request %d on Forgejo is not what tada saw on GitHub", f.PullRequestNumber)
	}
	plan.Head = &head
	out, err := c.Run(ctx, "merge-base", "refs/tada/0", "refs/tada/1")
	if failed, ok := errors.AsType[*gitclone.Error](err); ok && failed.Code == 1 {
		return person("the pull request %d has nothing in common with main", f.PullRequestNumber)
	}
	if err != nil {
		return err
	}
	if plan.Base, err = point(ctx, c, strings.TrimSpace(out)); err != nil {
		return err
	}
	return a.meetMain(ctx, c, id, run, plan)
}

// meetMain merges the main of now into the branch of a run whose pull request is in
// conflict with it. The marks of git stay on this branch: the product only gets what
// the gates let through.
func (a *Activities) meetMain(ctx context.Context, c *gitclone.Clone, id uuid.UUID, run db.GetRunRow, plan *Plan) error {
	q := db.New(a.Pool)
	main, err := c.Resolve(ctx, "refs/tada/0")
	if err != nil {
		return err
	}
	// main can move between two calls of this. The first one that made the branch has
	// decided.
	branch := a.remote(run.StagingName, runcreds.Branch(id))
	tip, err := c.Fetch(ctx, branch, "refs/tada/run")
	if err == nil {
		made, err := c.Read(ctx, tip)
		if err != nil {
			return err
		}
		if len(made.Parents) != 2 {
			return person("the branch of the run has commits that tada did not make")
		}
		main = made.Parents[1]
	} else if !errors.Is(err, gitclone.ErrNoBranch) {
		return err
	}
	clash, err := promotion.Meet(ctx, c, run.ProductName, main, plan.Head.Commit)
	if err != nil {
		return err
	}
	if err := q.SetConflictFiles(ctx, db.SetConflictFilesParams{RunID: pg.UUID(id), Files: clash.Files}); err != nil {
		return err
	}
	if len(clash.Files) == 0 {
		return nil
	}
	if clash.Hopeless != "" {
		return a.leaveConflict(ctx, pg.UUID(id), clash)
	}
	base, err := c.Read(ctx, main)
	if err != nil {
		return err
	}
	commit, err := c.Write(ctx, clash.Tree, "main, in conflict with the pull request of run "+id.String(), base.Date, base.Date, plan.Head.Commit, main)
	if err != nil {
		return err
	}
	if tip != "" && tip != commit {
		return person("the branch of the run has commits that tada did not make")
	}
	if tip == "" {
		// main can have changed a protected file, which the user of a run may not
		// push. So tada-bot does it, as in follow.
		if err := a.Keeper.Close(ctx, id, run.StagingName); err != nil {
			return err
		}
		if err := c.Push(ctx, branch, commit); err != nil {
			return err
		}
	}
	plan.Base, plan.Head, plan.Conflict = Point{Commit: base.Hash, Tree: base.Tree}, &Point{Commit: commit, Tree: clash.Tree}, clash.Files
	return nil
}

// leaveConflict is for a conflict that no agent may repair. A run that began only
// for something else that was said does that, on the pull request as it is.
func (a *Activities) leaveConflict(ctx context.Context, run pgtype.UUID, clash promotion.Clash) error {
	q := db.New(a.Pool)
	rows, err := q.ListFeedbackOfRun(ctx, run)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(rows, func(r db.ListFeedbackOfRunRow) bool { return r.Kind == "conflict" }) {
		return person("the pull request does not fit together with main in %q, and %s", clash.Files, clash.Hopeless)
	}
	return q.SetConflictFiles(ctx, db.SetConflictFilesParams{RunID: run, Files: []string{}})
}

// unrepaired says what is left of the conflict in a commit, for the next try. What
// a pause has stopped may have marks.
func unrepaired(ctx context.Context, c *gitclone.Clone, in StepInput, commit Point) (string, error) {
	if len(in.Plan.Conflict) == 0 || in.Unfinished {
		return "", nil
	}
	merge, err := c.Read(ctx, in.Plan.Head.Commit)
	if err != nil {
		return "", err
	}
	files, err := promotion.Marked(ctx, c, commit.Tree, in.Plan.Base.Commit, merge.Parents[0], in.Plan.Conflict)
	if err != nil || len(files) == 0 {
		return "", err
	}
	return shorten(fmt.Sprintf("The change was not taken, because marks of the conflict are left in %q. Make it again, and write each place there so that both sides work.", files), 1900), nil
}

// refuseMarks ends the step of a commit that has marks of git, and says why. Without
// marks, it does nothing.
func (a *Activities) refuseMarks(ctx context.Context, c *gitclone.Clone, in StepInput, step uuid.UUID, run db.GetRunRow, commit Point) (string, error) {
	refused, err := unrepaired(ctx, c, in, commit)
	if err != nil || refused == "" {
		return "", err
	}
	if in.Handed {
		return refused, a.refuseHanded(ctx, in, step, run, refused)
	}
	if err := a.keepRefusal(ctx, in, step, commit.Tree, conflictMarks, refused); err != nil {
		return refused, err
	}
	return refused, a.endStep(ctx, step, "failed", refused)
}

// stillInConflict is for an agent that ends without a change. It says why the
// change cannot go on, or nothing if an earlier try has repaired all of it.
func (a *Activities) stillInConflict(ctx context.Context, in StepInput) (string, error) {
	run, err := db.New(a.Pool).GetRun(ctx, pg.UUID(in.Run))
	if err != nil {
		return "", err
	}
	c, _, remove, err := a.clone(ctx, a.remote(run.StagingName, runcreds.Branch(in.Run)))
	if err != nil {
		return "", err
	}
	defer remove()
	in.Unfinished = false
	left, err := unrepaired(ctx, c, in, in.Head)
	if left != "" {
		left = "the agent finished, but the pull request is still in conflict with main"
	}
	return left, err
}

// begins is where the first agent of the run began.
func (p Plan) begins() Point {
	if p.Head != nil {
		return *p.Head
	}
	return p.Base
}

// feedbackText is what was said about a pull request, for the agent. Every text in
// it is of somebody outside tada, so whoever calls this must mark it as data.
func (a *Activities) feedbackText(ctx context.Context, in StepInput) (string, error) {
	rows, err := db.New(a.Pool).ListFeedbackOfRun(ctx, pg.UUID(in.Run))
	if err != nil {
		return "", err
	}
	return remarksText(in.Plan.Conflict, rows), nil
}

func remarksText(conflict []string, rows []db.ListFeedbackOfRunRow) string {
	var b strings.Builder
	rows = slices.DeleteFunc(rows, func(r db.ListFeedbackOfRunRow) bool { return r.Kind == "conflict" }) // conflict is what is so now
	if len(conflict) > 0 {
		const most = 100
		b.WriteString("Conflict with main in these files:\n")
		for _, file := range conflict[:min(len(conflict), most)] {
			fmt.Fprintf(&b, "- %q\n", file)
		}
		if more := len(conflict) - most; more > 0 {
			fmt.Fprintf(&b, "- and %d more\n", more)
		}
		b.WriteString("\n")
	} else if len(rows) == 0 {
		return "The pull request was in conflict with main, and is not any more. Nothing else was said."
	}
	left := 0
	for i, r := range rows {
		about, _ := clean(r.About)
		text, _ := clean(r.Text)
		head := fmt.Sprintf("%d. ", i+1)
		switch r.Kind {
		case "check":
			head += fmt.Sprintf("The check %q failed on GitHub", about)
		case "line":
			head += fmt.Sprintf("%s wrote about %s", r.Author, about)
		case "review":
			head += r.Author + " wrote in a review"
		default:
			head += r.Author + " wrote"
		}
		part := head + ":\n" + strings.TrimSpace(text) + "\n\n"
		if len([]rune(b.String()+part)) > mostFeedback {
			left++
			continue
		}
		b.WriteString(part)
	}
	if left > 0 {
		fmt.Fprintf(&b, "%d more did not fit here. Say in your plan, in \"not_done\", that you have not seen them.\n", left)
	}
	return strings.TrimSpace(b.String())
}

// lastPlanOf returns the plan of the change that a follow-up begins with, so that
// what it says about the tests is not lost. Empty: there is none.
func (a *Activities) lastPlanOf(ctx context.Context, f db.PullFollowup) (string, error) {
	plan, err := a.lastPlan(ctx, f.OfRunID.Bytes)
	if err != nil || plan == nil {
		return "", err
	}
	return plan.Text()
}

// keepAnswer stores what the agent of a follow-up says instead of a change, for the
// comment on the pull request. It goes the same way as every text of an agent there.
func (a *Activities) keepAnswer(ctx context.Context, in StepInput, step uuid.UUID, plan artifact.Plan) error {
	var raw []promotion.Note
	for _, q := range plan.Questions {
		raw = append(raw, promotion.Note{Kind: promotion.NoteQuestion, Text: q.Text})
	}
	if plan.End == artifact.EndNothingToDo {
		raw = append(raw, promotion.Note{Kind: promotion.NoteAnswer, Text: plan.Reason})
	}
	run, err := db.New(a.Pool).GetRun(ctx, pg.UUID(in.Run))
	if err != nil {
		return err
	}
	notes, err := promotion.NewNotes(in.Head.Tree, raw, a.scan(ctx, in, step, run))
	if err != nil {
		return err
	}
	stored, err := notes.Store()
	if err != nil {
		return err
	}
	return db.New(a.Pool).SetNotes(ctx, db.SetNotesParams{ID: pg.UUID(in.Run), Notes: stored})
}

// endFollowup is the reason of a follow-up that ends without a change. Its item
// stays as it is: the pull request is still open, and the answer is there.
func endFollowup(plan artifact.Plan) string {
	reason := "the agent changed nothing in the pull request: " + plan.Reason
	if plan.End == artifact.EndQuestion {
		reason = "the agent asks on the pull request: " + plan.Questions[0].Text
	}
	return shorten(redact.Text(reason, nil), 2000)
}
