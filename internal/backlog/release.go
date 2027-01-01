package backlog

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/auth"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/runcontrol"
)

// Choice is an item that a person releases, as they have read it.
type Choice struct {
	Number  string
	Version int32
	Type    string // one of ReleaseTypes for the repository
	// Parent is the version of its parent, whose text the agent gets too.
	Parent int32
	Mode   string // empty: the default of the repository
	Review string // the review policy for the item; empty: it stays
}

// General is the pipeline for every type of work, and any other one does bug fixes.
const General = "work"

// pipelineOf the runs that tada starts by itself, from repositories.start_settings.
func pipelineOf(startSettings []byte) string {
	var settings struct {
		Pipeline string `json:"pipeline"`
	}
	if len(startSettings) > 0 && json.Unmarshal(startSettings, &settings) != nil {
		return "bugfix" // PreviewRelease says that they cannot be read
	}
	return cmp.Or(settings.Pipeline, "bugfix")
}

// ReleaseTypes are the types of work that can be released in a repository with
// these repositories.start_settings.
func ReleaseTypes(startSettings []byte) []string {
	if pipelineOf(startSettings) == General {
		return slices.Clone(workTypes)
	}
	return []string{"bug_fix"}
}

// Release lets tada do an item, as it is in this version. Only a person can.
// workType is one of ReleaseTypes for the repository. The mode is the default of the
// repository when it is empty.
func (b Backlog) Release(ctx context.Context, a Actor, id uuid.UUID, version int32, workType, mode string) error {
	if err := a.decides(auth.ReleaseItem); err != nil {
		return err
	}
	return b.writeItem(ctx, a, id, version, func(q *db.Queries, item db.WorkItem) error { return b.release(ctx, q, a, item, workType, mode, "") })
}

// ReleaseAll releases several items, or none if one refuses it. It returns their
// ids in the same order. An epic is not one of them: PreviewRelease says which
// items are in it, so that a person has seen each.
func (b Backlog) ReleaseAll(ctx context.Context, a Actor, repository uuid.UUID, items []Choice) (ids []uuid.UUID, err error) {
	if err := a.decides(auth.ReleaseItem); err != nil {
		return nil, err
	}
	switch {
	case len(items) == 0:
		return nil, refuse(ErrInvalid, "which item?")
	case len(items) > mostAtOnce:
		return nil, refuse(ErrInvalid, "at most %d items at once", mostAtOnce)
	}
	err = b.write(ctx, a, repository, func(q *db.Queries, _ db.Backlog) error {
		for _, one := range items {
			id, err := byNumber(ctx, q, pg.UUID(repository), one.Number)
			if err != nil {
				return err
			}
			if slices.Contains(ids, uuid.UUID(id.Bytes)) {
				return refuse(ErrInvalid, "%s is there twice", one.Number)
			}
			item, err := lockVersion(ctx, q, id, one.Version)
			if err == nil && item.ParentID.Valid {
				_, err = lockVersion(ctx, q, item.ParentID, one.Parent)
			}
			if err == nil {
				err = b.release(ctx, q, a, item, one.Type, one.Mode, one.Review)
			}
			if err = explain(err); len(items) > 1 && errors.As(err, new(refusal)) {
				return refuse(errors.Unwrap(err), "%s: %s. Nothing was released", one.Number, err)
			}
			if err != nil {
				return err
			}
			ids = append(ids, id.Bytes)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// unfit says why nobody can release an item now, or nothing.
func unfit(number, state string, forPerson, epic bool) string {
	switch {
	case forPerson:
		return number + " is for a person, so it cannot be released"
	case state == InProgress || state == Done || state == Declined:
		return number + " is " + state
	case epic:
		return number + " has children: release them instead"
	}
	return ""
}

// MayRead refuses an item that the agents of its repository must not get
// (ADR-0040).
func MayRead(ctx context.Context, q *db.Queries, item pgtype.UUID) error {
	may, err := q.MayAgentsRead(ctx, item)
	if err == nil && !may {
		err = refuse(ErrRefused, "tada may work without an approval in this public repository, so agents get only items that are marked as public, and this one is not: tada item edit --public")
	}
	return err
}

func (b Backlog) release(ctx context.Context, q *db.Queries, a Actor, item db.WorkItem, workType, mode, review string) error {
	if !slices.Contains(workTypes, workType) {
		return refuse(ErrInvalid, "tada cannot do the type %q: it can do %s", workType, strings.Join(workTypes, ", "))
	}
	settings, err := q.GetStartSettings(ctx, item.RepositoryID) // SetAutoStart waits for the lock of the backlog
	if err != nil {
		return err
	}
	if types := ReleaseTypes(settings.StartSettings); !slices.Contains(types, workType) {
		return refuse(ErrRefused, "in this repository tada does only %s by itself, and not %s. An administrator chooses the pipeline for all types, on the server: orchestrator-worker auto-start … on pipeline=%s", strings.Join(types, ", "), workType, General)
	}
	if mode, err = ModeOf(ctx, q, item.RepositoryID, mode); err != nil {
		return err
	}
	if err := NotWaiting(ctx, q, item.ID); err != nil {
		return err
	}
	rows, err := q.ListRelations(ctx, item.ID)
	if err != nil {
		return err
	}
	epic := slices.ContainsFunc(rows, func(r db.ListRelationsRow) bool { return r.Kind == "parent" && !r.Outgoing })
	if why := unfit(item.Number, item.State, item.ForPerson, epic); why != "" {
		return refuse(ErrRefused, "%s", why)
	}
	if why, err := unfinished(ctx, q, item.ID, item.Number); err != nil {
		return err
	} else if why != "" {
		return refuse(ErrRefused, "%s", why)
	}
	criteria, err := q.ListCriteria(ctx, item.ID)
	if err != nil {
		return err
	}
	acceptance := checklist(criteria, "acceptance")
	if why := lacking(item.Number, item.Type.String, workType, item.Body, len(acceptance)); why != "" {
		return refuse(ErrRefused, "%s", why)
	}
	if err := NotRefused(ctx, q, item.ID); err != nil {
		return err
	}
	if err := MayRead(ctx, q, item.ID); err != nil {
		return err
	}
	counts, err := b.releaseReview(ctx, q, a, item, workType, review, settings.StartSettings)
	if err != nil {
		return err
	}
	version := item.Version
	item.State = Ready
	item.ReleasedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	item.ReleasedBy = pg.UUID(a.caller.ID)
	item.ReleaseType, item.ReleaseMode = pg.Text(workType), pg.Text(mode)
	if err := updateRelease(ctx, q, item); err != nil {
		return err
	}
	if err := b.audit(ctx, q, a, "work_item.released", item.RepositoryID, item.ID, map[string]any{"number": item.Number, "version": version, "type": workType, "mode": mode, "review": counts.Policy, "review_from": counts.From}); err != nil {
		return err
	}

	// What tada foresees, it asks now, and not in the middle of a run.
	foreseen := foresee(settings.ProductName, item.Number, item.Title, item.Body, acceptance)
	if len(foreseen) == 0 {
		return nil
	}
	if err := q.ActAs(ctx, db.ActAsParams{Kind: tada}); err != nil {
		return err
	}
	for _, r := range foreseen {
		if _, err := raise(ctx, q, item.RepositoryID, r, false); err != nil {
			return err
		}
	}
	return q.ActAs(ctx, db.ActAsParams{Kind: a.kind, PersonID: pg.MaybeUUID(a.caller.ID), Name: pg.Text(a.name)})
}

// EndRelease takes a release back. A run that has begun goes on.
func (b Backlog) EndRelease(ctx context.Context, a Actor, id uuid.UUID, version int32) error {
	if err := a.may(auth.ChangeBacklog); err != nil {
		return err
	}
	return b.writeItem(ctx, a, id, version, func(q *db.Queries, item db.WorkItem) error {
		if !item.ReleasedAt.Valid {
			return refuse(ErrRefused, "%s is not released", item.Number)
		}
		if err := b.endRelease(ctx, q, a, &item, "taken back"); err != nil {
			return err
		}
		return updateRelease(ctx, q, item)
	})
}

func (b Backlog) endRelease(ctx context.Context, q *db.Queries, a Actor, item *db.WorkItem, why string) error {
	item.ReleasedAt, item.ReleasedBy, item.ReleaseType, item.ReleaseMode = pgtype.Timestamptz{}, pgtype.UUID{}, pgtype.Text{}, pgtype.Text{}
	return b.audit(ctx, q, a, "work_item.release_ended", item.RepositoryID, item.ID, map[string]any{"number": item.Number, "reason": why})
}

// endReleaseOfChildren follows a new text of an epic that nobody accepted: the
// agents of its items would get it.
func (b Backlog) endReleaseOfChildren(ctx context.Context, q *db.Queries, a Actor, epic db.WorkItem) error {
	children, err := q.ListReleasedChildren(ctx, epic.ID)
	if err != nil {
		return err
	}
	for _, child := range children {
		if err := b.endRelease(ctx, q, a, &child, "the text of its parent "+epic.Number+" was changed by "+a.what()); err != nil {
			return err
		}
		if err := updateRelease(ctx, q, child); err != nil {
			return err
		}
	}
	return nil
}

// EndOtherReleases follows another choice of the pipeline, in its transaction: a
// release of a type that these settings cannot do would only fail at each start.
func (b Backlog) EndOtherReleases(ctx context.Context, q *db.Queries, repository pgtype.UUID, startSettings []byte) (ended []string, err error) {
	if _, err := q.LockBacklog(ctx, repository); err != nil {
		return nil, err
	}
	items, err := q.ListReleasedOfOtherTypes(ctx, db.ListReleasedOfOtherTypesParams{RepositoryID: repository, Types: ReleaseTypes(startSettings)})
	if err != nil || len(items) == 0 {
		return nil, err
	}
	if err := q.ActAs(ctx, db.ActAsParams{Kind: tada}); err != nil {
		return nil, err
	}
	for _, item := range items {
		why := "tada does not do the type " + item.ReleaseType.String + " by itself here any more"
		if err := b.endRelease(ctx, q, Tada(), &item, why); err != nil {
			return nil, err
		}
		if err := updateRelease(ctx, q, item); err != nil {
			return nil, err
		}
		ended = append(ended, item.Number)
	}
	return ended, nil
}

func updateRelease(ctx context.Context, q *db.Queries, item db.WorkItem) error {
	return q.SetRelease(ctx, db.SetReleaseParams{
		ID: item.ID, State: item.State, ReleasedAt: item.ReleasedAt, ReleasedBy: item.ReleasedBy, ReleaseType: item.ReleaseType, ReleaseMode: item.ReleaseMode,
	})
}

// Released is who released an item, and in which mode.
type Released struct {
	Person uuid.UUID
	Mode   string
}

// Starter returns who released an item that tada is about to start, in the
// transaction of the start. Afterwards nobody can change the item before that
// transaction ends. It returns nil if the item cannot start any more. If the
// person may not release any more, the release ends.
func (b Backlog) Starter(ctx context.Context, q *db.Queries, repository, item pgtype.UUID) (released *Released, err error) {
	if _, err := q.LockBacklog(ctx, repository); err != nil {
		return nil, err
	}
	// A new look, because the caller chose the item before the lock.
	if startable, err := q.IsItemStartable(ctx, item); err != nil || !startable {
		return nil, err
	}
	row, err := q.GetReleaser(ctx, item)
	if err != nil {
		return nil, err
	}
	caller := auth.Caller{ID: row.ID.Bytes, Login: row.Login}
	for _, role := range row.Roles {
		caller.Roles = append(caller.Roles, auth.Role(role))
	}
	if Person(caller).decides(auth.ReleaseItem) == nil {
		return &Released{Person: caller.ID, Mode: row.Mode}, nil
	}
	locked, err := q.LockItem(ctx, item)
	if err != nil {
		return nil, err
	}
	if err := q.ActAs(ctx, db.ActAsParams{Kind: tada}); err != nil {
		return nil, err
	}
	if err := b.endRelease(ctx, q, Tada(), &locked, "the person who released it may not do that any more"); err != nil {
		return nil, err
	}
	return nil, updateRelease(ctx, q, locked)
}

// Preview is what a person sees before they release something.
type Preview struct {
	Items    []PreviewItem
	Types    []string     // of work that can be released here
	Parents  []Details    // of the items; agents get their title and body
	Requests []Request    // without a yes, and they hold back one of the items
	Foreseen []NewRequest // tada raises them with the release
	// Obstacles say why nothing begins now, in words of tada.
	Obstacles []string
	// Mode is the default of the repository, and NeedsApproval why a change in auto
	// and plan needs an approval in tada all the same.
	Mode          string
	NeedsApproval []string
	MayPull       bool // the runs may pull packages, if this person releases the items
	Cost          Cost
}

// PreviewItem is an item with everything that the person decides about.
type PreviewItem struct {
	Details
	Refused string // why it cannot be released
	Type    string // the type of work that it stands for, or nothing
	// Reviews is what the repository says for each type of work.
	Reviews map[string]Review
	// RefusedWork is what rules found, and OverruledReason why a person said that
	// some are wrong.
	RefusedWork     []Refused
	OverruledReason string
	// Earlier is what the agents get about earlier runs of the item.
	Earlier string
}

// PreviewRelease returns the items of these numbers, and in place of an epic the
// open ones inside it.
func (b Backlog) PreviewRelease(ctx context.Context, a Actor, repository uuid.UUID, numbers []string) (p Preview, err error) {
	all, err := b.List(ctx, a, repository, Filter{})
	if err != nil {
		return p, err
	}
	byNumber, inside := map[string]Item{}, map[string][]Item{}
	for _, item := range all {
		byNumber[item.Number] = item
		if item.Parent != "" {
			inside[item.Parent] = append(inside[item.Parent], item)
		}
	}
	chosen := map[string]bool{}
	var add func(item Item, named bool)
	add = func(item Item, named bool) {
		if children := inside[item.Number]; len(children) > 0 {
			for _, child := range children {
				add(child, false)
			}
			return
		}
		if finished := item.State == Done || item.State == Declined; chosen[item.Number] || finished && !named {
			return
		}
		chosen[item.Number] = true
		p.Items = append(p.Items, PreviewItem{Item: item})
	}
	for _, number := range upper(numbers) {
		item, ok := byNumber[number]
		if !ok {
			return p, refuse(ErrNotFound, "there is no item %s in this repository", number)
		}
		add(item, true)
	}
	if len(p.Items) > mostAtOnce {
		return p, refuse(ErrInvalid, "these are %d items, and at most %d can be released at once", len(p.Items), mostAtOnce)
	}
	settings, err := db.New(b.Pool).GetStartSettings(ctx, pg.UUID(repository))
	if err != nil {
		return p, missing(err, "repository")
	}
	asked, err := b.Requests(ctx, a, repository, false)
	if err != nil {
		return p, err
	}
	for i := range p.Items {
		item := &p.Items[i]
		if item.Details, err = b.Get(ctx, a, item.ID); err != nil {
			return p, err
		}
		if err := b.check(ctx, item); err != nil {
			return p, err
		}
		if item.Refused != "" {
			continue
		}
		for _, r := range foresee(settings.ProductName, item.Number, item.Title, item.Body, item.AcceptanceCriteria) {
			// One for the whole repository answers it too, as in raise.
			if !slices.ContainsFunc(asked, func(known Request) bool {
				return known.Question == r.Question && (known.Item == "" || known.Item == r.Item)
			}) {
				p.Foreseen = append(p.Foreseen, r)
			}
		}
	}

	shown := map[string]bool{}
	for _, item := range p.Items {
		if item.Parent == "" || shown[item.Parent] {
			continue
		}
		shown[item.Parent] = true
		parent, err := b.Get(ctx, a, byNumber[item.Parent].ID)
		if err != nil {
			return p, err
		}
		p.Parents = append(p.Parents, parent)
	}

	// A request can hold back an item through others that it waits for.
	held := map[string]bool{}
	var hold func(number string)
	hold = func(number string) {
		if held[number] {
			return
		}
		held[number] = true
		for _, blocker := range byNumber[number].Blockers {
			hold(blocker)
		}
	}
	for number := range chosen {
		hold(number)
	}
	for _, r := range asked {
		if r.Answer != Yes && (chosen[r.Item] || slices.ContainsFunc(r.Waiting, func(n string) bool { return held[n] })) {
			p.Requests = append(p.Requests, r)
		}
	}
	p.Obstacles = obstacles(settings)
	if len(p.Obstacles) == 0 && b.Obstacle != nil {
		if why := b.Obstacle(ctx, db.New(b.Pool), pg.UUID(repository), settings); why != "" {
			p.Obstacles = append(p.Obstacles, why)
		}
	}
	p.Types = ReleaseTypes(settings.StartSettings)
	for i := range p.Items {
		if p.Items[i].Reviews, err = reviews(ctx, db.New(b.Pool), p.Items[i].ID, p.Types); err != nil {
			return p, err
		}
	}
	if p.Mode, err = ModeOf(ctx, db.New(b.Pool), pg.UUID(repository), ""); err != nil {
		return p, err
	}
	unattended, err := db.New(b.Pool).GetUnattended(ctx, pg.UUID(repository))
	if err != nil {
		return p, err
	}
	p.NeedsApproval = runcontrol.Unattended(unattended).Without(time.Now())
	p.MayPull = a.decides(auth.PullPackages) == nil
	if err := b.alike(ctx, p.Items); err != nil {
		return p, err
	}
	p.Cost, err = b.cost(ctx, db.New(b.Pool), repository, settings.StartSettings)
	return p, err
}

// obstacles are what the repository or the platform holds against a start.
func obstacles(s db.GetStartSettingsRow) (all []string) {
	if s.AllPausedAt.Valid {
		all = append(all, "Everything is paused: "+s.AllPausedReason.String)
	}
	if s.PausedAt.Valid {
		all = append(all, "The repository is paused: "+s.PausedReason.String)
	}
	var settings struct {
		Mode string `json:"gateway_mode"`
	}
	switch {
	case len(s.StartSettings) == 0:
		all = append(all, "tada starts nothing by itself in this repository yet. An administrator turns it on, on the server: orchestrator-worker auto-start.")
	case json.Unmarshal(s.StartSettings, &settings) != nil:
		all = append(all, "The settings for runs that tada starts by itself cannot be read.")
	case s.DataLevel == "none" && settings.Mode != "fake" && settings.Mode != "replay":
		all = append(all, fmt.Sprintf("No model may see this repository yet: its data level is %s.", s.DataLevel))
	}
	return all
}
