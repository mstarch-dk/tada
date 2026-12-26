package auth

import (
	"context"
	"errors"
	"slices"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/pg"
)

// SessionAPI implements tada.v1.SessionService.
type SessionAPI struct{ Sessions *Sessions }

// GetCaller says who the caller is, what they may do, and where the pages are.
func (a SessionAPI) GetCaller(ctx context.Context, _ *connect.Request[tadav1.GetCallerRequest]) (*connect.Response[tadav1.GetCallerResponse], error) {
	c, _ := CallerFrom(ctx)
	person := &tadav1.Person{Id: c.ID.String(), Login: c.Login}
	for _, r := range c.Roles {
		person.Roles = append(person.Roles, string(r))
	}
	return connect.NewResponse(&tadav1.GetCallerResponse{Person: person, Assistant: c.Assistant, Pages: a.Sessions.pages}), nil
}

// Logout ends the session of the caller.
func (a SessionAPI) Logout(ctx context.Context, req *connect.Request[tadav1.LogoutRequest]) (*connect.Response[tadav1.LogoutResponse], error) {
	if err := a.Sessions.end(ctx, req.Header()); err != nil {
		return nil, err
	}
	answer := connect.NewResponse(&tadav1.LogoutResponse{})
	a.Sessions.forget(answer.Header())
	return answer, nil
}

// PeopleAPI implements tada.v1.PeopleService.
type PeopleAPI struct{ Sessions *Sessions }

// ListPeople returns everybody who tried to log in.
func (a PeopleAPI) ListPeople(ctx context.Context, _ *connect.Request[tadav1.ListPeopleRequest]) (*connect.Response[tadav1.ListPeopleResponse], error) {
	rows, err := db.New(a.Sessions.Pool).ListPeople(ctx, a.Sessions.Issuer)
	if err != nil {
		return nil, internal("list the people", err)
	}
	resp := &tadav1.ListPeopleResponse{}
	for _, row := range rows {
		resp.People = append(resp.People, &tadav1.Person{Id: uuid.UUID(row.ID.Bytes).String(), Login: row.Login, Roles: row.Roles})
	}
	return connect.NewResponse(resp), nil
}

// GrantRole gives a person a role.
func (a PeopleAPI) GrantRole(ctx context.Context, req *connect.Request[tadav1.GrantRoleRequest]) (*connect.Response[tadav1.GrantRoleResponse], error) {
	err := a.change(ctx, "role.granted", req.Msg.PersonId, req.Msg.Role, func(q *db.Queries, admin, person uuid.UUID, role Role) (int64, error) {
		return q.GrantRole(ctx, db.GrantRoleParams{PersonID: pg.UUID(person), Issuer: a.Sessions.Issuer, Role: string(role), GrantedBy: pg.UUID(admin)})
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&tadav1.GrantRoleResponse{}), nil
}

// RevokeRole takes a role away.
func (a PeopleAPI) RevokeRole(ctx context.Context, req *connect.Request[tadav1.RevokeRoleRequest]) (*connect.Response[tadav1.RevokeRoleResponse], error) {
	err := a.change(ctx, "role.revoked", req.Msg.PersonId, req.Msg.Role, func(q *db.Queries, _, person uuid.UUID, role Role) (int64, error) {
		return q.RevokeRole(ctx, db.RevokeRoleParams{PersonID: pg.UUID(person), Issuer: a.Sessions.Issuer, Role: string(role)})
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&tadav1.RevokeRoleResponse{}), nil
}

// change changes one role, together with its entry in the audit log.
func (a PeopleAPI) change(ctx context.Context, event, personID, name string, do func(q *db.Queries, admin, person uuid.UUID, role Role) (int64, error)) error {
	person, err := uuid.Parse(personID)
	if err != nil {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("person_id must be the id of a person, not their name"))
	}
	role := Role(name)
	if !slices.Contains(roles, role) {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("role must be one of: "+join(roles)))
	}
	caller, _ := CallerFrom(ctx)
	var changed int64
	err = pgx.BeginFunc(ctx, a.Sessions.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if changed, err = do(q, caller.ID, person, role); err != nil || changed == 0 {
			return err
		}
		return writeEvent(ctx, q, event, pg.UUID(caller.ID), roleChange(person, role))
	})
	if err != nil {
		return internal("change the role", err)
	}
	if changed == 0 {
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("nothing changed: there is no such person, or their roles are like that already"))
	}
	return nil
}
