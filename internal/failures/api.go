package failures

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"tada/internal/auth"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

const (
	defaultDays = 30
	maxDays     = 3650
	maxReason   = 2000 // as in run_classifications
)

// API implements tada.v1.FailureService. internal/auth checks the role of the
// caller before it is called.
type API struct{ Pool *pgxpool.Pool }

func internal(err error) error {
	if connect.CodeOf(err) != connect.CodeUnknown {
		return err
	}
	log.Printf("failures: %v", err)
	return connect.NewError(connect.CodeInternal, errors.New("the server has a problem; its log says more"))
}

func refuse(code connect.Code, format string, args ...any) error {
	return connect.NewError(code, fmt.Errorf(format, args...))
}

func shown(classes []db.FailureClass) (list []*tadav1.FailureClass) {
	for _, c := range classes {
		list = append(list, &tadav1.FailureClass{Name: c.Name, Cause: c.Cause, About: c.About})
	}
	return list
}

// GetFailures implements tadav1connect.FailureServiceHandler.
func (a API) GetFailures(ctx context.Context, req *connect.Request[tadav1.GetFailuresRequest]) (*connect.Response[tadav1.GetFailuresResponse], error) {
	days := req.Msg.Days
	switch {
	case days == 0:
		days = defaultDays
	case days < 0 || days > maxDays:
		return nil, refuse(connect.CodeInvalidArgument, "the number of days is between 1 and %d", maxDays)
	}
	since := pgtype.Timestamptz{Time: time.Now().AddDate(0, 0, -int(days)), Valid: true}
	q := db.New(a.Pool)
	classes, err := q.ListFailureClasses(ctx)
	if err != nil {
		return nil, internal(err)
	}
	results, err := q.CountResults(ctx, db.CountResultsParams{Since: since, Repository: req.Msg.Repository, MadeUp: req.Msg.MadeUp})
	if err != nil {
		return nil, internal(err)
	}
	checked, err := q.CountChecked(ctx, db.CountCheckedParams{Since: since, Repository: req.Msg.Repository, MadeUp: req.Msg.MadeUp})
	if err != nil {
		return nil, internal(err)
	}
	answer := &tadav1.GetFailuresResponse{Classes: shown(classes), Days: days}
	for _, r := range results {
		answer.Results = append(answer.Results, &tadav1.ResultCount{
			Result: r.Result, Class: r.Class, Cause: r.Cause, Source: r.Source, Settled: r.Settled, Model: r.Model,
			Pipeline: r.Pipeline, Version: r.Version, TadaVersion: r.TadaVersion, Runs: int32(r.Runs), //nolint:gosec // a number of runs
		})
	}
	for _, c := range checked {
		answer.Checked = append(answer.Checked, &tadav1.CheckedCount{Source: c.Source, Checked: int32(c.Checked), Agreed: int32(c.Agreed)}) //nolint:gosec // a number of runs
	}
	return connect.NewResponse(answer), nil
}

// ListFailuresToCheck implements tadav1connect.FailureServiceHandler.
func (a API) ListFailuresToCheck(ctx context.Context, req *connect.Request[tadav1.ListFailuresToCheckRequest]) (*connect.Response[tadav1.ListFailuresToCheckResponse], error) {
	q := db.New(a.Pool)
	classes, err := q.ListFailureClasses(ctx)
	if err != nil {
		return nil, internal(err)
	}
	rows, err := q.ListFailuresToCheck(ctx, db.ListFailuresToCheckParams{Repository: req.Msg.Repository, MadeUp: req.Msg.MadeUp})
	if err != nil {
		return nil, internal(err)
	}
	answer := &tadav1.ListFailuresToCheckResponse{Classes: shown(classes)}
	for _, r := range rows {
		answer.Total = int32(r.Total) //nolint:gosec // a number of runs
		answer.Failures = append(answer.Failures, &tadav1.FailureToCheck{
			RunId: uuid.UUID(r.RunID.Bytes).String(), Repository: r.ProductName, Title: r.Title, EndedAt: timestamppb.New(r.EndedAt.Time), EndReason: r.EndReason,
			Class: r.Class, Cause: r.Cause, Source: r.Source, SaidBy: r.SaidBy, Reason: r.Reason, Problem: r.Problem,
		})
	}
	return connect.NewResponse(answer), nil
}

// ClassifyRun implements tadav1connect.FailureServiceHandler. A run that made a
// change or a plan can have a class too: a gate can have let something through.
func (a API) ClassifyRun(ctx context.Context, req *connect.Request[tadav1.ClassifyRunRequest]) (*connect.Response[tadav1.ClassifyRunResponse], error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return nil, refuse(connect.CodeUnauthenticated, "who are you?")
	}
	id, err := uuid.Parse(req.Msg.RunId)
	if err != nil {
		return nil, refuse(connect.CodeInvalidArgument, "the id is not valid")
	}
	reason := strings.TrimSpace(req.Msg.Reason)
	if utf8.RuneCountInString(reason) > maxReason || strings.ContainsRune(reason, 0) {
		return nil, refuse(connect.CodeInvalidArgument, "the reason can have at most %d characters", maxReason)
	}
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		classes, err := q.ListFailureClasses(ctx)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(classes, func(c db.FailureClass) bool { return c.Name == req.Msg.Class }) {
			var names []string
			for _, c := range classes {
				names = append(names, c.Name)
			}
			return refuse(connect.CodeInvalidArgument, "there is no class %q; there are %s", req.Msg.Class, strings.Join(names, ", "))
		}
		run, facts, err := load(ctx, q, pgUUID(id))
		if errors.Is(err, pgx.ErrNoRows) {
			return refuse(connect.CodeNotFound, "there is no run %s that has ended", id)
		}
		if err != nil {
			return err
		}
		if !slices.Contains([]string{"failed", "change", "plan"}, run.Result) {
			return refuse(connect.CodeFailedPrecondition, "this run did not fail: its result is %s", run.Result)
		}
		if err := q.AddClassOfPerson(ctx, db.AddClassOfPersonParams{
			RunID: pgUUID(id), Class: req.Msg.Class, StepID: maybe(facts.CountsFor(Class(req.Msg.Class))), PersonID: pgUUID(caller.ID), Reason: reason,
		}); err != nil {
			return err
		}
		data, err := json.Marshal(map[string]string{"class": req.Msg.Class})
		if err != nil {
			return err
		}
		return q.WriteEvent(ctx, db.WriteEventParams{
			Type: "run.classified", Service: "api", PersonID: pgUUID(caller.ID), RepositoryID: run.RepositoryID, RunID: pgUUID(id), Data: data,
		})
	})
	if err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(&tadav1.ClassifyRunResponse{}), nil
}
