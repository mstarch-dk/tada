// Command docker-proxy gives orchestrator-worker what it needs of a Docker
// daemon, and nothing that would give it the machine. See internal/dockerproxy.
package main

import (
	"cmp"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"tada/internal/dockerproxy"
	"tada/internal/sandbox/docker"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	config, ok, err := docker.FromEnv(os.Getenv)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("SANDBOX_NAMESPACE is not set")
	}
	proxy, err := dockerproxy.New(config, cmp.Or(os.Getenv("DOCKER_SOCKET"), "/var/run/docker.sock"))
	if err != nil {
		return err
	}
	if record := os.Getenv("DOCKER_PROXY_PROOF"); record != "" {
		proxy.Proof = dockerproxy.NewProof(record)
		log.Printf("sandboxes only with the proof in %s", record) //nolint:gosec // from whoever deploys tada
	}
	proxy.MemoryLog = os.Getenv("DOCKER_PROXY_MEMORY_LOG")
	path := cmp.Or(os.Getenv("DOCKER_PROXY_SOCKET"), "/run/docker-proxy/docker.sock")
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	listener, err := net.Listen("unix", path) //nolint:noctx // at the start, and it does not wait
	if err != nil {
		return err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return err
	}
	log.Printf("listening on %s for the namespace %s", path, config.Namespace) //nolint:gosec // from whoever deploys tada
	server := &http.Server{Handler: proxy, ReadHeaderTimeout: 10 * time.Second}
	return server.Serve(listener)
}
