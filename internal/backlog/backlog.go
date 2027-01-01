// Package backlog holds the rules of the shared backlog (ADR-0038): what an
// item has, who may change what, when an item can begin, and how a person
// answers a request. The API, the command line, MCP and the tools for agents all
// call it, so a rule belongs here and not in one of them.
package backlog

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/auth"
	"tada/internal/gen/db"
	"tada/internal/pg"
)

// Why something was refused, for errors.Is. The message of the error is for the
// person or the assistant.
var (
	ErrNotFound  = errors.New("not found")
	ErrInvalid   = errors.New("invalid")
	ErrForbidden = errors.New("forbidden")
	// ErrChanged: somebody was faster. Read again and decide again.
	ErrChanged = errors.New("changed meanwhile")
	// ErrRefused: the state of the item or request does not allow it.
	ErrRefused = errors.New("refused")
)

type refusal struct {
	reason  error
	message string
}

func (r refusal) Error() string { return r.message }
func (r refusal) Unwrap() error { return r.reason }

func refuse(reason error, format string, args ...any) error {
	return refusal{reason, fmt.Sprintf(format, args...)}
}

// Actor is who asks for something. Make one with Person, AssistantOf, Run or
// Tada, from what the caller has proven and never from the content of a request.
type Actor struct {
	kind   string
	caller auth.Caller
	name   string
	run    uuid.UUID
}

const (
	person    = "person"
	assistant = "assistant"
	run       = "run"
	tada      = "tada"
)

// Person is whoever has logged in: somebody with a session of their own, or the
// assistant of one, if the caller came with the token of an assistant.
func Person(caller auth.Caller) Actor {
	if caller.Assistant != "" {
		return AssistantOf(caller, caller.Assistant)
	}
	return Actor{kind: person, caller: caller}
}

// AssistantOf acts for a person, with a token that has this name.
func AssistantOf(caller auth.Caller, name string) Actor {
	caller.Assistant = name
	return Actor{kind: assistant, caller: caller, name: name}
}

// Run is the agent of a run.
func Run(id uuid.UUID) Actor { return Actor{kind: run, run: id} }

// Tada is a service that acts by a fixed rule, such as a merge that completes an
// item. It may what a person with the role operator may, but it cannot decide
// anything that needs a person.
func Tada() Actor { return Actor{kind: tada} }

// may checks the role. An assistant has no more rights than its person.
func (a Actor) may(action auth.Action) error {
	switch a.kind {
	case person, assistant:
		if err := a.caller.May(action); err != nil {
			message := err.Error()
			if c := new(connect.Error); errors.As(err, &c) {
				message = c.Message()
			}
			return refuse(ErrForbidden, "%s", message)
		}
		return nil
	case tada:
		if action == auth.See || action == auth.ChangeBacklog {
			return nil
		}
	}
	return refuse(ErrForbidden, "%s may not %s", a.what(), action)
}

// decides is may for what only a person does.
func (a Actor) decides(action auth.Action) error {
	if a.kind != person {
		return refuse(ErrForbidden, "only a person may %s, and this is %s", action, a.what())
	}
	return a.may(action)
}

func (a Actor) what() string {
	switch a.kind {
	case assistant:
		return "an assistant"
	case run:
		return "an agent of tada"
	case tada:
		return "tada itself"
	}
	return "somebody unknown"
}

// Backlog is the way to all backlogs in the database.
type Backlog struct {
	Pool    *pgxpool.Pool
	Service string // for the audit log
	// Obstacle says what the settings of a repository hold against a start by
	// itself, or nothing. pipeline.Obstacle does it. Only for PreviewRelease; nil if
	// nobody asks.
	Obstacle func(ctx context.Context, q *db.Queries, repository pgtype.UUID, settings db.GetStartSettingsRow) string
	// Model is the one of the agent that does the work in a repository, or nothing.
	// pipeline.Model does it. Only for the estimate of PreviewRelease, too.
	Model func(ctx context.Context, q *db.Queries, repository pgtype.UUID) string
	// Reviewable says why no reviewer can look at a change of a run with these
	// settings, or nothing. pipeline.Reviewable does it. nil if nobody asks.
	Reviewable func(ctx context.Context, q *db.Queries, repository pgtype.UUID, settings []byte) error
}

// write makes changes of an actor in one backlog. Only one happens at a time in
// each backlog, which takes milliseconds, so that rules about several items hold.
func (b Backlog) write(ctx context.Context, a Actor, repository uuid.UUID, work func(q *db.Queries, settings db.Backlog) error) error {
	return explain(pgx.BeginFunc(ctx, b.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		return b.writeIn(ctx, q, a, repository, func(settings db.Backlog) error { return work(q, settings) })
	}))
}

// writeIn is write in a transaction that there is already.
func (b Backlog) writeIn(ctx context.Context, q *db.Queries, a Actor, repository uuid.UUID, work func(settings db.Backlog) error) error {
	settings, err := q.LockBacklog(ctx, pg.UUID(repository))
	if errors.Is(err, pgx.ErrNoRows) {
		return refuse(ErrNotFound, "tada does not know this repository")
	}
	if err != nil {
		return err
	}
	if err := q.ActAs(ctx, db.ActAsParams{Kind: a.kind, PersonID: pg.MaybeUUID(a.caller.ID), RunID: pg.MaybeUUID(a.run), Name: pg.Text(a.name)}); err != nil {
		return err
	}
	return work(settings)
}

// writeItem is write for one item that the caller has read.
func (b Backlog) writeItem(ctx context.Context, a Actor, id uuid.UUID, version int32, work func(q *db.Queries, item db.WorkItem) error) error {
	repository, err := db.New(b.Pool).GetItemRepository(ctx, pg.UUID(id))
	if err != nil {
		return missing(err, "item")
	}
	return b.write(ctx, a, repository.Bytes, func(q *db.Queries, _ db.Backlog) error {
		item, err := lockVersion(ctx, q, pg.UUID(id), version)
		if err != nil {
			return err
		}
		return work(q, item)
	})
}

// lockVersion locks an item that is still as the caller has read it.
func lockVersion(ctx context.Context, q *db.Queries, id pgtype.UUID, version int32) (db.WorkItem, error) {
	item, err := q.LockItem(ctx, id)
	if err != nil {
		return item, missing(err, "item")
	}
	if item.Version != version {
		return item, changed(item.Number, version, item.Version)
	}
	return item, nil
}

func changed(what string, read, now int32) error {
	return refuse(ErrChanged, "%s was changed since you read it: you have version %d, and it is at %d. Read it again", what, read, now)
}

func missing(err error, what string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return refuse(ErrNotFound, "there is no such %s", what)
	}
	return err
}

// audit adds an entry to the audit log, for the decisions that let something
// happen. The other changes are only in the history of the backlog.
func (b Backlog) audit(ctx context.Context, q *db.Queries, a Actor, event string, repository, item pgtype.UUID, data map[string]any) error {
	if a.kind == assistant {
		data["assistant"] = a.name
	}
	about, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return q.WriteEvent(ctx, db.WriteEventParams{
		Type: event, Service: b.Service, PersonID: pg.MaybeUUID(a.caller.ID), RepositoryID: repository, WorkItemID: item, RunID: pg.MaybeUUID(a.run), Data: about,
	})
}

// said has the words for what the database refuses by itself.
var said = map[string]struct {
	reason  error
	message string
}{
	"no_circle_of_parents":        {ErrInvalid, "this would make a circle of parents"},
	"no_circle_of_relations":      {ErrInvalid, "this would make a circle of items that wait for or come from each other"},
	"not_to_itself":               {ErrInvalid, "an item cannot be linked to itself"},
	"request_covers_the_item":     {ErrInvalid, "the request is only for another item"},
	"not_released_for_a_person":   {ErrRefused, "an item that is for a person cannot be released"},
	"runs_work_item_id_fkey":      {ErrRefused, "the item has runs, whose evidence is kept for a while; decline it instead"},
	"parent_in_the_repository":    {ErrRefused, "the item has children; move or delete them first"},
	"other_in_the_repository":     {ErrRefused, "other items are linked to this one; remove the links first"},
	"item_numbers_pkey":           {ErrInvalid, "the number is or was used by another item"},
	"backlogs_item_prefix_check":  {ErrInvalid, "a prefix has up to 16 capital letters and digits, and begins with a letter"},
	"asked_once":                  {ErrRefused, "the same question was asked already"},
	"milestone_in_the_repository": {ErrInvalid, "there is no such milestone in this repository"},
}

// explain turns a refusal of the database into one of this package.
func explain(err error) error {
	broken := new(pgconn.PgError)
	if !errors.As(err, &broken) {
		return err
	}
	if known, ok := said[broken.ConstraintName]; ok {
		return refuse(known.reason, "%s", known.message)
	}
	if broken.Code == "23514" { // check_violation: a limit that the package does not name
		return refuse(ErrInvalid, "a value is too long or not allowed (%s)", broken.ConstraintName)
	}
	return err
}

// Settings are those of the backlog of a repository.
type Settings struct {
	Prefix       string // of new numbers
	DoneDefaults []string
	DefaultMode  string // of a release or a run for which nobody chooses one; empty in a change: it stays
	// ReviewPolicy of a change that no rule is for; empty in a change: it stays.
	ReviewPolicy string
	ReviewRules  []ReviewRule
	// Askers of a review (askers.go); empty: as in the installation. In a change,
	// empty: it stays, and FollowInstallation takes it back.
	Askers             string
	AskerRules         []AskerRule
	InstallationAskers string // only to read
	Version            int32
}

// Settings returns those of a repository.
func (b Backlog) Settings(ctx context.Context, a Actor, repository uuid.UUID) (Settings, error) {
	if err := a.may(auth.See); err != nil {
		return Settings{}, err
	}
	row, err := db.New(b.Pool).GetBacklog(ctx, pg.UUID(repository))
	if err != nil {
		return Settings{}, missing(err, "repository")
	}
	rules, err := storedRules(row.ReviewRules)
	if err != nil {
		return Settings{}, err
	}
	askerRules, err := storedAskerRules(row.ReviewAskerRules)
	if err != nil {
		return Settings{}, err
	}
	controls, err := db.New(b.Pool).GetControls(ctx)
	return Settings{
		Prefix: row.ItemPrefix, DoneDefaults: row.DoneDefaults, DefaultMode: row.DefaultMode,
		ReviewPolicy: row.ReviewPolicy, ReviewRules: rules, Version: row.Version,
		Askers: row.ReviewAskers.String, AskerRules: askerRules, InstallationAskers: controls.ReviewAskers,
	}, err
}

// ChangeSettings needs an admin. Items that exist keep their numbers.
func (b Backlog) ChangeSettings(ctx context.Context, a Actor, repository uuid.UUID, s Settings) error {
	if err := a.decides(auth.ChangeRepositories); err != nil {
		return err
	}
	defaults, err := List{Replace: true, Set: s.DoneDefaults}.apply("definition of done", nil)
	if err != nil {
		return err
	}
	if s.DefaultMode != "" {
		if err := knownMode(s.DefaultMode); err != nil {
			return err
		}
	}
	if s.ReviewPolicy != "" {
		if err := knownPolicy(s.ReviewPolicy, false); err != nil {
			return err
		}
	}
	rules, err := checkRules(s.ReviewRules)
	if err != nil {
		return err
	}
	askerRules, err := checkAskerRules(s.AskerRules)
	if err != nil {
		return err
	}
	if s.Askers != "" && s.Askers != FollowInstallation {
		if err := KnownAskers(s.Askers); err != nil {
			return err
		}
	}
	return b.write(ctx, a, repository, func(q *db.Queries, now db.Backlog) error {
		if now.Version != s.Version {
			return changed("the backlog", s.Version, now.Version)
		}
		askers := now.ReviewAskers
		switch s.Askers {
		case "":
		case FollowInstallation:
			askers = pgtype.Text{}
		default:
			askers = pg.Text(s.Askers)
		}
		before, err := storedAskerRules(now.ReviewAskerRules)
		if err != nil {
			return err
		}
		if askers != now.ReviewAskers || !slices.Equal(before, s.AskerRules) {
			if err := b.audit(ctx, q, a, "repository.review_askers_changed", now.RepositoryID, pgtype.UUID{}, map[string]any{
				"from": cmp.Or(now.ReviewAskers.String, FollowInstallation), "to": cmp.Or(askers.String, FollowInstallation), "rules": append([]AskerRule{}, s.AskerRules...),
			}); err != nil {
				return err
			}
		}
		return q.UpdateBacklog(ctx, db.UpdateBacklogParams{RepositoryID: now.RepositoryID, ItemPrefix: s.Prefix, DoneDefaults: defaults, DefaultMode: cmp.Or(s.DefaultMode, now.DefaultMode), ReviewPolicy: cmp.Or(s.ReviewPolicy, now.ReviewPolicy), ReviewRules: rules, ReviewAskers: askers, ReviewAskerRules: askerRules})
	})
}

// text checks a text of somebody. The database checks the length again, but
// says less about it.
func text(what, s string, most int, needed bool) error {
	switch {
	case needed && strings.TrimSpace(s) == "":
		return refuse(ErrInvalid, "the %s is empty", what)
	case !utf8.ValidString(s) || strings.ContainsRune(s, 0):
		return refuse(ErrInvalid, "the %s is not valid text", what)
	case utf8.RuneCountInString(s) > most:
		return refuse(ErrInvalid, "the %s is too long: at most %d characters", what, most)
	}
	return nil
}
