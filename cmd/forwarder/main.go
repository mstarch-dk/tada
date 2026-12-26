// Command forwarder is the only way out of a sandbox: it passes connections
// from fixed ports to fixed addresses (ADR-0005). The Docker provider starts
// one for each run.
//
//	forwarder -lifetime 2h 8080=10.0.0.2:8080 3000=10.0.0.2:3000
//
// With -kernel it only prints the version of the kernel that it sees, which
// shows whether a runtime is gVisor.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"strings"
	"time"

	"tada/internal/forwarder"
)

// connections per service, at the same time
const connections = 100

func main() {
	kernel := flag.Bool("kernel", false, "print the version of the kernel and exit")
	lifetime := flag.Duration("lifetime", 0, "end after this time, also when nobody removes the sandbox")
	flag.Parse()
	if err := run(*kernel, *lifetime, flag.Args()); err != nil {
		log.Fatal(err)
	}
}

func run(kernel bool, lifetime time.Duration, routes []string) error {
	if kernel {
		version, err := os.ReadFile("/proc/version")
		fmt.Print(string(version))
		return err
	}
	if lifetime <= 0 || len(routes) == 0 {
		return fmt.Errorf("usage: forwarder -lifetime <duration> <port>=<host>:<port>, with one or more services")
	}
	failed := make(chan error, len(routes))
	for _, route := range routes {
		port, target, _ := strings.Cut(route, "=")
		if _, _, err := net.SplitHostPort(target); err != nil {
			return fmt.Errorf("%q: %w", route, err)
		}
		listener, err := net.Listen("tcp", ":"+port) //nolint:gosec,noctx // the sandboxes reach it on a network of their own
		if err != nil {
			return err
		}
		go func() { failed <- forwarder.Serve(listener, target, connections) }()
	}
	select {
	case err := <-failed:
		return err
	case <-time.After(lifetime):
		return nil
	}
}
