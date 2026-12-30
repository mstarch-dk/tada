package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/gen/db"
)

// How long the session of a person lasts. It is enough for an approval too. The
// owner chose both (ADR-0019).
const (
	sessionLife   = 30 * 24 * time.Hour // after the login
	sessionUnused = 7 * 24 * time.Hour  // after the last use
)

// unattendedHeader is on a request that a page sends by itself, and no person. It
// does not count as use of the session. web/src/live.tsx sends it.
const unattendedHeader = "Tada-Unattended"

// Sessions knows who is logged in.
type Sessions struct {
	Pool   *pgxpool.Pool
	Issuer string // of the logins that count
	cookie string // that has the token in a browser; empty: only the header counts
	pages  string // the address of the pages; empty: there are none
}

// identity is a person as a login describes them.
type identity struct {
	subject string // never changes, unlike the name
	login   string
	role    Role // from the configuration, or empty
}

// begin records a login and returns the token of a new session. A person
// without a role gets none, but is recorded, so that somebody can give them one.
func (s *Sessions) begin(ctx context.Context, who identity) (token string, err error) {
	token = newToken()

	var refused error
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		person, err := q.SavePerson(ctx, db.SavePersonParams{Issuer: s.Issuer, Subject: who.subject, Login: printable(who.login)})
		if err != nil {
			return err
		}
		if who.role != "" {
			added, err := q.GrantRole(ctx, db.GrantRoleParams{PersonID: person, Issuer: s.Issuer, Role: string(who.role)})
			if err != nil {
				return err
			}
			if added > 0 {
				if err := writeEvent(ctx, q, "role.granted", pgtype.UUID{}, roleChange(person.Bytes, who.role)); err != nil {
					return err
				}
			}
		}
		count, err := q.CountRoles(ctx, person)
		if err != nil {
			return err
		}
		if count == 0 {
			refused = connect.NewError(connect.CodePermissionDenied, fmt.Errorf(
				"%s has no role in tada; an administrator can give you one. You are person %s", printable(who.login), uuid.UUID(person.Bytes)))
			return writeEvent(ctx, q, "person.login_refused", person, nil)
		}
		if err := errors.Join(q.DeleteEndedSessions(ctx, db.DeleteEndedSessionsParams{Life: interval(sessionLife), Unused: interval(sessionUnused)}), q.DeleteEndedAssistantTokens(ctx, db.DeleteEndedAssistantTokensParams{Life: interval(assistantLife), Unused: interval(assistantUnused)})); err != nil {
			return err
		}
		if err := writeEvent(ctx, q, "person.logged_in", person, nil); err != nil {
			return err
		}
		return q.CreateSession(ctx, db.CreateSessionParams{TokenSha256: hash(token), PersonID: person})
	})
	if err != nil {
		return "", internal("record the login", err)
	}
	if refused != nil {
		return "", refused
	}
	return token, nil
}

func newToken() string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw) // never fails
	return base64.RawURLEncoding.EncodeToString(raw)
}

// caller returns who has the session of a request, or whose assistant sent it.
func (s *Sessions) caller(ctx context.Context, header http.Header) (Caller, error) {
	token, found := s.token(header)
	if !found {
		return Caller{}, connect.NewError(connect.CodeUnauthenticated, errors.New("you are not logged in"))
	}
	if strings.HasPrefix(token, AssistantPrefix) {
		return s.assistant(ctx, token)
	}
	row, err := db.New(s.Pool).UseSession(ctx, db.UseSessionParams{
		TokenSha256: hash(token), Issuer: s.Issuer, Life: interval(sessionLife), Unused: interval(sessionUnused),
		Unattended: header.Get(unattendedHeader) != "",
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Caller{}, connect.NewError(connect.CodeUnauthenticated, errors.New("your session has ended: log in again"))
	}
	if err != nil {
		return Caller{}, internal("look up the session", err)
	}
	c := Caller{ID: row.PersonID.Bytes, Login: row.Login}
	for _, r := range row.Roles {
		c.Roles = append(c.Roles, Role(r))
	}
	return c, nil
}

func (s *Sessions) end(ctx context.Context, header http.Header) error {
	token, found := s.token(header)
	if !found {
		return nil
	}
	q := db.New(s.Pool)
	remove := q.DeleteSession
	if strings.HasPrefix(token, AssistantPrefix) {
		remove = q.DeleteAssistantToken
	}
	if err := remove(ctx, hash(token)); err != nil {
		return internal("end the session", err)
	}
	return nil
}

// token finds the session of a request: the command line sends it in a header,
// a browser as a cookie.
func (s *Sessions) token(header http.Header) (string, bool) {
	if token, found := bearer(header); found || s.cookie == "" {
		return token, found
	}
	cookie, err := (&http.Request{Header: header}).Cookie(s.cookie)
	if err != nil || cookie.Value == "" {
		return "", false
	}
	return cookie.Value, true
}

func bearer(header http.Header) (string, bool) {
	token, found := strings.CutPrefix(header.Get("Authorization"), "Bearer ")
	return token, found && token != ""
}

func hash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// printable makes a name safe to show in a terminal.
func printable(name string) string {
	name = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, name)
	if r := []rune(name); len(r) > 100 {
		name = string(r[:100])
	}
	if name == "" {
		return "unnamed"
	}
	return name
}

// writeEvent adds an entry to the audit log.
func writeEvent(ctx context.Context, q *db.Queries, event string, person pgtype.UUID, data map[string]string) error {
	if data == nil {
		data = map[string]string{}
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return q.WriteEvent(ctx, db.WriteEventParams{Type: event, Service: "api", PersonID: person, Data: encoded})
}

func roleChange(person uuid.UUID, role Role) map[string]string {
	return map[string]string{"person": person.String(), "role": string(role)}
}
