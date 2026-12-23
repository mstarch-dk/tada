package mcpgateway

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
)

const maxAnswer = 8 << 20 // bytes, of one answer of an MCP server, and of one message of agentgateway

// Server is an MCP server behind agentgateway.
type Server struct {
	Name, URL string
	KeyFile   string // what the server wants to see from tada; can be empty
}

// Watch looks at the definitions of all servers now and then every interval,
// until ctx ends. A change blocks the tool at the latest after that time.
func (g *Gateway) Watch(ctx context.Context, interval time.Duration) {
	last := map[string]string{} // the error of each server, to log it once
	for {
		for _, s := range g.Servers {
			text := ""
			if err := g.look(ctx, s); err != nil {
				text = err.Error()
			}
			if text != last[s.Name] && ctx.Err() == nil {
				if text == "" {
					log.Printf("the MCP server %s answers again", s.Name)
				} else {
					log.Printf("the MCP server %s: %s", s.Name, text)
				}
				last[s.Name] = text
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// look reads the tools that a server offers. While it cannot be read, everything
// stays as it is: calls do not reach it either.
func (g *Gateway) look(ctx context.Context, s Server) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	raw, err := readTools(ctx, s)
	if err != nil {
		return err
	}
	tools, names, wrong := []tool{}, []string{}, []error{}
	seen := map[string]bool{}
	for _, data := range raw {
		t, err := readTool(data, "")
		if err == nil && seen[t.Name] {
			err = fmt.Errorf("it has two tools with the name %s", t.Name)
		}
		if err != nil {
			wrong = append(wrong, err) // so the tool counts as not offered
			continue
		}
		seen[t.Name] = true
		tools, names = append(tools, t), append(names, t.Name)
	}
	if err := g.offer(ctx, s.Name, tools); err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, g.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		gone, err := q.WithdrawTools(ctx, db.WithdrawToolsParams{Server: s.Name, Offered: names})
		if err != nil {
			return err
		}
		for _, name := range gone {
			log.Printf("the MCP server %s has no tool %s any more", s.Name, name)
			if err := writeEvent(ctx, q, "tool.withdrawn", "mcp-gateway", pgtype.UUID{}, map[string]any{"server": s.Name, "tool": name}); err != nil {
				return err
			}
		}
		return nil
	})
	return errors.Join(append(wrong, err)...)
}

// offer notes what a server offers now. A change of an approved tool blocks it.
func (g *Gateway) offer(ctx context.Context, server string, tools []tool) error {
	return pgx.BeginFunc(ctx, g.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		for _, t := range tools {
			if err := q.AddToolDefinition(ctx, db.AddToolDefinitionParams{Server: server, Tool: t.Name, Sha256: t.SHA256, Definition: t.JSON}); err != nil {
				return err
			}
			row, err := q.OfferTool(ctx, db.OfferToolParams{Server: server, Tool: t.Name, Sha256: t.SHA256})
			if errors.Is(err, pgx.ErrNoRows) {
				continue // as before
			}
			if err != nil {
				return err
			}
			event := "tool.offered"
			if row.WasApproved && !row.Usable {
				event = "tool.changed"
			}
			log.Printf("%s: %s/%s, sha256 %s", event, server, t.Name, t.SHA256)
			about := map[string]any{"server": server, "tool": t.Name, "sha256": t.SHA256, "usable": row.Usable}
			if err := writeEvent(ctx, q, event, "mcp-gateway", pgtype.UUID{}, about); err != nil {
				return err
			}
		}
		return nil
	})
}

func writeEvent(ctx context.Context, q *db.Queries, event, service string, person pgtype.UUID, about map[string]any) error {
	data, err := json.Marshal(about)
	if err != nil {
		return err
	}
	return q.WriteEvent(ctx, db.WriteEventParams{Type: event, Service: service, PersonID: person, Data: data})
}

// readTools asks a server for all its tools.
func readTools(ctx context.Context, s Server) ([]json.RawMessage, error) {
	c := client{server: s}
	hello := map[string]any{
		"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
		"clientInfo": map[string]string{"name": "tada", "version": "1"},
	}
	if _, err := c.ask(ctx, "initialize", hello); err != nil {
		return nil, err
	}
	if err := c.send(ctx, map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}, nil); err != nil {
		return nil, err
	}
	tools, params := []json.RawMessage{}, map[string]any{}
	for range maxTools { // pages
		answer, err := c.ask(ctx, "tools/list", params)
		if err != nil {
			return nil, err
		}
		var page struct {
			Tools      []json.RawMessage
			NextCursor string
		}
		if err := json.Unmarshal(answer, &page); err != nil {
			return nil, err
		}
		if tools = append(tools, page.Tools...); len(tools) > maxTools {
			break
		}
		if page.NextCursor == "" {
			return tools, nil
		}
		params["cursor"] = page.NextCursor
	}
	return nil, fmt.Errorf("it has more than %d tools", maxTools)
}

// client is as much of an MCP client as readTools needs.
type client struct {
	server  Server
	session string
	id      int
}

var httpClient = &http.Client{
	// The key goes to the address in the configuration and nowhere else.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (c *client) ask(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.id++
	var result json.RawMessage
	err := c.send(ctx, map[string]any{"jsonrpc": "2.0", "id": c.id, "method": method, "params": params}, func(message []byte) (bool, error) {
		var m struct {
			ID     json.RawMessage
			Result json.RawMessage
			Error  *struct{ Message string }
		}
		if err := json.Unmarshal(message, &m); err != nil {
			return false, err
		}
		if string(m.ID) != fmt.Sprint(c.id) || m.Result == nil && m.Error == nil {
			return false, nil // such as a notification
		}
		if m.Error != nil {
			return false, fmt.Errorf("%s: %.200q", method, m.Error.Message)
		}
		result = m.Result
		return true, nil
	})
	if err == nil && result == nil {
		err = fmt.Errorf("%s: no answer", method)
	}
	return result, err
}

// send posts a message, and calls read for each message in the answer until it
// says that it has what it needs.
func (c *client) send(ctx context.Context, message any, read func([]byte) (bool, error)) error {
	body, err := encode(message)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.server.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if c.session != "" {
		req.Header.Set("Mcp-Session-Id", c.session)
	}
	if c.id > 1 || read == nil {
		req.Header.Set("MCP-Protocol-Version", "2025-06-18")
	}
	if c.server.KeyFile != "" {
		key, err := os.ReadFile(c.server.KeyFile)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(key)))
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	if id := resp.Header.Get("Mcp-Session-Id"); id != "" {
		c.session = id
	}
	if read == nil {
		return nil
	}
	limited := io.LimitReader(resp.Body, maxAnswer)
	if kind, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); kind != "text/event-stream" {
		data, err := io.ReadAll(limited)
		if err != nil {
			return err
		}
		_, err = read(data)
		return err
	}
	lines := bufio.NewScanner(limited)
	lines.Buffer(nil, maxAnswer)
	var data []byte
	for lines.Scan() {
		if part, ok := bytes.CutPrefix(lines.Bytes(), []byte("data:")); ok {
			data = append(append(data, part...), '\n')
			continue
		}
		if len(lines.Bytes()) == 0 && len(bytes.TrimSpace(data)) > 0 {
			if done, err := read(data); done || err != nil {
				return err
			}
		}
		if len(lines.Bytes()) == 0 {
			data = nil
		}
	}
	return lines.Err()
}
