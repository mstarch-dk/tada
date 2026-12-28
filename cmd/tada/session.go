package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"connectrpc.com/connect"
)

// apiURL is the address of the server.
func apiURL() string {
	if address := os.Getenv("TADA_API"); address != "" {
		return strings.TrimRight(address, "/")
	}
	return "http://localhost:8080"
}

// sessionFile has the session token for each server, so that a token is only
// ever sent to the server that it came from.
func sessionFile() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "tada", "sessions.json"), err
}

func readSessions() (map[string]string, error) {
	path, err := sessionFile()
	if err != nil {
		return nil, err
	}
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	tokens := map[string]string{}
	if err := json.Unmarshal(content, &tokens); err != nil {
		return nil, fmt.Errorf("%s is damaged; delete it and log in again: %w", path, err)
	}
	return tokens, nil
}

// saveSession remembers the token for this server, or forgets it if it is empty.
func saveSession(token string) error {
	tokens, err := readSessions()
	if err != nil {
		return err
	}
	if tokens[apiURL()] = token; token == "" {
		delete(tokens, apiURL())
	}
	content, err := json.MarshalIndent(tokens, "", "  ")
	if err != nil {
		return err
	}
	path, err := sessionFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// A new file, because only a new one is sure to have these rights.
	temporary, err := os.CreateTemp(filepath.Dir(path), "sessions-*") // 0600
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temporary.Name()) }()
	_, err = temporary.Write(content)
	if err := errors.Join(err, temporary.Close()); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), path)
}

// connection returns what a client of an RPC service needs. The session of
// this server goes along with each request, and a person is asked about a secret
// in what they wrote. tada mcp does not use it: an assistant cannot confirm.
func connection() (*http.Client, string, connect.ClientOption, error) {
	tokens, err := readSessions()
	if err != nil {
		return nil, "", nil, err
	}
	return http.DefaultClient, apiURL(), connect.WithInterceptors(confirming{}, withSession(tokens[apiURL()])), nil
}

// withSession puts a session token on each request.
type withSession string

func (token withSession) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		token.add(req.Header())
		return next(ctx, req)
	}
}

func (token withSession) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return func(ctx context.Context, spec connect.Spec) connect.StreamingClientConn {
		conn := next(ctx, spec)
		token.add(conn.RequestHeader())
		return conn
	}
}

func (withSession) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}

func (token withSession) add(header http.Header) {
	if token != "" {
		header.Set("Authorization", "Bearer "+string(token))
	}
}
