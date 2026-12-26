package runcontrol

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5/pgtype"
	"google.golang.org/protobuf/types/known/timestamppb"

	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

// Work without an approval in tada (ADR-0040). The owner allows it once for each
// repository, and it counts only while GitHub meets the conditions, which
// integrations looks at again and again (internal/promotion). Whoever starts a run
// chooses whether its change goes without an approval; the default is no.

// lookAge is how old the last look at GitHub may be. integrations looks every
// five minutes, so GitHub can be away for a while.
const lookAge = 30 * time.Minute

// Unattended is the permission of a repository, and what it depends on.
type Unattended db.GetUnattendedRow

// Conditions are what forbids unattended work now, in words for a person, also
// if nobody has allowed it. Nothing: the owner may allow it.
func (u Unattended) Conditions(now time.Time) (missing []string) {
	// Also when somebody writes the permission into the database.
	if _, name, _ := strings.Cut(u.ProductName, "/"); strings.EqualFold(name, "tada") {
		return []string{"tada never changes its own code without an approval (docs/adr/0016)"}
	}
	switch {
	case !u.LookedAt.Valid:
		return []string{"integrations has not looked at the repository on GitHub yet" + u.why()}
	case now.Sub(u.LookedAt.Time) > lookAge:
		missing = append(missing, fmt.Sprintf("integrations has not seen the repository on GitHub since %s%s", u.LookedAt.Time.UTC().Format("2006-01-02 15:04 UTC"), u.why()))
	}
	return append(missing, u.Obstacles...)
}

func (u Unattended) why() string {
	if u.Failure.Valid {
		return ": " + u.Failure.String
	}
	return ""
}

// Missing is what forbids unattended work now, with what changed since the owner
// allowed it. Nothing: a change may go to GitHub without an approval.
func (u Unattended) Missing(now time.Time) []string {
	if !u.AllowedAt.Valid {
		return append([]string{"the owner has not allowed it"}, u.Conditions(now)...)
	}
	missing := u.Conditions(now)
	// The app does not see who has an exception, so the owner looks again.
	if u.RulesChangedAt.Valid && u.RulesChangedAt.Time.After(u.AllowedAt.Time) {
		missing = append(missing, "somebody changed the rules of GitHub on "+u.RulesChangedAt.Time.UTC().Format("2006-01-02 15:04 UTC")+", after the owner looked at their exceptions: allow it again")
	}
	if u.AllowedPrivate && u.LookedAt.Valid && !u.Private {
		missing = append(missing, "the repository was private when the owner allowed it, and is public now: allow it again")
	}
	return missing
}

// MissingFor is what forbids that the change of a run goes to GitHub without an
// approval now. The agents of a run from before the permission could read items
// that are not public, so it does not count for that one.
func (u Unattended) MissingFor(now, began time.Time, public bool) []string {
	missing := u.Missing(now)
	if u.AllowedAt.Valid && !began.After(u.AllowedAt.Time) {
		missing = append(missing, "the run was started before the owner allowed it")
	}
	if u.OnlyPublic && !public {
		missing = append(missing, "the work item is not marked as public any more")
	}
	return missing
}

// MayStartWithout refuses a run whose change shall need no approval, while the
// repository may not work that way.
func MayStartWithout(ctx context.Context, q *db.Queries, repository pgtype.UUID) error {
	now, err := q.GetUnattended(ctx, repository)
	if err != nil {
		return err
	}
	if missing := Unattended(now).Missing(time.Now()); len(missing) > 0 {
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("the change of this run needs an approval: "+strings.Join(missing, "; ")))
	}
	return nil
}

func (u Unattended) message(now time.Time) *tadav1.Unattended {
	m := &tadav1.Unattended{
		Repository: u.StagingName, Product: u.ProductName, Allowed: u.AllowedAt.Valid, AllowedBy: u.AllowedBy, Reason: u.Reason.String,
		OnlyPublicItems: u.OnlyPublic, Missing: u.Conditions(now),
	}
	if u.AllowedAt.Valid {
		m.AllowedAt, m.Missing = timestamppb.New(u.AllowedAt.Time), u.Missing(now)
	}
	if u.OnlyPublic {
		m.ReleasedWithoutMark = u.Unmarked
	}
	return m
}

// AllowUnattended implements tadav1connect.ControlServiceHandler. internal/auth
// lets only the owner call it, after a login within the last hour.
func (a API) AllowUnattended(ctx context.Context, req *connect.Request[tadav1.AllowUnattendedRequest]) (*connect.Response[tadav1.AllowUnattendedResponse], error) {
	by, reason, err := command(ctx, "tada unattended allow", req.Msg.Reason)
	if err != nil {
		return nil, err
	}
	switch {
	case !req.Msg.ConfirmExceptions:
		return nil, invalid("the app of tada cannot see who has an exception from the rules on main. Look at Settings, Rules, Rulesets on GitHub: only the role of the administrators may be there. Then confirm it")
	case !req.Msg.ConfirmToken:
		return nil, invalid("the app of tada cannot see what the token of GitHub Actions may do by default. Look at Settings, Actions, General, Workflow permissions on GitHub: it must only read. Then confirm it")
	}
	answer := &tadav1.AllowUnattendedResponse{}
	err = ChangeRepository(ctx, a.Pool, req.Msg.Repository, "unattended.allowed", by, func(q *db.Queries, row db.GetRepositoryByNameRow) (map[string]any, error) {
		now, err := q.GetUnattended(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		if missing := Unattended(now).Conditions(time.Now()); len(missing) > 0 {
			return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("this repository cannot work without an approval: "+strings.Join(missing, "; ")))
		}
		// One that is there already ends: runs from before it need an approval.
		if _, err := q.EndUnattended(ctx, row.ID); err != nil {
			return nil, err
		}
		if err := q.AllowUnattended(ctx, db.AllowUnattendedParams{
			RepositoryID: row.ID, AllowedBy: pgtype.UUID{Bytes: by.Person, Valid: true}, Reason: reason, Private: now.Private,
		}); err != nil {
			return nil, err
		}
		if now, err = q.GetUnattended(ctx, row.ID); err != nil {
			return nil, err
		}
		answer.Unattended = Unattended(now).message(time.Now())
		return map[string]any{"reason": reason, "private": now.Private, "looked_at": now.LookedAt.Time, "confirmed": []string{"exceptions", "token"}}, nil
	})
	if err != nil {
		return nil, passed(err)
	}
	return connect.NewResponse(answer), nil
}

// EndUnattended implements tadav1connect.ControlServiceHandler.
func (a API) EndUnattended(ctx context.Context, req *connect.Request[tadav1.EndUnattendedRequest]) (*connect.Response[tadav1.EndUnattendedResponse], error) {
	by, reason, err := command(ctx, "tada unattended end", req.Msg.Reason)
	if err != nil {
		return nil, err
	}
	err = ChangeRepository(ctx, a.Pool, req.Msg.Repository, "unattended.ended", by, func(q *db.Queries, row db.GetRepositoryByNameRow) (map[string]any, error) {
		count, err := q.EndUnattended(ctx, row.ID)
		if err == nil && count == 0 {
			err = connect.NewError(connect.CodeFailedPrecondition, errors.New("this repository needs an approval for every change already"))
		}
		return map[string]any{"reason": reason}, err
	})
	if err != nil {
		return nil, passed(err)
	}
	return connect.NewResponse(&tadav1.EndUnattendedResponse{}), nil
}

// passed keeps an error that is for the caller already.
func passed(err error) error {
	if errors.As(err, new(*connect.Error)) {
		return err
	}
	return failure(err)
}
