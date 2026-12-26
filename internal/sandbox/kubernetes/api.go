package kubernetes

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"

	"tada/internal/sandbox"
)

// api is the small part of the Kubernetes API that the provider needs. The
// worker holds credentials, so it does without client-go and its many modules
// (threat T16).
type api struct {
	url, namespace, tokenFile string
	client                    *http.Client
}

func newAPI(config Config) (*api, error) {
	pem, err := os.ReadFile(config.CAFile)
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("%s has no certificate", config.CAFile)
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil // it would see the token
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	// WebSockets need HTTP/1.1.
	transport.ForceAttemptHTTP2 = false
	transport.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
	return &api{
		url: strings.TrimSuffix(config.URL, "/"), namespace: config.Namespace, tokenFile: config.TokenFile,
		client: &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

// header with the token, which Kubernetes replaces in the file every hour.
func (a *api) header() (http.Header, error) {
	token, err := os.ReadFile(a.tokenFile)
	if err != nil {
		return nil, err
	}
	return http.Header{"Authorization": {"Bearer " + strings.TrimSpace(string(token))}}, nil
}

// status is what the API answers instead of an object, and at the end of exec.
type status struct {
	Status, Message, Reason string
	Code                    int
	Details                 struct {
		Causes []struct{ Reason, Message string }
	}
}

func (s *status) Error() string {
	return fmt.Sprintf("kubernetes: %s (%d %s)", s.Message, s.Code, s.Reason)
}

// is tells whether the API refused with this code.
func is(err error, code int) bool {
	var s *status
	return errors.As(err, &s) && s.Code == code
}

// failure reads the answer to a request that failed.
func failure(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	s := &status{}
	if json.Unmarshal(body, s) != nil || s.Message == "" {
		s.Message = strings.TrimSpace(string(body[:min(len(body), 500)]))
	}
	s.Code = resp.StatusCode
	return s
}

// pods sends a request about the pods of the namespace. What can be repeated is
// tried again after a short failure of the API.
func (a *api) pods(ctx context.Context, method, path string, body, answer any) error {
	var data []byte
	if body != nil {
		var err error
		if data, err = json.Marshal(body); err != nil {
			return err
		}
	}
	for attempt := 0; ; attempt++ {
		err := a.once(ctx, method, path, data, answer)
		var s *status
		known := errors.As(err, &s) && s.Code < 500 && s.Code != http.StatusTooManyRequests
		if err == nil || known || method == http.MethodPost || attempt == 3 || ctx.Err() != nil {
			return err
		}
		if err := wait(ctx, time.Duration(attempt+1)*300*time.Millisecond); err != nil {
			return err
		}
	}
}

func (a *api) once(ctx context.Context, method, path string, body []byte, answer any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, a.url+"/api/v1/namespaces/"+a.namespace+"/pods"+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	if req.Header, err = a.header(); err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		return failure(resp)
	}
	if answer == nil {
		_, err = io.Copy(io.Discard, resp.Body)
		return err
	}
	return json.NewDecoder(resp.Body).Decode(answer)
}

// Channels of the protocol v5.channel.k8s.io: the first byte of each message.
const (
	stdin       = 0
	stdout      = 1
	stderr      = 2
	result      = 3
	endOfStream = 255
)

// errConnection means that the connection of exec did not start or broke off,
// so nothing is known about the command.
var errConnection = errors.New("the connection to the container failed")

// exec runs a command in a container and waits for its end.
func (a *api) exec(ctx context.Context, pod, container string, command sandbox.Command) (int, error) {
	query := url.Values{"container": {container}, "command": command.Args, "stdout": {"true"}, "stderr": {"true"}}
	if command.Stdin != nil {
		query.Set("stdin", "true")
	}
	header, err := a.header()
	if err != nil {
		return 0, err
	}
	conn, resp, err := websocket.Dial(ctx, a.url+"/api/v1/namespaces/"+a.namespace+"/pods/"+pod+"/exec?"+query.Encode(), &websocket.DialOptions{
		HTTPClient: a.client, HTTPHeader: header, Subprotocols: []string{"v5.channel.k8s.io"},
	})
	if err != nil {
		if resp != nil && resp.Body != nil {
			err = failure(resp)
		}
		return 0, fmt.Errorf("%w: %w", errConnection, err)
	}
	defer func() { _ = conn.CloseNow() }()
	if conn.Subprotocol() == "" {
		return 0, errors.New("the Kubernetes API does not know the protocol v5.channel.k8s.io")
	}
	conn.SetReadLimit(-1) // a message goes to the writers in small parts

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	if command.Stdin != nil {
		go func() {
			if err := send(ctx, conn, command.Stdin); err != nil {
				cancel(err)
			}
		}()
	}
	var last *status
	for {
		_, message, err := conn.Reader(ctx)
		if err != nil {
			// The API closes the connection after all output, and only then is
			// the result complete.
			if last != nil {
				return exitCode(last)
			}
			return 0, fmt.Errorf("%w: %w", errConnection, cmp.Or(context.Cause(ctx), err))
		}
		channel := []byte{0}
		if _, err := io.ReadFull(message, channel); err != nil {
			continue // an empty message says nothing
		}
		switch channel[0] {
		case stdout, stderr:
			writer := command.Stdout
			if channel[0] == stderr {
				writer = command.Stderr
			}
			if writer == nil {
				writer = io.Discard
			}
			if _, err := io.Copy(writer, message); err != nil {
				return 0, fmt.Errorf("output: %w", err)
			}
		case result:
			data, err := io.ReadAll(io.LimitReader(message, 1<<20))
			if err != nil {
				return 0, fmt.Errorf("%w: %w", errConnection, err)
			}
			last = &status{}
			if err := json.Unmarshal(data, last); err != nil {
				return 0, fmt.Errorf("the result of exec: %w", err)
			}
		default:
			if _, err := io.Copy(io.Discard, message); err != nil {
				return 0, fmt.Errorf("%w: %w", errConnection, err)
			}
		}
	}
}

// send passes the input on. An error of the connection is left to the reader
// of it, which knows whether the command had already ended.
func send(ctx context.Context, conn *websocket.Conn, input io.Reader) error {
	buffer := make([]byte, 32<<10)
	buffer[0] = stdin
	for {
		n, err := input.Read(buffer[1:])
		if n > 0 && conn.Write(ctx, websocket.MessageBinary, buffer[:n+1]) != nil {
			return nil //nolint:nilerr // the reader reports it
		}
		if err == io.EOF {
			_ = conn.Write(ctx, websocket.MessageBinary, []byte{endOfStream, stdin})
			return nil
		}
		if err != nil {
			return fmt.Errorf("input: %w", err)
		}
	}
}

func exitCode(s *status) (int, error) {
	if s.Status == "Success" {
		return 0, nil
	}
	if s.Reason == "NonZeroExitCode" {
		for _, cause := range s.Details.Causes {
			if cause.Reason == "ExitCode" {
				return strconv.Atoi(cause.Message)
			}
		}
	}
	return 0, fmt.Errorf("%w: %w", errConnection, s)
}

func wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
