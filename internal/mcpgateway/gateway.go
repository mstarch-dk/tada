// Package mcpgateway decides which tools the agents of a run can use (ADR-0015).
// agentgateway speaks MCP with the sandboxes and the servers, and asks this
// package before each request and after each result. Only hook.go knows
// agentgateway.
package mcpgateway

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/definition"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/redact"
	"tada/internal/tracing"
)

// maxCalls of tools in a run. agentgateway limits how fast they come.
const maxCalls = 500

// Gateway is the policy.
type Gateway struct {
	Pool    *pgxpool.Pool
	Servers []Server
	// Tools says which tools return texts of strangers. A tool that is not in it
	// counts as one that does.
	Tools map[string]definition.Tool
	// MaxArguments is how many bytes the arguments of one call may have, from
	// ParseMaxArguments. 0 stands for the default.
	MaxArguments int
}

// caller is a step of a run, from its token.
type caller struct {
	Run, Step uuid.UUID
	Tools     []string // the allowlist, as server/tool
}

// refusal is an answer to the agent. Its text goes into tool_calls too.
type refusal struct {
	reason string
	spent  bool // a limit is reached
}

func (r refusal) Error() string { return r.reason }

func refuse(format string, args ...any) error { return refusal{reason: fmt.Sprintf(format, args...)} }

// active returns what the run of the caller may be about, and refuses a run or a
// step that does not work now: its token can outlive it.
func active(ctx context.Context, q *db.Queries, c caller) (scope, error) {
	row, err := q.GetRunForTools(ctx, db.GetRunForToolsParams{StepID: pg.UUID(c.Step), RunID: pg.UUID(c.Run)})
	if errors.Is(err, pgx.ErrNoRows) {
		return scope{}, errUnknownRun
	}
	if err != nil {
		return scope{}, err
	}
	s := scope{Run: c.Run, RepositoryID: row.RepositoryID.Bytes, Repositories: []string{row.StagingName}}
	if row.ProductName != "" {
		s.Repositories = append(s.Repositories, row.ProductName)
	}
	if !row.Active {
		return s, refuse("the run or its step has ended")
	}
	return s, nil
}

var errUnknownRun = refusal{reason: "the run does not exist"}

// begin decides about a call of a tool, and records it before it is passed on.
// An error that is a refusal is recorded too, unless the run is unknown.
func (g *Gateway) begin(ctx context.Context, c caller, server, tool string, arguments json.RawMessage) (id uuid.UUID, s scope, err error) {
	ctx, end := tracing.Step(ctx, c.Run, c.Step, "tool call "+printable(server+"/"+tool))
	defer func() { end(err) }()
	if len(arguments) == 0 || string(arguments) == "null" {
		arguments = json.RawMessage("{}")
	}
	var refused error
	err = pgx.BeginFunc(ctx, g.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := q.LockRunForToolCall(ctx, pg.UUID(c.Run)); err != nil {
			return err
		}
		if s, refused = active(ctx, q, c); refused != nil && (errors.Is(refused, errUnknownRun) || !errors.As(refused, &refusal{})) {
			return refused
		}
		params := db.CreateToolCallParams{
			StepID: pg.UUID(c.Step), Server: printable(server), Tool: printable(tool), Status: "pending",
			ArgumentBytes: int64(len(arguments)), TraceID: hex.EncodeToString(c.Run[:]),
		}
		calls, err := q.CountToolCalls(ctx, pg.UUID(c.Run))
		if err != nil {
			return err
		}
		if refused == nil {
			params.DefinitionID, refused = g.allowed(ctx, q, c, server, tool, calls)
			if refused != nil && !errors.As(refused, &refusal{}) {
				return refused
			}
		}
		most := cmp.Or(g.MaxArguments, defaultArguments)
		wrong := checkArguments(arguments, s, most)
		if refused == nil && wrong != nil {
			refused = refusal{reason: wrong.Error()}
		}
		// Past the limit of calls every one is refused, and an agent can go on
		// asking. Then only the size is kept, so that a run cannot fill the disk.
		if len(arguments) <= most && calls < maxCalls {
			params.Arguments = keep(arguments)
		}
		if refused != nil {
			params.Status, params.Reason = "refused", pgText(refused.Error())
		}
		row, err := q.CreateToolCall(ctx, params)
		id = row.Bytes
		return err
	})
	if err != nil {
		return uuid.Nil, s, err
	}
	return id, s, refused
}

// allowed returns the approved definition of a tool, or why the run cannot use it.
func (g *Gateway) allowed(ctx context.Context, q *db.Queries, c caller, server, tool string, calls int64) (pgtype.UUID, error) {
	none := pgtype.UUID{}
	if !slices.Contains(c.Tools, server+"/"+tool) {
		return none, refuse("the definition of this agent does not allow the tool")
	}
	if !slices.ContainsFunc(g.Servers, func(s Server) bool { return s.Name == server }) {
		return none, refuse("there is no such tool")
	}
	row, err := q.GetTool(ctx, db.GetToolParams{Server: server, Tool: tool})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return none, refuse("there is no such tool")
	case err != nil:
		return none, err
	case !row.ApprovedID.Valid:
		return none, refuse("nobody has approved the tool")
	case row.OfferedID != row.ApprovedID:
		return none, refuse("the tool has changed since a person approved it")
	}
	if calls >= maxCalls {
		return row.ApprovedID, refusal{reason: fmt.Sprintf("the run has made %d calls of tools, which is its limit", calls), spent: true}
	}
	return row.ApprovedID, nil
}

// keep returns the arguments as they are stored: without secrets, which can make
// them a little longer, and nothing if they are not valid.
func keep(arguments json.RawMessage) []byte {
	var v any
	if decode(arguments, &v) != nil || hasNUL(v) {
		return nil
	}
	redacted, err := redact.JSON(arguments, nil)
	if err != nil {
		return nil
	}
	return redacted
}

// trusted says that no stranger can have written what the tool returns.
func (g *Gateway) trusted(server, tool string) bool {
	about, known := g.Tools[server+"/"+tool]
	return known && !about.UntrustedContent
}

// finish records the result of a call and returns what the agent gets.
func (g *Gateway) finish(ctx context.Context, c caller, id uuid.UUID, server string, result json.RawMessage) (out json.RawMessage, err error) {
	ctx, end := tracing.Step(ctx, c.Run, c.Step, "tool result "+printable(server))
	defer func() { end(err) }()
	err = pgx.BeginFunc(ctx, g.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		called, err := q.GetToolCall(ctx, db.GetToolCallParams{ID: pg.UUID(id), StepID: pg.UUID(c.Step)})
		if errors.Is(err, pgx.ErrNoRows) || err == nil && called.Server != server {
			return refuse("the result belongs to no call of this run")
		}
		if err != nil {
			return err
		}
		checked, err := checkResult(result, g.trusted(server, called.Tool))
		if err != nil {
			return err
		}
		out = checked.Result
		if slices.Contains(checked.Flags, flagCut) {
			log.Printf("run %s: the result of %s/%s, call %s, has %d bytes, and the agent got only its beginning", c.Run, server, called.Tool, id, len(result))
		}
		if suspicious := slices.DeleteFunc(slices.Clone(checked.Flags), func(f string) bool { return f == flagCut }); len(suspicious) > 0 {
			log.Printf("run %s: the result of %s/%s, call %s, looks suspicious: %s", c.Run, server, called.Tool, id, strings.Join(suspicious, ", "))
		}
		return q.FinishToolCall(ctx, db.FinishToolCallParams{
			ID: pg.UUID(id), Status: checked.Status, Reason: pg.Text(checked.Withheld),
			ResultBytes: pgtype.Int8{Int64: int64(len(result)), Valid: true}, Flags: checked.Flags,
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// list returns the tools that an agent sees: those of its allowlist that are
// exactly as approved. names has server_tool, as agentgateway writes them.
func (g *Gateway) list(ctx context.Context, c caller, offered []json.RawMessage) ([]json.RawMessage, error) {
	servers := make([]string, len(g.Servers))
	for i, s := range g.Servers {
		servers[i] = s.Name
	}
	rows, err := db.New(g.Pool).ListApprovedTools(ctx, servers)
	if err != nil {
		return nil, err
	}
	approved := map[string]string{}
	for _, r := range rows {
		approved[r.Server+"/"+r.Tool] = r.Sha256
	}
	seen := []json.RawMessage{}
	for _, data := range offered {
		var named struct{ Name string }
		if err := json.Unmarshal(data, &named); err != nil {
			return nil, err
		}
		// The name of a server has no underscore (ParseServers).
		server, name, _ := strings.Cut(named.Name, "_")
		if !slices.Contains(c.Tools, server+"/"+name) || !slices.Contains(servers, server) {
			continue
		}
		t, err := readTool(data, name)
		if err != nil {
			log.Printf("%s: %v", server, err)
			continue
		}
		if approved[server+"/"+name] != t.SHA256 {
			// Faster than the next look at the server, so that a call that
			// follows is refused too.
			if err := g.offer(ctx, server, []tool{t}); err != nil {
				return nil, err
			}
			continue
		}
		var shown map[string]any
		if err := decode(t.JSON, &shown); err != nil {
			return nil, err
		}
		shown["name"] = named.Name
		if !g.trusted(server, name) {
			// checkResult removes the structured content. A client that knows the
			// schema would refuse a result without it. The approved hash is above.
			delete(shown, "outputSchema")
		}
		one, err := encode(shown)
		if err != nil {
			return nil, err
		}
		seen = append(seen, one)
	}
	return seen, nil
}

// printable fits the columns; an agent chose the text. Unlike pg.Clean it keeps
// a ? for everything that it replaces, so that a changed name is seen.
func printable(s string) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, "?"), "\x00", "?")
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200])
	}
	return s
}

func pgText(s string) pgtype.Text { return pgtype.Text{String: printable(s), Valid: true} }

// limited is the time for an answer to agentgateway, which waits 10 seconds.
func limited(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, 8*time.Second)
}

func (g *Gateway) queries() *db.Queries { return db.New(g.Pool) }
