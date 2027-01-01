package pipeline

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tada/internal/artifact"
	"tada/internal/backlog"
	"tada/internal/definition"
	"tada/internal/gates"
	"tada/internal/gates/rule"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/promotion"
)

// notes makes the texts of agents that the pull request shows, out of what this
// run left. It is the only way for them to GitHub (threat T20): promotion.NewNotes
// cleans and limits them, and the scan leaves out what looks like a secret.
func (a *Activities) notes(ctx context.Context, in StepInput, step uuid.UUID, run db.GetRunRow, found gates.Findings, review artifact.ReviewFindings, results []db.ListResultsForTreeRow, unaccepted []string, closing *backlog.ClosingNote) (*promotion.Notes, error) {
	if !in.Plan.Typed && closing == nil {
		return nil, nil
	}
	if !in.Plan.Typed { // only its closing note
		return promotion.NewNotesWith(in.Tree, nil, closing, a.scan(ctx, in, step, run))
	}
	plan, err := a.lastPlan(ctx, in.Run)
	if err != nil {
		return nil, err
	}
	raw := notesOf(plan, found, review, unaccepted)
	for _, r := range results {
		if !gates.Outcome(r.Outcome).Good() {
			raw = append(raw, promotion.Note{Kind: promotion.NoteFailed, About: r.Gate, Text: r.Summary})
		}
	}
	if in.Unready != "" {
		raw = append(raw, promotion.Note{Kind: promotion.NoteFailed, About: "how the run ended", Text: in.Unready})
	}
	return promotion.NewNotesWith(in.Tree, raw, closing, a.scan(ctx, in, step, run))
}

// scan says which texts look like they have a secret in them.
func (a *Activities) scan(ctx context.Context, in StepInput, step uuid.UUID, run db.GetRunRow) func([]string) ([]bool, error) {
	return func(texts []string) ([]bool, error) {
		change, remove, err := a.change(ctx, step, run, in)
		if err != nil {
			return nil, err
		}
		defer remove()
		return a.Gates.SecretsIn(ctx, change, texts)
	}
}

// lastPlan is what the agent that made the change wrote about it. Nil: it left
// none that can be used.
func (a *Activities) lastPlan(ctx context.Context, run uuid.UUID) (*artifact.Plan, error) {
	written, err := db.New(a.Pool).FindPlanOfRun(ctx, pg.UUID(run))
	if errors.Is(err, pgx.ErrNoRows) || err == nil && written.SchemaVersion < 2 { // other fields
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	content, err := a.artifacts().Written(ctx, written.StepID.Bytes, definition.Plan)
	if err != nil {
		return nil, err
	}
	var plan artifact.Plan
	if err := json.Unmarshal(content, &plan); err != nil || plan.Problem != "" {
		return nil, err
	}
	return &plan, nil
}

// notesOf collects the texts, as the agents wrote them.
func notesOf(plan *artifact.Plan, found gates.Findings, review artifact.ReviewFindings, unaccepted []string) (all []promotion.Note) {
	add := func(kind promotion.NoteKind, about, text string) {
		all = append(all, promotion.Note{Kind: kind, About: about, Text: text})
	}
	if plan != nil {
		for _, text := range plan.Assumptions {
			add(promotion.NoteAssumption, "", text)
		}
		for _, text := range plan.NotDone {
			add(promotion.NoteNotDone, "", text)
		}
	}
	if found.TestIntegrity != nil {
		for _, t := range found.TestIntegrity.Changed {
			add(promotion.NoteChangedTest, t.ID(), cmp.Or(t.Reason, "The agent gives no reason."))
		}
	}
	if found.Dependencies != nil {
		// What the repository asks for itself comes before what that brings along.
		changed := slices.Clone(found.Dependencies.Changed)
		slices.SortStableFunc(changed, func(a, b rule.Dependency) int {
			switch {
			case a.Direct == b.Direct:
				return 0
			case a.Direct:
				return -1
			}
			return 1
		})
		for _, d := range changed {
			text := "new"
			if len(d.Before) > 0 {
				text = "before: " + strings.Join(d.Before, ", ")
			}
			if !d.Direct {
				text += ", needed by another package"
			}
			add(promotion.NotePackage, strings.Join([]string{d.System, d.Name, d.Version}, " "), text+", licence "+cmp.Or(d.Licence, "unknown"))
		}
	}
	for _, f := range review.Findings {
		about := f.File
		if about != "" && f.Line > 0 {
			about = fmt.Sprintf("%s:%d", about, f.Line)
		}
		all = append(all, promotion.Note{Kind: promotion.NoteFinding, Blocks: f.Blocks, About: about, Text: strings.TrimSpace(f.Severity + ": " + f.Title + ". " + f.Explanation)})
	}
	for _, gate := range unaccepted {
		at := slices.IndexFunc(review.Warnings, func(w artifact.WarningReview) bool { return w.Gate == gate })
		if at < 0 && review.Tree == "" {
			add(promotion.NoteWarning, gate, "No reviewer has judged whether it is acceptable.")
			continue
		}
		if at < 0 {
			add(promotion.NoteWarning, gate, "The reviewer does not say whether it is acceptable.")
			continue
		}
		add(promotion.NoteWarning, gate, review.Warnings[at].Explanation)
	}
	for _, text := range review.NotChecked {
		add(promotion.NoteNotChecked, "", text)
	}
	return all
}

// unaccepted are the gates that warned, and of which no reviewer says that this is
// right for the change.
func unaccepted(results []db.ListResultsForTreeRow, review artifact.ReviewFindings) (names []string) {
	for _, r := range results {
		if gates.Outcome(r.Outcome) == gates.Warned && !slices.ContainsFunc(review.Warnings, func(w artifact.WarningReview) bool { return w.Gate == r.Gate && w.Acceptable }) {
			names = append(names, r.Gate)
		}
	}
	return names
}

func (a *Activities) results(ctx context.Context, in StepInput) ([]db.ListResultsForTreeRow, error) {
	return db.New(a.Pool).ListResultsForTree(ctx, db.ListResultsForTreeParams{TreeHash: in.Tree, RunID: pg.UUID(in.Run)})
}
