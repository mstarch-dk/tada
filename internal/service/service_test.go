package service

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// start serves with a handler that waits for release, and returns when a request
// is under way. stop tells the service to stop.
func start(t *testing.T, grace time.Duration) (stop context.CancelFunc, release chan struct{}, answer chan string, served chan error) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	release, answer, served = make(chan struct{}), make(chan string, 1), make(chan error, 1)
	begun := make(chan struct{})
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(begun)
		<-release
		_, _ = io.WriteString(w, "done")
	})}
	go func() { served <- serve(ctx, server, listener, grace) }()
	go func() {
		resp, err := http.Get("http://" + listener.Addr().String())
		if err != nil {
			answer <- err.Error()
			return
		}
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(resp.Body)
		answer <- string(body)
	}()
	<-begun
	return stop, release, answer, served
}

// TestServeWaits: a request that is under way gets its answer, and only then
// does the service end.
func TestServeWaits(t *testing.T) {
	stop, release, answer, served := start(t, time.Minute)
	stop()
	select {
	case err := <-served:
		t.Fatalf("it ended before the request had its answer: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	require.Equal(t, "done", <-answer)
	require.NoError(t, <-served)
}

// TestServeGivesUp: a request that never ends does not keep the service.
func TestServeGivesUp(t *testing.T) {
	stop, release, _, served := start(t, 50*time.Millisecond)
	defer close(release)
	stop()
	select {
	case err := <-served:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("it still waits")
	}
}

func TestServeAddressInUse(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()
	require.ErrorContains(t, Serve(t.Context(), &http.Server{Addr: listener.Addr().String(), ReadHeaderTimeout: time.Second}, time.Second), "in use")
}

func TestEnv(t *testing.T) {
	t.Setenv("TADA_TEST_A", "a")
	t.Setenv("TADA_TEST_B", "")
	env, err := Env("TADA_TEST_A")
	require.NoError(t, err)
	require.Equal(t, map[string]string{"TADA_TEST_A": "a"}, env)
	_, err = Env("TADA_TEST_A", "TADA_TEST_B")
	require.EqualError(t, err, "TADA_TEST_B is not set")
}
