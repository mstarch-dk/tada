// Package forwarder passes TCP connections to a fixed address. It is the only
// way out of a sandbox (ADR-0005), so it takes no destination from the caller,
// reads nothing of what it passes on and holds no credentials.
package forwarder

import (
	"errors"
	"io"
	"log"
	"net"
	"sync"
	"time"
)

// Serve passes every connection on the listener to the target, at most limit
// at the same time. More are closed at once, so that a sandbox cannot use up
// the connections of a service. It returns when the listener is closed.
func Serve(listener net.Listener, target string, limit int) error {
	slots := make(chan struct{}, limit)
	for {
		conn, err := listener.Accept()
		if errors.Is(err, net.ErrClosed) {
			return nil
		}
		if err != nil {
			// Such as too many open files; it passes when connections end.
			log.Printf("accept: %v", err)
			time.Sleep(100 * time.Millisecond)
			continue
		}
		select {
		case slots <- struct{}{}:
			go func() {
				defer func() { <-slots }()
				forward(conn.(*net.TCPConn), target)
			}()
		default:
			_ = conn.Close()
		}
	}
}

func forward(inside *net.TCPConn, target string) {
	defer func() { _ = inside.Close() }()
	conn, err := net.DialTimeout("tcp", target, 10*time.Second) //nolint:noctx // it has a time limit
	if err != nil {
		log.Printf("%s does not answer: %v", target, err)
		return
	}
	outside := conn.(*net.TCPConn)
	defer func() { _ = outside.Close() }()

	// One side can finish sending and still wait for the answer.
	var both sync.WaitGroup
	pass := func(to, from *net.TCPConn) {
		if _, err := io.Copy(to, from); err != nil {
			_ = from.Close()
		}
		_ = to.CloseWrite()
	}
	both.Go(func() { pass(outside, inside) })
	both.Go(func() { pass(inside, outside) })
	both.Wait()
}
