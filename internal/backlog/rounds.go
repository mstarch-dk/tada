package backlog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/auth"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/untrusted"
)

// Round is one time that a person sent an agent to change a plan.
type Round struct {
	Number       int32
	Run          uuid.UUID
	Request      string
	ChangedParts string // what was new in the specification, or empty
	StartedBy    string
	StartedAt    time.Time
	FaultsBefore int32
	FaultsAfter  int32     // when the run ended
	Outcome      string    // empty: it goes on
	Reason       string    // of the end
	EndedAt      time.Time // zero: it goes on
	Changes      []RoundChange
}

// RoundChange is what a round did to one item, from its first to its last step.
type RoundChange struct {
	Number, Title  string
	Added, Removed bool
	Reason         string // why it was removed
	Moved          bool   // to another place in the order
	// Edited: a person had edited or added it before the agent changed it.
	Edited bool
	Fields []FieldChange
}

// FieldChange is a text before and after a round.
type FieldChange struct{ Name, Before, After string }

func (c RoundChange) line() string {
	var said []string
	switch {
	case c.Added && c.Removed:
		said = append(said, "added and removed again")
	case c.Added:
		said = append(said, "added")
	case c.Removed:
		said = append(said, "removed: "+oneLine(c.Reason))
	}
	if c.Moved && !c.Added {
		said = append(said, "moved")
	}
	if !c.Added && len(c.Fields) > 0 {
		var names []string
		for _, f := range c.Fields {
			names = append(names, f.Name)
		}
		said = append(said, "changed: "+strings.Join(names, ", "))
	}
	return fmt.Sprintf("%s %s: %s", c.Number, untrusted.Shorten(oneLine(c.Title), 100), strings.Join(said, "; "))
}

// roundsOf builds the overview of each round from the history, which has every
// change with its run.
func roundsOf(ctx context.Context, q *db.Queries, p *plan) ([]Round, error) {
	rows, err := q.ListPlanRounds(ctx, p.epic.ID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	rounds, runs := make([]Round, len(rows)), make([]pgtype.UUID, len(rows))
	for i, r := range rows {
		runs[i] = r.RunID
		rounds[i] = Round{
			Number: r.Number, Run: r.RunID.Bytes, Request: r.Request, ChangedParts: r.ChangedParts, StartedBy: r.Login, StartedAt: r.StartedAt.Time,
			FaultsBefore: r.FaultsBefore, FaultsAfter: r.FaultsAfter.Int32, Outcome: r.Outcome.String, Reason: r.OutcomeReason.String, EndedAt: r.EndedAt.Time,
		}
	}
	history, err := q.ListChangesOfRounds(ctx, runs)
	if err != nil {
		return nil, err
	}
	for len(history) > 0 {
		n := 1
		for n < len(history) && history[n].ItemID == history[0].ItemID {
			n++
		}
		edited := false
		mine := map[int][]db.ListChangesOfRoundsRow{}
		touched := map[int]bool{}
		for _, h := range history[:n] {
			if h.Kind != run && h.Kind != tada {
				edited = true
			}
			if at := slices.Index(runs, h.RunID); at >= 0 && h.Kind == run {
				if _, known := mine[at]; !known {
					touched[at] = edited
				}
				mine[at] = append(mine[at], h)
			}
		}
		for at := range rounds {
			if c, ok := summed(mine[at], history[0].ItemID == p.epic.ID); ok {
				c.Number, c.Title, c.Edited = history[0].Number, history[0].Title, touched[at]
				rounds[at].Changes = append(rounds[at].Changes, c)
			}
		}
		history = history[n:]
	}
	return rounds, nil
}

// summed puts the entries of one item and one round together. What was turned
// back in the same round is not there, and neither are the lines of tada.
func summed(history []db.ListChangesOfRoundsRow, epic bool) (c RoundChange, any bool) {
	type change struct {
		name          string
		before, after string
	}
	var changes []*change
	set := func(name, before, after string) {
		for _, known := range changes {
			if known.name == name {
				known.after = after
				return
			}
		}
		changes = append(changes, &change{name, before, after})
	}
	plain := func(data []byte) string {
		var s string
		if json.Unmarshal(data, &s) != nil {
			return strings.Trim(string(data), `"`)
		}
		return s
	}
	var waits [2][]string // removed and added
	var places [2]float64
	for _, h := range history {
		before, after := plain(h.Before), plain(h.After)
		switch {
		case h.Field == "created":
			c.Added = true
		case h.Field == "state":
			c.Removed = after == Declined
		case h.Field == "decline_reason":
			c.Reason = after
		case h.Field == "title":
			set("title", before, after)
		case h.Field == "for_person":
			set("for a person", before, after)
		case h.Field == "body" && epic:
			set("what is not covered", leftOut(before), leftOut(after))
			_, said, _ := strings.Cut(before, aboutLine)
			_, says, _ := strings.Cut(after, aboutLine)
			set("summary", said, says)
		case h.Field == "body":
			set("description", described(before), described(after))
		case h.Field == "planned":
			var was, is placed
			if h.Before == nil || json.Unmarshal(h.Before, &was) != nil || json.Unmarshal(h.After, &is) != nil {
				continue
			}
			if places[0] == 0 {
				places[0] = was.Place
			}
			places[1] = is.Place
			set("type of work", was.Work, is.Work)
			set("expected lines", strconv.Itoa(was.Lines), strconv.Itoa(is.Lines))
			set("covered parts", strings.Trim(fmt.Sprint(was.Covers), "[]"), strings.Trim(fmt.Sprint(is.Covers), "[]"))
		case h.Field == "blocked_by":
			for side, number := range []string{before, after} {
				if number == "" {
					continue
				}
				// Removed and added again is no change.
				if at := slices.Index(waits[1-side], number); at >= 0 {
					waits[1-side] = slices.Delete(waits[1-side], at, at+1)
				} else {
					waits[side] = append(waits[side], number)
				}
			}
		case strings.HasPrefix(h.Field, "acceptance."):
			var was, is struct{ Text string }
			if errors.Join(orEmpty(h.Before, &was), orEmpty(h.After, &is)) == nil {
				set("criterion "+strings.TrimPrefix(h.Field, "acceptance."), was.Text, is.Text)
			}
		}
	}
	c.Moved = places[0] != places[1]
	if len(waits[0])+len(waits[1]) > 0 {
		set("waits for", listed("not any more: ", waits[0]), listed("now also: ", waits[1]))
	}
	for _, one := range changes {
		if one.before != one.after {
			c.Fields = append(c.Fields, FieldChange{one.name, one.before, one.after})
		}
	}
	return c, c.Added || c.Removed || c.Moved || len(c.Fields) > 0
}

func orEmpty(data []byte, to any) error {
	if data == nil {
		return nil
	}
	return json.Unmarshal(data, to)
}

func listed(what string, numbers []string) string {
	if len(numbers) == 0 {
		return ""
	}
	return what + strings.Join(numbers, ", ")
}

// described is the text of an item without the lines of tada.
func described(body string) string {
	i := &planItem{ListPlanItemsRow: db.ListPlanItemsRow{Body: body}}
	i.read()
	return i.description
}

// leftOut has the lines about what the plan does not cover.
func leftOut(body string) string {
	top, _, _ := strings.Cut(body, aboutLine)
	top, _, _ = strings.Cut(top, "**Covered: ")
	_, top, _ = strings.Cut(top, "**Not covered: ")
	_, top, _ = strings.Cut(top, "\n")
	return strings.TrimSpace(top)
}

// roundOf says what a run changed in a plan, or nothing if it changed nothing.
func roundOf(ctx context.Context, q *db.Queries, run uuid.UUID) (string, error) {
	round, err := q.GetPlanRound(ctx, pg.UUID(run))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	p, err := loadPlan(ctx, q, round.EpicID)
	if err != nil {
		return "", err
	}
	all, err := roundsOf(ctx, q, p)
	if err != nil {
		return "", err
	}
	for _, r := range all {
		if r.Run != run || len(r.Changes) == 0 {
			continue
		}
		added, removed := 0, 0
		for _, c := range r.Changes {
			if c.Added {
				added++
			}
			if c.Removed {
				removed++
			}
		}
		return fmt.Sprintf("round %d of the plan %s: %d items added, %d removed and %d changed or moved. The plan has %d drafts and %d faults now. Nothing is released",
			r.Number, p.epic.Number, added, removed, len(r.Changes)-added-removed, len(p.numbers()), len(p.faults)), nil
	}
	return "", nil
}

// PlanView is a plan with its rounds, as a person decides about it.
type PlanView struct {
	Epic          Version
	Title, State  string
	Specification string // its number
	// NewText: the specification has a text that the plan does not know yet.
	NewText    bool
	About      string // the text of the epic, without the lists of tada
	Faults     []string
	Items      []PlanViewItem // in the order of the work, without those that were removed
	NotCovered []PlanPart
	Rounds     []Round // the newest first
	ApprovedBy string
	ApprovedAt time.Time // zero: it is not approved
}

// PlanPart is a part of the specification.
type PlanPart struct {
	Number int
	Text   string
	Reason string // of an agent, why no item covers it; empty: the plan forgets it
}

// PlanViewItem is an item of a PlanView.
type PlanViewItem struct {
	Version
	Title, State, Description, Work string
	Lines                           int
	Covers                          []int
	Criteria, WaitsFor              []string
	ForPerson                       bool
	Own                             bool // a person added it
	Edited                          bool // a person changed it
}

// Plan returns the plan of an epic or of a specification.
func (b Backlog) Plan(ctx context.Context, a Actor, id uuid.UUID) (v PlanView, err error) {
	if err := a.may(auth.See); err != nil {
		return v, err
	}
	// One moment, because the parts of it must fit together.
	err = pgx.BeginTxFunc(ctx, b.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		q := db.New(tx)
		p, err := openPlan(ctx, q, pg.UUID(id))
		if err != nil {
			return err
		}
		now, found := p.judged()
		v = PlanView{
			Epic: Version{p.epic.Number, p.epic.Version}, Title: p.epic.Title, State: p.epic.State, Specification: p.specification,
			About: p.about, Faults: found.named(p.numbers()), ApprovedAt: p.row.ApprovedAt.Time,
		}
		specification, err := q.GetWorkItem(ctx, p.row.SpecificationID)
		if err != nil {
			return err
		}
		v.NewText = !slices.Equal(Parts(specification.Body), Parts(p.row.Specification))
		if p.row.ApprovedBy.Valid {
			if v.ApprovedBy, err = q.GetLogin(ctx, p.row.ApprovedBy); err != nil {
				return err
			}
		}
		covered, reasons := map[int]bool{}, map[int]string{}
		for _, i := range p.items {
			if !i.open() {
				continue
			}
			item := PlanViewItem{
				Version: Version{i.Number, i.Version}, Title: i.Title, State: i.State, Description: i.description, Work: i.Work, Lines: i.Lines,
				Covers: i.Covers, Criteria: i.criteria, ForPerson: i.ForPerson, Own: i.Own, Edited: i.ByPeople > 0 && !i.Own,
			}
			for _, w := range i.waits {
				item.WaitsFor = append(item.WaitsFor, w.Number)
			}
			for _, c := range i.Covers {
				covered[c] = true
			}
			v.Items = append(v.Items, item)
		}
		for _, n := range now.NotCovered {
			reasons[n.Part] = n.Reason
		}
		for i, part := range Parts(p.row.Specification) {
			if !covered[i+1] {
				v.NotCovered = append(v.NotCovered, PlanPart{i + 1, part, reasons[i+1]})
			}
		}
		v.Rounds, err = roundsOf(ctx, q, p)
		slices.Reverse(v.Rounds)
		return err
	})
	return v, err
}

// ApprovePlan makes the drafts of a plan ready and ends what agents may do in it,
// also in a round that goes on. It releases nothing. seen are the epic and all
// drafts, as the person has read them.
func (b Backlog) ApprovePlan(ctx context.Context, a Actor, epic uuid.UUID, seen []Version) error {
	if err := a.decides(auth.ApprovePlan); err != nil {
		return err
	}
	repository, err := db.New(b.Pool).GetItemRepository(ctx, pg.UUID(epic))
	if err != nil {
		return missing(err, "item")
	}
	return b.write(ctx, a, repository.Bytes, func(q *db.Queries, _ db.Backlog) error {
		p, err := loadPlan(ctx, q, pg.UUID(epic))
		if err != nil {
			return err
		}
		switch {
		case p.row.ApprovedAt.Valid:
			return refuse(ErrRefused, "the plan %s is approved already", p.epic.Number)
		case !slices.Contains([]string{Draft, NeedsInfo, Ready}, p.epic.State):
			return refuse(ErrRefused, "the plan %s is %s", p.epic.Number, p.epic.State)
		}
		now := []Version{{p.epic.Number, p.epic.Version}}
		for _, i := range p.items {
			if i.State == Draft {
				now = append(now, Version{i.Number, i.Version})
			}
		}
		if len(seen) != len(now) || slices.ContainsFunc(now, func(v Version) bool { return !slices.Contains(seen, v) }) {
			return refuse(ErrChanged, "the plan %s was changed since you read it. Nothing was approved. Read it again", p.epic.Number)
		}
		// What tada writes again is not a change of the person.
		if err := q.ActAs(ctx, db.ActAsParams{Kind: tada}); err != nil {
			return err
		}
		if p, err = b.settle(ctx, q, Tada(), p.epic.ID, nil); err != nil {
			return err
		}
		if err := q.ActAs(ctx, db.ActAsParams{Kind: a.kind, PersonID: pg.MaybeUUID(a.caller.ID)}); err != nil {
			return err
		}
		ready := Ready
		for _, i := range p.items {
			if i.State != Draft {
				continue
			}
			row, err := q.LockItem(ctx, i.ID)
			if err != nil {
				return err
			}
			if err := b.edit(ctx, q, a, row, Change{State: &ready}); err != nil {
				return err
			}
		}
		row, err := q.LockItem(ctx, p.epic.ID)
		if err != nil {
			return err
		}
		if err := b.edit(ctx, q, a, row, Change{State: &ready}); err != nil {
			return err
		}
		if _, err := q.ApprovePlan(ctx, db.ApprovePlanParams{EpicID: p.epic.ID, ApprovedBy: pg.UUID(a.caller.ID)}); err != nil {
			return err
		}
		return b.audit(ctx, q, a, "plan.approved", p.epic.RepositoryID, p.epic.ID, map[string]any{"number": p.epic.Number, "items": len(now) - 1, "faults": len(p.faults)})
	})
}
