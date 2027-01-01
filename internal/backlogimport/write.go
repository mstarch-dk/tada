package backlogimport

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
	"tada/internal/pg"
)

// Write stores a plan in the backlog of a repository. q belongs to a transaction
// in which act_as says who imports. Nothing is released, and what the plan names
// as a loss is not there. A number that exists already ends it. It does not ask
// who may: use Import.
func Write(ctx context.Context, q *db.Queries, repository uuid.UUID, p Plan) error {
	id := pg.UUID(repository)
	settings, err := q.LockBacklog(ctx, id)
	if err != nil {
		return fmt.Errorf("the backlog of the repository: %w", err)
	}
	if p.Prefix != "" && p.Prefix != settings.ItemPrefix {
		if err := q.UpdateBacklog(ctx, db.UpdateBacklogParams{RepositoryID: id, ItemPrefix: p.Prefix, DoneDefaults: settings.DoneDefaults, DefaultMode: settings.DefaultMode, ReviewPolicy: settings.ReviewPolicy, ReviewRules: settings.ReviewRules, ReviewAskers: settings.ReviewAskers, ReviewAskerRules: settings.ReviewAskerRules}); err != nil {
			return err
		}
	}
	goals := map[string]pgtype.UUID{}
	for _, m := range p.Milestones {
		due, err := day(m.Due)
		if err != nil {
			return err
		}
		if goals[m.Key], err = q.ImportMilestone(ctx, db.ImportMilestoneParams{RepositoryID: id, Key: m.Key, Title: m.Title, DueDate: due, Archived: m.Archived}); err != nil {
			return fmt.Errorf("%s: %w", m.Key, err)
		}
	}
	items := map[string]pgtype.UUID{}
	for _, i := range p.Items {
		if items[i.Number], err = writeItem(ctx, q, id, i, goals[i.Milestone], items[i.Parent]); err != nil {
			return fmt.Errorf("%s: %w", i.Number, err)
		}
	}
	for _, i := range p.Items {
		for _, other := range i.BlockedBy {
			if err := q.AddRelation(ctx, db.AddRelationParams{RepositoryID: id, ItemID: items[i.Number], Kind: "blocked_by", OtherID: items[other]}); err != nil {
				return fmt.Errorf("%s blocked by %s: %w", i.Number, other, err)
			}
		}
	}
	return nil
}

func writeItem(ctx context.Context, q *db.Queries, repository pgtype.UUID, i Item, milestone, parent pgtype.UUID) (pgtype.UUID, error) {
	due, err := day(i.Due)
	if err != nil {
		return pgtype.UUID{}, err
	}
	row := db.ImportItemParams{
		RepositoryID: repository, Number: i.Number, Type: pg.Text(i.Type), State: i.State, Title: i.Title, Body: i.Body, ParentID: parent, MilestoneID: milestone,
		ForPerson: i.ForPerson, Labels: i.Labels, Priority: pg.Text(i.Priority), DueDate: due, Plan: i.Plan, Notes: i.Notes, FinalSummary: i.FinalSummary,
		References: i.References, Documentation: some(i.Documentation), Decisions: some(i.Decisions), ChangedFiles: i.ChangedFiles,
		DeclineReason: pg.Text(i.DeclineReason), CreatedAt: at(i.CreatedAt), UpdatedAt: at(i.UpdatedAt),
	}
	if i.Rank != nil {
		row.Rank = pgtype.Float8{Float64: *i.Rank, Valid: true}
	}
	id, err := q.ImportItem(ctx, row)
	if err != nil {
		return id, err
	}
	for _, name := range i.Assignees {
		if err := q.AddAssignee(ctx, db.AddAssigneeParams{ItemID: id, Name: pg.Text(name)}); err != nil {
			return id, err
		}
	}
	for _, c := range i.Criteria {
		if err := q.SetCriterion(ctx, db.SetCriterionParams{ItemID: id, List: "acceptance", Number: c.Number, Text: c.Text, Met: c.Met}); err != nil {
			return id, err
		}
	}
	for _, c := range i.DoneList {
		if err := q.SetCriterion(ctx, db.SetCriterionParams{ItemID: id, List: "done", Number: c.Number, Text: c.Text, Met: c.Met}); err != nil {
			return id, err
		}
	}
	for _, o := range i.Questions {
		if err := q.ImportQuestion(ctx, db.ImportQuestionParams{
			ItemID: id, Number: o.Number, Text: o.Text, AskedBy: pg.Text(o.AskedBy), AskedAt: at(o.AskedAt),
			Answer: pg.Text(o.Answer), AnsweredBy: pg.Text(o.AnsweredBy), AnsweredAt: at(o.AnsweredAt),
		}); err != nil {
			return id, err
		}
	}
	for _, c := range i.Comments {
		if err := q.ImportComment(ctx, db.ImportCommentParams{ItemID: id, Number: c.Number, Text: c.Text, Author: pg.Text(c.Author), CreatedAt: at(c.At)}); err != nil {
			return id, err
		}
	}
	// Who reported it is only here: created_by is a person whom tada knows.
	created := Event{Field: "created", After: map[string]string{"number": i.Number}, By: i.Reporter, At: i.CreatedAt}
	for _, e := range append([]Event{created}, i.History...) {
		before, err := document(e.Before)
		if err != nil {
			return id, err
		}
		after, err := document(e.After)
		if err != nil {
			return id, err
		}
		if err := q.ImportHistory(ctx, db.ImportHistoryParams{
			RepositoryID: repository, ItemID: id, Field: e.Field, Before: before, After: after, Actor: pg.Text(e.By), OccurredAt: at(e.At),
		}); err != nil {
			return id, err
		}
	}
	return id, nil
}

func at(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: !t.IsZero()} }

// some avoids NULL: a draft comes without these lists.
func some(s []string) []string { return append([]string{}, s...) }

func day(s string) (pgtype.Date, error) {
	if s == "" {
		return pgtype.Date{}, nil
	}
	t, err := time.Parse(time.DateOnly, s)
	return pgtype.Date{Time: t, Valid: true}, err
}

func document(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	return json.Marshal(v)
}
