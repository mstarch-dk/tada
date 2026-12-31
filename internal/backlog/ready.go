package backlog

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
	"tada/internal/pg"
)

// Whether an item says enough for an agent: fixed rules, before anybody is paid.

// proposals are the types of work that the type of an item stands for. Of the
// others, a person says what they are.
var proposals = map[string]string{"bug": "bug_fix", "feature": "small_feature", "enhancement": "small_feature"}

// withCriteria are the types of work that are done when each criterion is met.
var withCriteria = []string{"small_feature"}

// lacking names everything that is missing for this type of work, or nothing. An
// item that is a feature needs its criteria also when it is released as something
// else.
func lacking(number, itemType, workType, body string, criteria int) string {
	var all []string
	if strings.TrimSpace(body) == "" {
		all = append(all, "no description, and an agent gets nothing else")
	}
	if criteria == 0 && (slices.Contains(withCriteria, workType) || slices.Contains(withCriteria, proposals[itemType])) {
		all = append(all, "no acceptance criteria, and a feature needs them: how does somebody see that it is done?")
	}
	if len(all) == 0 {
		return ""
	}
	return number + " has " + strings.Join(all, "; and it has ")
}

// check says for the preview everything that holds back an item. release looks
// again, and stops at the first one.
func (b Backlog) check(ctx context.Context, item *PreviewItem) (err error) {
	q := db.New(b.Pool)
	item.Type = proposals[item.Item.Type]
	if item.Refused = unfit(item.Number, item.State, item.ForPerson, false); item.Refused != "" {
		return nil
	}
	if item.Earlier, err = earlier(ctx, q, pg.UUID(item.ID)); err != nil {
		return err
	}
	if item.RefusedWork, item.OverruledReason, err = refusedNow(ctx, q, pg.UUID(item.ID)); err != nil {
		return err
	}
	all := []string{lacking(item.Number, item.Item.Type, item.Type, item.Body, len(item.AcceptanceCriteria))}
	if len(item.AcceptanceCriteria) == 0 && all[0] == "" {
		why, err := unfinished(ctx, q, pg.UUID(item.ID), item.Number)
		if err != nil {
			return err
		}
		all = append(all, why)
	}
	all = append(all, blocking(item.Number, item.RefusedWork))
	if err := MayRead(ctx, q, pg.UUID(item.ID)); errors.As(err, new(refusal)) {
		all = append(all, item.Number+": "+err.Error())
	} else if err != nil {
		return err
	}
	item.Refused = strings.Join(slices.DeleteFunc(all, func(why string) bool { return why == "" }), ". ")
	return nil
}

// alike adds the likely duplicates.
func (b Backlog) alike(ctx context.Context, items []PreviewItem) error {
	ids := each(items, func(i PreviewItem) pgtype.UUID { return pg.UUID(i.ID) })
	found, err := similar(ctx, db.New(b.Pool), ids...)
	for i := range items {
		items[i].Similar = found[ids[i]]
	}
	return err
}

// noLonger says why a released item cannot stay released with the text that a
// person has just written, or nothing.
func noLonger(ctx context.Context, q *db.Queries, item db.WorkItem) (string, error) {
	criteria, err := q.ListCriteria(ctx, item.ID)
	if err != nil {
		return "", err
	}
	if why := lacking(item.Number, item.Type.String, item.ReleaseType.String, item.Body, len(checklist(criteria, "acceptance"))); why != "" {
		return why, nil
	}
	found, _, err := refusedNow(ctx, q, item.ID)
	return blocking(item.Number, found), err
}
