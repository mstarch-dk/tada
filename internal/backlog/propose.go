package backlog

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
	"tada/internal/modelgateway"
)

// Proposal is the answer to a run that proposed an item.
type Proposal struct {
	Number string
	Known  bool // a run for the same item had proposed it already
	Left   int  // how many more this run may propose
}

// ProposeAsAgent adds a draft for work that a run noticed, as Create does it: with
// the relation to the item of the run, and at most five for each run. Of the
// change, only the title, the text, the type and new criteria count. A person
// needs a text to decide, so there must be one.
func (b Backlog) ProposeAsAgent(ctx context.Context, a Actor, repository uuid.UUID, c Change) (p Proposal, err error) {
	if a.kind != run {
		return p, refuse(ErrForbidden, "only an agent of tada proposes, and this is %s", a.what())
	}
	if c.Body == nil || strings.TrimSpace(*c.Body) == "" {
		return p, refuse(ErrInvalid, "the description is empty")
	}
	id, known, err := b.create(ctx, a, repository, c)
	if err != nil {
		return p, err
	}
	q := db.New(b.Pool)
	if p.Number, err = q.GetItemNumber(ctx, pgUUID(id)); err != nil {
		return p, missing(err, "item")
	}
	count, err := q.CountItemsOfRun(ctx, pgUUID(a.run))
	p.Known, p.Left = known, max(0, mostDrafts-int(count))
	return p, err
}

// redacted is a proposal without secrets: people who may not see the transcript
// read it, and an export can publish it.
func redacted(c Change) Change {
	clean := func(s *string) *string {
		if s == nil {
			return nil
		}
		without := modelgateway.Redact(*s, nil)
		return &without
	}
	c.Title, c.Body = clean(c.Title), clean(c.Body)
	add := make([]string, len(c.Criteria.Add))
	for i, s := range c.Criteria.Add {
		add[i] = modelgateway.Redact(s, nil)
	}
	c.Criteria.Add = add
	set := make([]string, len(c.Criteria.Set))
	for i, s := range c.Criteria.Set {
		set[i] = modelgateway.Redact(s, nil)
	}
	c.Criteria.Set = set
	return c
}

// Similar is an item that is perhaps about the same as another one.
type Similar struct{ Number, Title, State string }

// similar finds at most five likely duplicates of each item, by the words of the
// titles and texts, the most alike first. Also declined ones: the answer was no
// before. The items are of one repository.
func similar(ctx context.Context, q *db.Queries, items ...pgtype.UUID) (map[pgtype.UUID][]Similar, error) {
	rows, err := q.ListSimilarItems(ctx, items)
	if err != nil {
		return nil, err
	}
	found := map[pgtype.UUID][]Similar{}
	for _, r := range rows {
		found[r.ItemID] = append(found[r.ItemID], Similar{r.Number, r.Title, r.State})
	}
	return found, nil
}
