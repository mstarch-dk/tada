// Package repositories makes repositories known to tada, and sets which model
// providers may see the code of each (ADR-0004), and where a real model may work
// in the general pipeline. The database is the source of
// the data level, and model-gateway reads it for each call.
package repositories

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"tada/internal/auth"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/modelgateway"
	"tada/internal/pg"
	"tada/internal/rpc"
	"tada/internal/runcontrol"
)

// levels as in the table, the strictest first.
var levels = []string{"none", "eu", "standard"}

// ownerName is a name on a git host. The repositories that tada makes for
// itself, such as failures:eu, have no slash, so nobody can change them here.
var ownerName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,99}/[A-Za-z0-9_.][A-Za-z0-9_.-]{0,99}$`)

func checkName(name string) error {
	_, repository, _ := strings.Cut(name, "/")
	if !ownerName.MatchString(name) || repository == "." || repository == ".." || strings.HasSuffix(strings.ToLower(repository), ".git") {
		return fmt.Errorf("want the name of a repository as owner/name, without an address and without .git, not %q", name)
	}
	return nil
}

// API implements tada.v1.RepositoryService in api. internal/auth checks the role
// of the caller before it is called.
type API struct {
	Pool *pgxpool.Pool
	// Hosts are the names of the product hosts in the configuration.
	Hosts []string
}

// ListRepositories implements tadav1connect.RepositoryServiceHandler.
func (a API) ListRepositories(ctx context.Context, _ *connect.Request[tadav1.ListRepositoriesRequest]) (*connect.Response[tadav1.ListRepositoriesResponse], error) {
	rows, err := db.New(a.Pool).ListDataLevels(ctx)
	if err != nil {
		return nil, failure(err)
	}
	answer := &tadav1.ListRepositoriesResponse{}
	for _, r := range rows {
		m := message(r.StagingName, r.ProductHost, r.ProductName, r.DataLevel, r.SetBy, r.Reason, r.DataLevelSetAt)
		m.RealModel, m.RealModelSetBy, m.RealModelReason = r.RealModelInWork, r.RealModelSetBy, r.RealModelReason
		if r.RealModelSetAt.Valid {
			m.RealModelSetAt = timestamppb.New(r.RealModelSetAt.Time)
		}
		answer.Repositories = append(answer.Repositories, m)
	}
	return connect.NewResponse(answer), nil
}

// AddRepository implements tadav1connect.RepositoryServiceHandler.
func (a API) AddRepository(ctx context.Context, req *connect.Request[tadav1.AddRepositoryRequest]) (*connect.Response[tadav1.AddRepositoryResponse], error) {
	caller, err := callerOf(ctx)
	if err != nil {
		return nil, err
	}
	name, product := cmp.Or(req.Msg.Name, req.Msg.Product), req.Msg.Product
	if err := cmp.Or(checkName(product), checkName(name)); err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	host, err := a.host(req.Msg.Host)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		// So that two callers cannot add names that differ only in their capitals.
		if _, err := q.LockControls(ctx); err != nil {
			return err
		}
		same, err := q.FindRepositoryNames(ctx, db.FindRepositoryNamesParams{StagingName: name, ProductHost: host, ProductName: product})
		if err != nil {
			return err
		}
		if len(same) > 0 {
			return connect.NewError(connect.CodeAlreadyExists, fmt.Errorf("tada knows %s already, which is %s on %s", same[0].StagingName, same[0].ProductName, same[0].ProductHost))
		}
		id, err := q.AddRepository(ctx, db.AddRepositoryParams{StagingName: name, ProductHost: host, ProductName: product})
		if err != nil {
			return err
		}
		about, err := json.Marshal(map[string]string{"name": name, "host": host, "product": product, "data_level": levels[0]})
		if err != nil {
			return err
		}
		return q.WriteEvent(ctx, db.WriteEventParams{
			Type: "repository.added", Service: "api", PersonID: pg.UUID(caller.ID), RepositoryID: id, Data: about,
		})
	})
	if err != nil {
		return nil, failure(err)
	}
	return connect.NewResponse(&tadav1.AddRepositoryResponse{Repository: message(name, host, product, levels[0], "", "", pgtype.Timestamptz{})}), nil
}

// host returns the product host that a caller means. Without a name, it is the only
// one. Its address is in the configuration, so a caller cannot choose one.
func (a API) host(name string) (string, error) {
	switch {
	case name == "" && len(a.Hosts) == 1:
		return a.Hosts[0], nil
	case name == "":
		return "", fmt.Errorf("on which product host is it? There are %s", strings.Join(a.Hosts, ", "))
	case !slices.Contains(a.Hosts, name):
		return "", fmt.Errorf("the configuration of tada has no product host %q; there are %s", name, strings.Join(a.Hosts, ", "))
	}
	return name, nil
}

// SetDataLevel implements tadav1connect.RepositoryServiceHandler.
func (a API) SetDataLevel(ctx context.Context, req *connect.Request[tadav1.SetDataLevelRequest]) (*connect.Response[tadav1.SetDataLevelResponse], error) {
	caller, err := callerOf(ctx)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	if err := checkName(m.Repository); err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	if !slices.Contains(levels, m.DataLevel) {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("there is no data level %q; there are %s", m.DataLevel, strings.Join(levels, ", ")))
	}
	reason, err := runcontrol.Reason(m.Reason)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	answer := &tadav1.SetDataLevelResponse{}
	by := runcontrol.By{Service: "api", Person: caller.ID}
	err = runcontrol.ChangeRepository(ctx, a.Pool, m.Repository, "repository.data_level_changed", by, func(q *db.Queries, before db.GetRepositoryByNameRow) (map[string]any, error) {
		now, err := q.SetDataLevel(ctx, db.SetDataLevelParams{ID: before.ID, DataLevel: m.DataLevel, SetBy: caller.Login, Reason: reason})
		if err != nil {
			return nil, err
		}
		answer.Before = before.DataLevel
		answer.Repository = message(now.StagingName, now.ProductHost, now.ProductName, m.DataLevel, caller.Login, reason, now.DataLevelSetAt)
		return map[string]any{"before": before.DataLevel, "data_level": m.DataLevel, "reason": reason}, nil
	})
	if err != nil {
		return nil, failure(err)
	}
	return connect.NewResponse(answer), nil
}

// SetRealModel implements tadav1connect.RepositoryServiceHandler. Whoever starts a
// run asks for this decision: pipeline.Settings.
func (a API) SetRealModel(ctx context.Context, req *connect.Request[tadav1.SetRealModelRequest]) (*connect.Response[tadav1.SetRealModelResponse], error) {
	caller, err := callerOf(ctx)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	if err := checkName(m.Repository); err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	reason, err := runcontrol.Reason(m.Reason)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	answer := &tadav1.SetRealModelResponse{Allowed: m.Allowed}
	by := runcontrol.By{Service: "api", Person: caller.ID}
	err = runcontrol.ChangeRepository(ctx, a.Pool, m.Repository, "repository.real_model_changed", by, func(q *db.Queries, before db.GetRepositoryByNameRow) (map[string]any, error) {
		if err := q.SetRealModel(ctx, db.SetRealModelParams{ID: before.ID, Allowed: m.Allowed, SetBy: caller.Login, Reason: reason}); err != nil {
			return nil, err
		}
		answer.Before, answer.DataLevel = before.RealModelInWork, before.DataLevel
		return map[string]any{"before": before.RealModelInWork, "allowed": m.Allowed, "reason": reason}, nil
	})
	if err != nil {
		return nil, failure(err)
	}
	return connect.NewResponse(answer), nil
}

func message(name, host, product, level, by, reason string, at pgtype.Timestamptz) *tadav1.Repository {
	r := &tadav1.Repository{Name: name, Host: host, Product: product, DataLevel: level, Providers: modelgateway.Providers(level), SetBy: by, Reason: reason}
	if at.Valid {
		r.SetAt = timestamppb.New(at.Time)
	}
	return r
}

func callerOf(ctx context.Context) (auth.Caller, error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return caller, connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	return caller, nil
}

// failure keeps an error that is for the caller already.
func failure(err error) error {
	switch {
	case errors.Is(err, runcontrol.ErrNoRepository):
		return connect.NewError(connect.CodeNotFound, fmt.Errorf("%w; tada repositories shows the names", err))
	}
	return rpc.Internal("repositories", err)
}
