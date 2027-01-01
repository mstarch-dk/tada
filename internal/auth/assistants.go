package auth

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"google.golang.org/protobuf/types/known/timestamppb"

	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/pg"
)

// AssistantPrefix is how the token of an assistant begins. So the command line,
// a person and a scan for secrets can tell it from the session of a person.
const AssistantPrefix = "tada_assistant_"

// How long the token of an assistant lives. A person renews it by hand.
// The owner chose both (ADR-0038). Nothing else in the code has them, but
// docs/assistants.md and threat T32 do.
const (
	assistantLife   = 30 * 24 * time.Hour // after it was made
	assistantUnused = 7 * 24 * time.Hour  // after the last use
)

func interval(d time.Duration) pgtype.Interval {
	return pgtype.Interval{Microseconds: d.Microseconds(), Valid: true}
}

// assistantMay has everything that the assistant of a person may do, if the
// person may (ADR-0038). Every other action is refused, also one that is added
// later. Think of a misled assistant before you add one (threat T32). AnswerRun is the
// decision of the owner: the answer goes on to the agent as data, and the gates and
// the merge come after it. AskForReview is refused once more by internal/backlog where
// the setting does not allow it, and the result always waits for a person. HandInReview
// is advice: only the approver sees it, and it changes nothing that tada does.
var assistantMay = []Action{See, ChangeBacklog, AnswerRun, AskForReview, HandInReview}

// notForAssistants refuses what only the person may do.
func notForAssistants(action Action) error {
	if slices.Contains(assistantMay, action) {
		return nil
	}
	return connect.NewError(connect.CodePermissionDenied, fmt.Errorf("an assistant may not %s: only the person can, and not with the token of the assistant", action))
}

// assistant returns whose assistant has a token.
func (s *Sessions) assistant(ctx context.Context, token string) (Caller, error) {
	row, err := db.New(s.Pool).UseAssistantToken(ctx, db.UseAssistantTokenParams{
		TokenSha256: hash(token), Issuer: s.Issuer, Life: interval(assistantLife), Unused: interval(assistantUnused),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Caller{}, connect.NewError(connect.CodeUnauthenticated, errors.New("the token of this assistant has ended. Its person makes a new one on the page Assistants of tada, and stores it where the assistant works with: tada login --assistant"))
	}
	if err != nil {
		return Caller{}, internal("look up the token of the assistant", err)
	}
	c := Caller{ID: row.PersonID.Bytes, Login: row.Login, Assistant: row.Name}
	for _, r := range row.Roles {
		c.Roles = append(c.Roles, Role(r))
	}
	return c, nil
}

// AssistantAPI implements tada.v1.AssistantService.
type AssistantAPI struct{ Sessions *Sessions }

// CreateAssistantToken makes a token for an assistant of the caller.
func (a AssistantAPI) CreateAssistantToken(ctx context.Context, req *connect.Request[tadav1.CreateAssistantTokenRequest]) (*connect.Response[tadav1.CreateAssistantTokenResponse], error) {
	name := strings.TrimSpace(req.Msg.Name)
	if name == "" || name != printable(name) || utf8.RuneCountInString(name) > 60 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("an assistant needs a name of at most 60 characters that can be seen, such as claude-laptop"))
	}
	caller, _ := CallerFrom(ctx)
	session, _ := a.Sessions.token(req.Header())
	token := AssistantPrefix + newToken()
	var row db.AssistantToken
	err := pgx.BeginFunc(ctx, a.Sessions.Pool, func(tx pgx.Tx) (err error) {
		q := db.New(tx)
		if err := q.DeleteEndedAssistantTokens(ctx, db.DeleteEndedAssistantTokensParams{Life: interval(assistantLife), Unused: interval(assistantUnused)}); err != nil { // so that its name is free again
			return err
		}
		if row, err = q.CreateAssistantToken(ctx, db.CreateAssistantTokenParams{TokenSha256: hash(token), Name: name, SessionSha256: hash(session)}); err != nil {
			return err
		}
		return writeEvent(ctx, q, "assistant.token_created", pg.UUID(caller.ID), map[string]string{"assistant": name})
	})
	if refused := (*pgconn.PgError)(nil); errors.As(err, &refused) && refused.ConstraintName == "one_assistant_of_a_name" {
		return nil, connect.NewError(connect.CodeAlreadyExists, errors.New("you have an assistant with this name: end its token first, or choose another name"))
	}
	if errors.Is(err, pgx.ErrNoRows) { // it ended since the check
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("your session has ended: log in again"))
	}
	if err != nil {
		return nil, internal("make a token for the assistant", err)
	}
	return connect.NewResponse(&tadav1.CreateAssistantTokenResponse{Token: token, Assistant: tokenMessage(row)}), nil
}

// ListAssistantTokens returns the assistants of the caller.
func (a AssistantAPI) ListAssistantTokens(ctx context.Context, _ *connect.Request[tadav1.ListAssistantTokensRequest]) (*connect.Response[tadav1.ListAssistantTokensResponse], error) {
	caller, _ := CallerFrom(ctx)
	rows, err := db.New(a.Sessions.Pool).ListAssistantTokens(ctx, db.ListAssistantTokensParams{
		PersonID: pg.UUID(caller.ID), Life: interval(assistantLife), Unused: interval(assistantUnused),
	})
	if err != nil {
		return nil, internal("list the assistants", err)
	}
	resp := &tadav1.ListAssistantTokensResponse{}
	for _, row := range rows {
		resp.Assistants = append(resp.Assistants, tokenMessage(row))
	}
	return connect.NewResponse(resp), nil
}

// EndAssistantToken ends one of the caller.
func (a AssistantAPI) EndAssistantToken(ctx context.Context, req *connect.Request[tadav1.EndAssistantTokenRequest]) (*connect.Response[tadav1.EndAssistantTokenResponse], error) {
	id, err := uuid.Parse(req.Msg.Id)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("id must be the id of an assistant, not its name"))
	}
	caller, _ := CallerFrom(ctx)
	err = pgx.BeginFunc(ctx, a.Sessions.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		name, err := q.EndAssistantToken(ctx, db.EndAssistantTokenParams{ID: pg.UUID(id), PersonID: pg.UUID(caller.ID)})
		if err != nil {
			return err
		}
		return writeEvent(ctx, q, "assistant.token_ended", pg.UUID(caller.ID), map[string]string{"assistant": name})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("you have no such assistant, or its token has ended already"))
	}
	if err != nil {
		return nil, internal("end the token of the assistant", err)
	}
	return connect.NewResponse(&tadav1.EndAssistantTokenResponse{}), nil
}

func tokenMessage(row db.AssistantToken) *tadav1.AssistantToken {
	ends, unused := row.CreatedAt.Time.Add(assistantLife), row.LastUsedAt.Time.Add(assistantUnused)
	if unused.After(ends) {
		unused = ends
	}
	return &tadav1.AssistantToken{
		Id: uuid.UUID(row.ID.Bytes).String(), Name: row.Name, CreatedAt: timestamppb.New(row.CreatedAt.Time), LastUsedAt: timestamppb.New(row.LastUsedAt.Time),
		EndsAt: timestamppb.New(ends), EndsUnusedAt: timestamppb.New(unused),
	}
}
