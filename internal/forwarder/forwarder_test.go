package forwarder

import (
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func listen(t *testing.T) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	return listener
}

func dial(t *testing.T, addr net.Addr) *net.TCPConn {
	t.Helper()
	conn, err := net.Dial("tcp", addr.String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))
	return conn.(*net.TCPConn)
}

func TestServe(t *testing.T) {
	// The service answers only after the caller has finished sending.
	service := listen(t)
	go func() {
		for {
			conn, err := service.Accept()
			if err != nil {
				return
			}
			go func() {
				got, _ := io.ReadAll(conn)
				_, _ = conn.Write(append([]byte("got "), got...))
				_ = conn.Close()
			}()
		}
	}()
	listener := listen(t)
	done := make(chan error, 1)
	go func() { done <- Serve(listener, service.Addr().String(), 1) }()

	first := dial(t, listener.Addr())
	_, err := first.Write([]byte("hello"))
	require.NoError(t, err)

	// The only place is taken, so the next connection is closed.
	_, err = dial(t, listener.Addr()).Read(make([]byte, 1))
	require.Error(t, err)

	require.NoError(t, first.CloseWrite())
	answer, err := io.ReadAll(first)
	require.NoError(t, err)
	require.Equal(t, "got hello", string(answer))

	// And its place is free again.
	require.Eventually(t, func() bool {
		conn := dial(t, listener.Addr())
		_ = conn.CloseWrite()
		answer, _ := io.ReadAll(conn)
		return string(answer) == "got "
	}, 5*time.Second, 10*time.Millisecond)

	require.NoError(t, listener.Close())
	require.NoError(t, <-done)
}

func TestServiceThatDoesNotAnswer(t *testing.T) {
	closed := listen(t)
	require.NoError(t, closed.Close())
	listener := listen(t)
	go func() { _ = Serve(listener, closed.Addr().String(), 1) }()
	_, err := dial(t, listener.Addr()).Read(make([]byte, 1))
	require.Error(t, err)
}
