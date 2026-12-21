// Package protection compares the rules on the two git hosts with the list of
// protected paths, and sets them. The rules, not tada's own code, stop an agent
// (docs/adr/0016-protected-paths-and-dogfooding-rules.md). Somebody can lift one
// for a moment and forget it, so tada looks regularly.
package protection

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Difference is one thing on a host that is not as it must be.
type Difference struct {
	Host       string // forgejo or github
	Repository string
	What       string // for a person, without a value that changes by itself
}

func (d Difference) String() string { return d.Host + " " + d.Repository + ": " + d.What }

// host is an API with the paths and the errors that both hosts have in common.
type host struct {
	api   string // without a slash at the end
	token string // empty: without a login
}

var client = &http.Client{
	Timeout: 30 * time.Second,
	// A redirect would send the token to another address. A repository that was
	// renamed is something that a person must see.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type statusError struct {
	status int
	text   string
}

func (e *statusError) Error() string { return e.text }

func isNotFound(err error) bool {
	var e *statusError
	return errors.As(err, &e) && e.status == http.StatusNotFound
}

// call sends body as JSON, unless it is nil, and reads JSON into answer.
func (h host) call(ctx context.Context, method, path string, body, answer any) error {
	var content bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&content).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, h.api+path, &content)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "tada")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if h.token != "" {
		req.Header.Set("Authorization", "token "+h.token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	text, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return &statusError{resp.StatusCode, fmt.Sprintf("%s %s: status %d: %.300s", method, path, resp.StatusCode, text)}
	}
	if answer == nil {
		return nil
	}
	return json.Unmarshal(text, answer)
}

type object = map[string]any
