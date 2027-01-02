package pipeline

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"tada/internal/auth"
	"tada/internal/definition"
	"tada/internal/environment"
	"tada/internal/failures"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/modelgateway"
	"tada/internal/pg"
	"tada/internal/planning"
	"tada/internal/runcontrol"
	"tada/internal/runtoken"
)

// Which model the agents of a run use (ADR-0043). It is decided once, when the
// run is made, and is then in its settings.

// mainRole is the role that does the work of a pipeline, for a model that somebody
// chose without a role.
func mainRole(agents []definition.Agent) string {
	if slices.ContainsFunc(agents, func(a definition.Agent) bool { return a.Role == "implementer" }) {
		return "implementer"
	}
	return agents[0].Role
}

// choose fills in the model of each role: the one that somebody chose for this
// run, or else the one of the repository, of all repositories, or of the
// definition. It refuses models that may not work together or not on this code,
// so that nothing is paid before. If no review can be due, the reviewer of an
// optional step needs no model: it gets one if it can, for somebody who asks for a
// review later.
func (s Settings) choose(ctx context.Context, q *db.Queries, set *definition.Set, repository pgtype.UUID, dataLevel string, review bool) (Settings, error) {
	pipeline, ok := set.Pipelines[s.pipeline()]
	agents := set.AgentsOf(pipeline)
	if !ok || len(agents) == 0 {
		return s, unusablef("there is no pipeline %s with an agent", s.pipeline())
	}
	chosen := maps.Clone(s.Models)
	if chosen == nil {
		chosen = map[string]string{}
	}
	main := mainRole(agents)
	if s.Model != "" {
		if other := chosen[main]; other != "" && other != s.Model {
			return s, unusablef("there are two models for the role %s: %s and %s", main, s.Model, other)
		}
		chosen[main] = s.Model
	}
	named := slices.Concat(slices.Collect(maps.Keys(chosen)), slices.Collect(maps.Keys(s.Executors)), slices.Collect(maps.Keys(s.FakeScripts)))
	for _, role := range slices.Sorted(slices.Values(named)) {
		if !slices.ContainsFunc(agents, func(a definition.Agent) bool { return a.Role == role }) {
			return s, unusablef("the pipeline %s has no agent with the role %q", s.pipeline(), role)
		}
	}
	rows, err := q.ListRoleModels(ctx, repository)
	if err != nil {
		return s, err
	}
	for _, row := range rows { // that of the repository comes first
		chosen[row.Role] = cmp.Or(chosen[row.Role], row.Model)
	}
	var without []string // roles that the run can do without
	if !review {
		without = slices.DeleteFunc(set.OptionalRoles(pipeline), func(role string) bool { return s.Models[role] != "" })
	}
	models := map[string]string{}
	for _, a := range agents {
		model := cmp.Or(chosen[a.Role], a.Model.Primary)
		switch before, twice := models[a.Role]; {
		case slices.Contains(without, a.Role) && (definition.Known.Models[model] == "" || s.paid() && !modelgateway.Allows(model, dataLevel)):
			continue
		case model == "":
			return s, unusablef("no model is set for the role %s. An administrator sets one with tada models set %s <model>, or name one for this run with --model", a.Role, a.Role)
		case twice && before != model:
			return s, unusablef("the definitions name two models for the role %s: %s and %s. Set one: tada models set %s <model>", a.Role, before, model, a.Role)
		case definition.Known.Models[model] == "":
			return s, unusablef("model-gateway has no model %q; there are %s", model, strings.Join(known(), ", "))
		case s.paid() && !modelgateway.Allows(model, dataLevel):
			return s, unusablef("the data level %s of the repository does not allow the model %s of the role %s (docs/adr/0004)", dataLevel, model, a.Role)
		}
		models[a.Role] = model
	}
	s.Model, s.Models = models[main], models
	err = definition.Known.Independent(with(agents, models), models)
	if err != nil && len(without) > 0 { // the reviewer is not independent, and nobody needs one
		maps.DeleteFunc(models, func(role, _ string) bool { return slices.Contains(without, role) })
		err = definition.Known.Independent(with(agents, models), models)
	}
	if err != nil {
		return s, unusablef("%w", err)
	}
	return s, nil
}

// paid says whether real models see the code.
func (s Settings) paid() bool {
	return s.GatewayMode == runtoken.Live || s.GatewayMode == runtoken.Record
}

// with returns the agents whose role has a model.
func with(agents []definition.Agent, models map[string]string) []definition.Agent {
	return slices.DeleteFunc(slices.Clone(agents), func(a definition.Agent) bool { return models[a.Role] == "" })
}

// Reviewable says why no reviewer can look at a change of a run with these
// settings, or nothing. Those of a run that exists have the model of each role, and
// those of runs that tada starts by itself have none yet.
func Reviewable(ctx context.Context, q *db.Queries, versions Versions, repository pgtype.UUID, dataLevel string, data []byte) error {
	s, err := parseSettings(data)
	if err != nil {
		return err
	}
	set, err := newestSet(ctx, versions)
	if err != nil {
		return err
	}
	if !hasReviewer(set, s.pipeline()) {
		return unusablef("the pipeline %s has no reviewer. Choose never or by_hand, or let the repository use the pipeline %s", s.pipeline(), workName)
	}
	if s.Models == nil {
		_, err = s.choose(ctx, q, set, repository, dataLevel, true)
		return err
	}
	for _, a := range set.AgentsOf(set.Pipelines[s.pipeline()]) {
		if reviews(a) && s.Models[a.Role] == "" {
			return unusablef("this run began without a model for the role %s, because the one that is set cannot be used here: the data level of the repository forbids it, or it is of the family of the model that writes the change", a.Role)
		}
	}
	return nil
}

func hasReviewer(set *definition.Set, pipeline string) bool {
	return slices.ContainsFunc(set.AgentsOf(set.Pipelines[pipeline]), reviews)
}

// unusable: these models cannot do this run. The text is for a person.
type unusable struct{ error }

func unusablef(format string, args ...any) error { return unusable{fmt.Errorf(format, args...)} }

func known() []string { return slices.Sorted(maps.Keys(definition.Known.Models)) }

// model of a role. A run from before TASK-21.30 has one for all its agents.
func (s Settings) model(role string) (string, error) {
	if s.Models == nil {
		return s.Model, nil
	}
	if model := s.Models[role]; model != "" {
		return model, nil
	}
	return "", person("the run has no model for the role %s, because the definitions changed after it was made. Start it again", role)
}

// fits checks the models of a run against the definitions of this worker, which
// can be others than those with which the run was made.
func (s Settings) fits(agents []definition.Agent, optional []string) error {
	models := map[string]string{}
	for _, a := range agents {
		if s.Models != nil && s.Models[a.Role] == "" && slices.Contains(optional, a.Role) {
			continue // it began without a reviewer
		}
		model, err := s.model(a.Role)
		if err != nil {
			return err
		}
		models[a.Role] = model
	}
	if err := definition.Known.Independent(with(agents, models), models); err != nil {
		return person("%v", err)
	}
	return nil
}

// Obstacle says why no run could begin by itself in a repository with the models
// that are set and the decision about real ones, or nothing.
func Obstacle(ctx context.Context, q *db.Queries, versions Versions, repository pgtype.UUID, row db.GetStartSettingsRow) string {
	set, err := newestSet(ctx, versions)
	var s Settings
	if err == nil {
		s, err = startSettings(row.StartSettings)
	}
	if err == nil && s.paid() {
		if missing := s.realModel(row.DataLevel, row.RealModelInWork); missing != nil {
			err = unusable{missing}
		}
	}
	if err == nil {
		_, err = s.choose(ctx, q, set, repository, row.DataLevel, false)
	}
	switch {
	case err == nil:
		return ""
	case errors.As(err, new(unusable)):
		return "No run can begin by itself: " + err.Error() + "."
	}
	log.Printf("models for a start: %v", err)
	return "The settings for runs that tada starts by itself cannot be read."
}

// Model is the one of the agent that does the work of a repository, for an
// estimate, or nothing if none can be used.
func Model(ctx context.Context, q *db.Queries, versions Versions, repository pgtype.UUID) string {
	set, err := newestSet(ctx, versions)
	if err != nil {
		return ""
	}
	s, err := Settings{}.choose(ctx, q, set, repository, "", false)
	if err != nil {
		return "" // Obstacle says why
	}
	return s.Model
}

// ModelAPI implements tada.v1.ModelService in api. internal/auth checks the role
// of the caller before it is called.
type ModelAPI struct {
	Pool        *pgxpool.Pool
	Definitions Versions
}

// rolesOf are the roles that an agent has.
func rolesOf(set *definition.Set) []string {
	var roles []string
	for _, agent := range set.Agents {
		roles = append(roles, agent.Role)
	}
	slices.Sort(roles)
	return slices.Compact(roles)
}

// optional are the roles in which tada asks a model by itself, without an agent. No
// run needs them, so nothing has to be set.
var optional = []string{failures.Role, planning.Role}

// settable are the roles that can have a model.
func settable(set *definition.Set) []string {
	return slices.Sorted(slices.Values(slices.Concat(rolesOf(set), optional)))
}

// ListModels implements tadav1connect.ModelServiceHandler.
func (a ModelAPI) ListModels(ctx context.Context, _ *connect.Request[tadav1.ListModelsRequest]) (*connect.Response[tadav1.ListModelsResponse], error) {
	definitions, err := newestSet(ctx, a.Definitions)
	if err != nil {
		return nil, unfit(err)
	}
	rows, err := db.New(a.Pool).ListAllRoleModels(ctx)
	if err != nil {
		return nil, internal(err)
	}
	answer := &tadav1.ListModelsResponse{Known: known()}
	for _, name := range answer.Known {
		provider, levels := modelgateway.About(name)
		answer.KnownModels = append(answer.KnownModels, &tadav1.KnownModel{Name: name, Provider: provider, Family: definition.Known.Models[name], DataLevels: levels})
	}
	set := map[string]bool{} // for all repositories
	for _, r := range rows {
		answer.Models = append(answer.Models, &tadav1.RoleModel{Role: r.Role, Repository: r.Repository, Model: r.Model, SetBy: r.SetBy, SetAt: timestamppb.New(r.SetAt.Time)})
		set[r.Role] = set[r.Role] || r.Repository == ""
	}
	for _, role := range rolesOf(definitions) {
		if set[role] {
			continue
		}
		var primary []string
		for _, agent := range definitions.Agents {
			if agent.Role == role {
				primary = append(primary, agent.Model.Primary)
			}
		}
		slices.Sort(primary)
		for _, model := range slices.Compact(primary) {
			answer.Models = append(answer.Models, &tadav1.RoleModel{Role: role, Model: model, FromDefinition: model != ""})
		}
	}
	for _, role := range optional {
		if !set[role] {
			answer.Models = append(answer.Models, &tadav1.RoleModel{Role: role, Optional: true})
		}
	}
	slices.SortStableFunc(answer.Models, func(a, b *tadav1.RoleModel) int {
		return cmp.Or(cmp.Compare(a.Role, b.Role), cmp.Compare(a.Repository, b.Repository))
	})
	return connect.NewResponse(answer), nil
}

// SetModel implements tadav1connect.ModelServiceHandler. Runs that exist keep
// their models.
func (a ModelAPI) SetModel(ctx context.Context, req *connect.Request[tadav1.SetModelRequest]) (*connect.Response[tadav1.SetModelResponse], error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	m := req.Msg
	var roles []string
	if m.Model != "" { // one that is set for a role that is gone can still be taken back
		set, err := newestSet(ctx, a.Definitions)
		if err != nil {
			return nil, unfit(err)
		}
		roles = settable(set)
	}
	switch {
	case m.Model != "" && !slices.Contains(roles, m.Role):
		return nil, invalid(fmt.Sprintf("no agent has the role %q; there are %s", m.Role, strings.Join(roles, ", ")))
	case m.Model != "" && definition.Known.Models[m.Model] == "":
		return nil, invalid(fmt.Sprintf("model-gateway has no model %q; there are %s", m.Model, strings.Join(known(), ", ")))
	}
	by := runcontrol.By{Service: "api", Person: caller.ID}
	change := func(q *db.Queries, repository pgtype.UUID) (map[string]any, error) {
		before, err := q.GetRoleModel(ctx, db.GetRoleModelParams{RepositoryID: repository, Role: m.Role})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if m.Model == "" {
			if before == "" {
				return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("no model is set there for the role %q", m.Role))
			}
			err = q.DeleteRoleModel(ctx, db.DeleteRoleModelParams{RepositoryID: repository, Role: m.Role})
		} else {
			err = q.SetRoleModel(ctx, db.SetRoleModelParams{RepositoryID: repository, Role: m.Role, Model: m.Model, SetBy: pg.UUID(caller.ID)})
		}
		return map[string]any{"role": m.Role, "model": m.Model, "before": before}, err
	}
	const event = "model.changed"
	var err error
	if m.Repository == "" {
		err = runcontrol.ChangeEverything(ctx, a.Pool, event, by, func(q *db.Queries) (map[string]any, error) { return change(q, pgtype.UUID{}) })
	} else {
		err = runcontrol.ChangeRepository(ctx, a.Pool, m.Repository, event, by, func(q *db.Queries, row db.GetRepositoryByNameRow) (map[string]any, error) {
			return change(q, row.ID)
		})
	}
	if errors.Is(err, runcontrol.ErrNoRepository) {
		return nil, connect.NewError(connect.CodeNotFound, err)
	}
	if err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(&tadav1.SetModelResponse{}), nil
}

// Snapshot finds the environment of a repository, by its product host and its name there, for
// a question to a model without a run of this package.
func (a *Activities) Snapshot(ctx context.Context, host, product string) (environment.Snapshot, error) {
	name, err := environmentOf(host, product)
	if err != nil {
		return environment.Snapshot{}, errors.Join(environment.ErrNoSnapshot, err)
	}
	return a.Images.Latest(ctx, name)
}
