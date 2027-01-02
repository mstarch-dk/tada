package backlog

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/auth"
	"tada/internal/gen/db"
	"tada/internal/pg"
)

// Item is one entry of a list. What follows from its relations is calculated
// when it is read.
type Item struct {
	ID, Repository       uuid.UUID
	Number               string
	Version              int32
	Title                string
	Type                 string // can be empty, as can Priority, Milestone and Parent
	State                string
	Priority             string
	Rank                 *float64
	Due                  string // as 2026-12-31
	ForPerson            bool
	Public               bool // everybody may read what is in it
	Labels, Assignees    []string
	Milestone, Parent    string // the key, and the number
	DeclineReason        string
	CreatedAt, UpdatedAt time.Time
	TakenBy              string // empty: nobody
	TakenAt              time.Time
	Released             bool
	ReleaseType          string
	ReleaseMode          string
	ReviewAskers         string // as ReviewPolicy: who may ask for a review
	ReviewPolicy         string // chosen for the item; empty: the repository decides
	Review               Review // what counts while it is released

	Criteria, CriteriaMet, OpenQuestions int32

	Blockers  []string // numbers of the items that it waits for: those that are not done
	Finished  []string // numbers of the items that it waited for: those that are done
	WaitsFor  []int32  // numbers of the requests without a yes
	Children  int32
	Blocked   bool // it is open, and waits for an item or a request
	Ready     bool // its state is ready, and nothing blocks it
	Startable bool // tada may begin it, as far as the item itself decides
}

// Filter says which items a list has. Empty fields do not matter.
type Filter struct {
	States, Types, Priorities []string
	Labels                    []string // all of them
	Milestone                 string   // its key or title
	Parent                    string   // a number
	Assignee                  string
	TakenBy                   string // a login, also for the assistants of that person, or tada
	Mine                      bool   // taken by whoever asks or by their assistants, or assigned to them
	Search                    string // in all texts
	OnlyReady, OnlyBlocked    bool
	OnlyStartable             bool // in the order in which tada should begin them
	OnlyWithQuestions         bool // with an open one
	ForPerson                 *bool

	of auth.Caller // for Mine. Only List sets it
}

// List returns the items of a repository in the order in which they should be
// done: by priority, then by hand, then the oldest first.
func (b Backlog) List(ctx context.Context, a Actor, repository uuid.UUID, f Filter) ([]Item, error) {
	if err := a.may(auth.See); err != nil {
		return nil, err
	}
	q := db.New(b.Pool)
	if err := f.check(ctx, q, pg.UUID(repository)); err != nil {
		return nil, err
	}
	if f.Mine {
		if a.caller.ID == uuid.Nil {
			return nil, refuse(ErrInvalid, "only a person, or the assistant of one, has work of their own")
		}
		f.of = a.caller
	}
	return items(ctx, q, pg.UUID(repository), pgtype.UUID{}, f)
}

// check refuses a value that does not exist. An empty list would look like an
// answer.
func (f Filter) check(ctx context.Context, q *db.Queries, repository pgtype.UUID) error {
	for _, l := range []struct {
		what          string
		have, allowed []string
	}{{"state", f.States, states}, {"type", f.Types, types}, {"priority", f.Priorities, priorities}} {
		for _, s := range l.have {
			if !slices.Contains(l.allowed, s) {
				return refuse(ErrInvalid, "the %s %q does not exist: it is one of %s", l.what, s, strings.Join(l.allowed, ", "))
			}
		}
	}
	if f.Parent != "" {
		if _, err := byNumber(ctx, q, repository, f.Parent); err != nil {
			return err
		}
	}
	if f.Milestone != "" {
		if _, err := q.FindMilestone(ctx, db.FindMilestoneParams{RepositoryID: repository, Name: f.Milestone}); err != nil {
			return missing(err, "milestone")
		}
	}
	return nil
}

func items(ctx context.Context, q *db.Queries, repository, id pgtype.UUID, f Filter) ([]Item, error) {
	filter := db.ListItemsParams{
		RepositoryID: repository, ID: id, States: list(f.States), Types: list(f.Types), Priorities: list(f.Priorities), WithLabels: list(f.Labels),
		Milestone: f.Milestone, Parent: strings.ToUpper(strings.TrimSpace(f.Parent)), Assignee: f.Assignee, TakenBy: f.TakenBy, MineOf: pg.MaybeUUID(f.of.ID), MineLogin: f.of.Login, Search: f.Search,
		OnlyReady: f.OnlyReady, OnlyBlocked: f.OnlyBlocked, OnlyStartable: f.OnlyStartable, OnlyQuestions: f.OnlyWithQuestions,
	}
	if f.ForPerson != nil {
		filter.ForPerson = pgtype.Bool{Bool: *f.ForPerson, Valid: true}
	}
	rows, err := q.ListItems(ctx, filter)
	if err != nil {
		return nil, err
	}
	found := make([]Item, len(rows))
	for i, r := range rows {
		found[i] = Item{
			ID: r.ID.Bytes, Repository: r.RepositoryID.Bytes, Number: r.Number, Version: r.Version, Title: r.Title, Type: r.Type.String, State: r.State,
			Priority: r.Priority.String, Due: day(r.DueDate), ForPerson: r.ForPerson, Public: r.Public, Labels: r.Labels, Assignees: r.Assignees,
			Milestone: r.Milestone, Parent: r.Parent, DeclineReason: r.DeclineReason.String, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time,
			TakenBy: Who(r.TakenKind, r.TakenLogin, r.TakenName, r.TakenRun), TakenAt: r.TakenAt.Time,
			Released: r.ReleasedAt.Valid, ReleaseType: r.ReleaseType.String, ReleaseMode: r.ReleaseMode.String, ReviewPolicy: r.ReviewPolicy.String, ReviewAskers: r.ReviewAskers.String,
			Criteria: r.Criteria, CriteriaMet: r.CriteriaMet, OpenQuestions: r.OpenQuestions,
			Blockers: r.Blockers, Finished: r.FinishedBlockers, WaitsFor: r.WaitsFor, Children: r.Children, Blocked: r.Blocked, Ready: r.Ready, Startable: r.Startable,
		}
		if r.ReleasedAt.Valid && r.ReleaseReview.Valid {
			found[i].Review = Review{Policy: r.ReleaseReview.String, From: r.ReleaseReviewFrom.String}
			if r.ReviewPolicy.Valid {
				found[i].Review = Review{Policy: r.ReviewPolicy.String, From: fromItem}
			}
		}
		if r.Rank.Valid {
			found[i].Rank = &r.Rank.Float64
		}
	}
	return found, nil
}

// list avoids NULL, with which nothing would be found.
func list(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func day(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format(time.DateOnly)
}

// Who names an actor for a reader.
func Who(kind, login, name string, of pgtype.UUID) string {
	switch kind {
	case person:
		return login
	case assistant:
		return name + ", the assistant of " + login
	case run:
		return "the agent of run " + uuid.UUID(of.Bytes).String()
	case tada:
		return tada
	}
	return name
}

// Link is a relation as the item sees it.
type Link struct {
	Kind   string // parent, blocked_by, related or discovered_from
	From   bool   // the other item points to this one: it is a child, or waits for it
	Number string
	Title  string
	State  string
}

// Question is one about an item.
type Question struct {
	Number     int32
	Text       string
	AskedBy    string
	AskedAt    time.Time
	Answer     string // empty: open
	AnsweredBy string
	AnsweredAt time.Time
}

// Comment is a remark on an item.
type Comment struct {
	Number int32
	Text   string
	Author string
	At     time.Time
}

// Details are everything about one item, without its history.
type Details struct {
	Item
	Body, Plan, Notes, FinalSummary                    string
	References, Documentation, Decisions, ChangedFiles []string
	Source                                             string
	AcceptanceCriteria, DoneList                       []Criterion
	Links                                              []Link
	Requests                                           []Request // that it waits for, or waited for
	Questions                                          []Question
	Comments                                           []Comment
	ClosingNotes                                       []PassedNote // of agents, the oldest first
	Work                                               Work
	Similar                                            []Similar // likely duplicates, of a draft and in the preview of a release
}

// Repository is one that tada knows.
type Repository struct {
	ID          uuid.UUID
	StagingName string // owner/name on Forgejo
	ProductName string // owner/name on the product host
}

// Repository finds one by either of its names.
func (b Backlog) Repository(ctx context.Context, a Actor, name string) (Repository, error) {
	if err := a.may(auth.See); err != nil {
		return Repository{}, err
	}
	rows, err := db.New(b.Pool).FindRepositories(ctx, name)
	switch {
	case err != nil:
		return Repository{}, err
	case len(rows) == 0:
		return Repository{}, refuse(ErrNotFound, "tada does not know the repository %q", name)
	case len(rows) > 1:
		return Repository{}, refuse(ErrInvalid, "%q is the name of repositories on several product hosts: give the name in staging, which tada repositories shows", name)
	}
	return Repository{ID: rows[0].ID.Bytes, StagingName: rows[0].StagingName, ProductName: rows[0].ProductName}, nil
}

// Find returns the id of the item with this number.
func (b Backlog) Find(ctx context.Context, a Actor, repository uuid.UUID, number string) (uuid.UUID, error) {
	if err := a.may(auth.See); err != nil {
		return uuid.Nil, err
	}
	id, err := byNumber(ctx, db.New(b.Pool), pg.UUID(repository), number)
	return id.Bytes, err
}

// Get returns one item.
func (b Backlog) Get(ctx context.Context, a Actor, id uuid.UUID) (d Details, err error) {
	if err := a.may(auth.See); err != nil {
		return Details{}, err
	}
	// One snapshot, so that the version fits everything else.
	err = pgx.BeginTxFunc(ctx, b.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		q := db.New(tx)
		if d, err = details(ctx, q, pg.UUID(id)); err == nil {
			d.Work, err = workOf(ctx, q, pg.UUID(id))
		}
		if err == nil && d.State == Draft {
			var found map[pgtype.UUID][]Similar
			found, err = similar(ctx, q, pg.UUID(id))
			d.Similar = found[pg.UUID(id)]
		}
		return err
	})
	return d, err
}

func details(ctx context.Context, q *db.Queries, id pgtype.UUID) (Details, error) {
	var d Details
	repository, err := q.GetItemRepository(ctx, id)
	if err != nil {
		return d, missing(err, "item")
	}
	found, err := items(ctx, q, repository, id, Filter{})
	if err != nil {
		return d, err
	}
	d.Item = found[0]
	texts, err := q.GetItemTexts(ctx, id)
	if err != nil {
		return d, err
	}
	d.Body, d.Plan, d.Notes, d.FinalSummary, d.Source = texts.Body, texts.Plan, texts.Notes, texts.FinalSummary, texts.SourceUrl.String
	d.References, d.Documentation, d.Decisions, d.ChangedFiles = texts.References, texts.Documentation, texts.Decisions, texts.ChangedFiles
	criteria, err := q.ListCriteria(ctx, id)
	if err != nil {
		return d, err
	}
	d.AcceptanceCriteria, d.DoneList = checklist(criteria, "acceptance"), checklist(criteria, "done")
	relations, err := q.ListRelations(ctx, id)
	if err != nil {
		return d, err
	}
	for _, r := range relations {
		d.Links = append(d.Links, Link{Kind: r.Kind, From: !r.Outgoing && r.Kind != "related", Number: r.Number, Title: r.Title, State: r.State})
	}
	if d.Requests, err = requests(ctx, q, db.ListRequestsParams{RepositoryID: repository, WaitingItem: id}); err != nil {
		return d, err
	}
	questions, err := q.ListQuestions(ctx, id)
	if err != nil {
		return d, err
	}
	for _, r := range questions {
		d.Questions = append(d.Questions, Question{
			Number: r.Number, Text: r.Text, AskedBy: Who(r.AskedKind, r.AskedLogin, r.AskedName, r.AskedRun), AskedAt: r.AskedAt.Time,
			Answer: r.Answer.String, AnsweredBy: Who(r.AnsweredKind, r.AnsweredLogin, r.AnsweredName, r.AnsweredRun), AnsweredAt: r.AnsweredAt.Time,
		})
	}
	comments, err := q.ListComments(ctx, id)
	if err != nil {
		return d, err
	}
	for _, r := range comments {
		d.Comments = append(d.Comments, Comment{Number: r.Number, Text: r.Text, Author: Who(r.Kind, r.Login, r.Name, r.RunID), At: r.CreatedAt.Time})
	}
	d.ClosingNotes, err = passedNotes(ctx, q, id)
	return d, err
}

// Entry is one change of one field.
type Entry struct {
	Field         string          // such as title, or acceptance.2 for the second criterion
	Before, After json.RawMessage // nil: it was or is empty
	By            string
	At            time.Time
	Imported      bool // it comes from an import, so tada did not see it happen
}

// History returns every change of an item, the oldest first.
func (b Backlog) History(ctx context.Context, a Actor, item uuid.UUID) ([]Entry, error) {
	return b.history(ctx, a, db.ListHistoryParams{ItemID: pg.UUID(item)})
}

// RequestHistory returns every change of a request, with answers that were
// withdrawn.
func (b Backlog) RequestHistory(ctx context.Context, a Actor, request uuid.UUID) ([]Entry, error) {
	return b.history(ctx, a, db.ListHistoryParams{RequestID: pg.UUID(request)})
}

func (b Backlog) history(ctx context.Context, a Actor, of db.ListHistoryParams) ([]Entry, error) {
	if err := a.may(auth.See); err != nil {
		return nil, err
	}
	return entries(ctx, db.New(b.Pool), of)
}

func entries(ctx context.Context, q *db.Queries, of db.ListHistoryParams) ([]Entry, error) {
	rows, err := q.ListHistory(ctx, of)
	if err != nil {
		return nil, err
	}
	found := make([]Entry, len(rows))
	for i, r := range rows {
		found[i] = Entry{Field: r.Field, Before: r.Before, After: r.After, By: Who(r.Kind, r.Login, r.Name, r.RunID), At: r.OccurredAt.Time, Imported: r.Imported}
	}
	return found, nil
}

// Milestone is a goal with its items.
type Milestone struct {
	ID          uuid.UUID
	Key         string
	Version     int32
	Title, Body string
	Due         string
	Archived    bool
	Items, Done int32
}

// Milestones lists those of a repository.
func (b Backlog) Milestones(ctx context.Context, a Actor, repository uuid.UUID) ([]Milestone, error) {
	if err := a.may(auth.See); err != nil {
		return nil, err
	}
	return milestones(ctx, db.New(b.Pool), pg.UUID(repository))
}

func milestones(ctx context.Context, q *db.Queries, repository pgtype.UUID) ([]Milestone, error) {
	rows, err := q.ListMilestones(ctx, repository)
	if err != nil {
		return nil, err
	}
	found := make([]Milestone, len(rows))
	for i, r := range rows {
		m := r.Milestone
		found[i] = Milestone{ID: m.ID.Bytes, Key: m.Key, Version: m.Version, Title: m.Title, Body: m.Body, Due: day(m.DueDate), Archived: m.ArchivedAt.Valid, Items: r.Items, Done: r.Done}
	}
	return found, nil
}

// Flow are the open items in the order that their dependencies allow.
type Flow struct {
	// Steps: the first has what can begin or has begun. Each later one waits for
	// something in the step before it.
	Steps [][]Item
	// Stuck are items that no work on other items frees: they, or something that
	// they wait for, need a person. That is a request without a yes, or an item
	// that is declined, a draft, or in needs_info or needs_person.
	Stuck []Item
}

// Flow calculates the steps. With a milestone, it shows only the items of that
// one, but still counts the others that they wait for.
func (b Backlog) Flow(ctx context.Context, a Actor, repository uuid.UUID, milestone string) (Flow, error) {
	if err := a.may(auth.See); err != nil {
		return Flow{}, err
	}
	var all, shown []Item
	var blockers []db.ListBlockersRow
	err := pgx.BeginTxFunc(ctx, b.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) (err error) {
		q := db.New(tx)
		if err := (Filter{Milestone: milestone}).check(ctx, q, pg.UUID(repository)); err != nil {
			return err
		}
		open := []string{Draft, NeedsInfo, Ready, InProgress, NeedsPerson}
		if all, err = items(ctx, q, pg.UUID(repository), pgtype.UUID{}, Filter{States: open}); err != nil {
			return err
		}
		if shown, err = items(ctx, q, pg.UUID(repository), pgtype.UUID{}, Filter{States: open, Milestone: milestone}); err != nil {
			return err
		}
		blockers, err = q.ListBlockers(ctx, pg.UUID(repository))
		return err
	})
	if err != nil {
		return Flow{}, err
	}
	return flow(all, shown, blockers), nil
}

const stuck = -1

func flow(all, shown []Item, blockers []db.ListBlockersRow) Flow {
	state := map[uuid.UUID]string{}
	for _, item := range all {
		state[item.ID] = item.State
	}
	waitsFor := map[uuid.UUID][]uuid.UUID{}
	for _, b := range blockers {
		waitsFor[b.ItemID.Bytes] = append(waitsFor[b.ItemID.Bytes], b.BlockerID.Bytes)
	}
	steps := map[uuid.UUID]int{}
	var step func(id uuid.UUID) int
	step = func(id uuid.UUID) int {
		if known, ok := steps[id]; ok {
			return known
		}
		n := 0
		switch state[id] {
		case InProgress: // it has begun, whatever it waited for
		case Ready:
			for _, other := range waitsFor[id] { // no circles: the database refuses them
				s := step(other)
				if s == stuck {
					n = stuck
					break
				}
				n = max(n, s+1)
			}
		default: // needs a person, or is a request or a declined item
			n = stuck
		}
		steps[id] = n
		return n
	}
	var f Flow
	for _, item := range shown {
		n := step(item.ID)
		if n == stuck {
			f.Stuck = append(f.Stuck, item)
			continue
		}
		for len(f.Steps) <= n {
			f.Steps = append(f.Steps, nil)
		}
		f.Steps[n] = append(f.Steps[n], item)
	}
	return f
}
