// Package auth decides who may do what in tada (ADR-0019): login, sessions,
// roles, and the rules on approvals.
package auth

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"connectrpc.com/connect"
	"github.com/google/uuid"
)

// Role is what a person has in tada. Each role includes the ones before it.
type Role string

// The roles, from the one that may least.
const (
	Viewer   Role = "viewer"
	Operator Role = "operator"
	Approver Role = "approver"
	Admin    Role = "admin"
)

var roles = []Role{Viewer, Operator, Approver, Admin}

// Action is something that needs a role.
type Action string

// The actions of ADR-0019, and those on tools.
const (
	See                Action = "see work items, runs and results"
	ReadTranscript     Action = "read a transcript" // a repository can want a higher role (ADR-0027)
	StartRun           Action = "start a run"
	SteerRun           Action = "steer a run"
	AnswerRun          Action = "answer a question of a run"
	TakeOverRun        Action = "take over a run"
	StopRun            Action = "stop a run"
	Approve            Action = "approve a promotion" // also needs a login less than 1 hour old
	AnswerGate         Action = "answer a gate"
	ChangePeople       Action = "change people and their roles"
	ChangeBudgets      Action = "change budgets"
	ChangeRepositories Action = "change repositories"
	ChangeModels       Action = "change the model of a role"
	ApproveTool        Action = "approve a tool" // also needs a login less than 1 hour old
	BlockTool          Action = "block a tool"
	AllowUnattended    Action = "allow work without an approval" // also needs a login less than 1 hour old
	ClassifyFailure    Action = "say why a run failed"
	AgreeToEnd         Action = "agree that nothing had to be done"
	// For the runs of a person. Nobody asks for it: the worker looks when a run
	// begins (ADR-0021).
	PullPackages Action = "let runs pull packages"

	// Those of ADR-0038, for the backlog.
	ChangeBacklog  Action = "change the backlog"
	AskForPlanning Action = "ask a model for help with the backlog" // costs money, so not for assistants
	ReleaseItem    Action = "release an item to tada"
	MarkPublic     Action = "mark an item as public" // agents may then show it on GitHub
	ApprovePlan    Action = "approve a plan"
	AnswerRequest  Action = "answer a request"
	WidenRights    Action = "answer a request that widens what tada or an agent may do"
	DeleteItem     Action = "delete an item"
	ExportBacklog  Action = "export the backlog"
	ImportBacklog  Action = "import a backlog" // sets numbers, dates and names

	ManageAssistants Action = "make or end the token of an assistant"
)

// needs has the lowest role for each action.
var needs = map[Action]Role{
	See:                Viewer,
	ReadTranscript:     Operator,
	StartRun:           Operator,
	SteerRun:           Operator,
	AnswerRun:          Operator,
	TakeOverRun:        Operator,
	StopRun:            Operator,
	Approve:            Approver,
	AnswerGate:         Approver,
	ChangePeople:       Admin,
	ChangeBudgets:      Admin,
	ChangeRepositories: Admin,
	ChangeModels:       Admin,
	ApproveTool:        Admin,
	BlockTool:          Admin,
	AllowUnattended:    Admin,
	ClassifyFailure:    Operator,
	AgreeToEnd:         Operator,
	PullPackages:       Admin,
	ChangeBacklog:      Operator,
	AskForPlanning:     Operator,
	ReleaseItem:        Operator,
	MarkPublic:         Approver,
	ApprovePlan:        Operator,
	AnswerRequest:      Operator,
	WidenRights:        Admin,
	DeleteItem:         Admin,
	ExportBacklog:      Operator,
	ImportBacklog:      Admin,
	ManageAssistants:   Viewer,
}

// Caller is the person who sent a request, or for whom their assistant did, as
// the database knew them when it arrived.
type Caller struct {
	ID    uuid.UUID
	Login string // only for display
	Roles []Role
	Fresh bool // logged in less than 1 hour ago
	// Assistant is the name of the assistant that sent the request, with a token of
	// its own. Empty: the person did.
	Assistant string
}

// May returns nil if the caller may do this, and otherwise an error for the
// response. The check in front of every RPC calls it already; call it again for
// an action that depends on the contents of a request. An assistant may at most
// what its person may, and only what is in assistantMay.
func (c Caller) May(action Action) error {
	if len(c.Roles) == 0 {
		return connect.NewError(connect.CodePermissionDenied, errors.New("you have no role in tada any more; ask an administrator"))
	}
	if c.Assistant != "" {
		if err := notForAssistants(action); err != nil {
			return err
		}
	}
	least, known := needs[action]
	if !known {
		return connect.NewError(connect.CodePermissionDenied, fmt.Errorf("nobody may %q", action))
	}
	if err := c.Needs(least, string(action)); err != nil {
		return err
	}
	if (action == Approve || action == ApproveTool || action == AllowUnattended) && !c.Fresh {
		return connect.NewError(connect.CodeUnauthenticated, errors.New("an approval needs a login that is less than 1 hour old: log in again"))
	}
	return nil
}

// Needs returns nil if the caller has the role, or one that includes it. It is
// for a rule that is not the same everywhere, such as that of a repository.
func (c Caller) Needs(least Role, what string) error {
	if slices.Contains(roles, least) && slices.ContainsFunc(c.Roles, func(r Role) bool { return slices.Index(roles, r) >= slices.Index(roles, least) }) {
		return nil
	}
	return connect.NewError(connect.CodePermissionDenied, fmt.Errorf("to %s you need the role %s; you have: %s", what, least, join(c.Roles)))
}

func join(roles []Role) string {
	names := make([]string, len(roles))
	for i, r := range roles {
		names[i] = string(r)
	}
	return strings.Join(names, ", ")
}

// RolesFor returns every role that may do this.
func RolesFor(action Action) (names []string) {
	least, known := needs[action]
	if !known {
		return nil
	}
	for _, role := range roles[slices.Index(roles, least):] {
		names = append(names, string(role))
	}
	return names
}

type callerKey struct{}

// WithCaller returns a context for a handler. Only the check in front of the
// handlers and tests use it.
func WithCaller(ctx context.Context, c Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, c)
}

// CallerFrom returns who sent the request that a handler works on. There is
// always one, except in the RPCs to log in and out.
func CallerFrom(ctx context.Context) (Caller, bool) {
	c, ok := ctx.Value(callerKey{}).(Caller)
	return c, ok
}
