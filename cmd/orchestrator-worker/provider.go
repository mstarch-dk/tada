package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"tada/internal/environment"
	"tada/internal/pipeline"
	"tada/internal/sandbox"
	"tada/internal/sandbox/docker"
	"tada/internal/sandbox/kubernetes"
)

// place is where this worker runs agents and gates.
type place struct {
	provider sandbox.Provider
	// ports are those of the services in a sandbox.
	ports map[string]int
	// snapshots are where the provider can start them.
	snapshots pipeline.Snapshots
}

// newPlace makes the provider that SANDBOX_PROVIDER names: docker, which is the
// default, or kubernetes. Without SANDBOX_NAMESPACE there are no sandboxes, and
// it returns nil.
func newPlace(ctx context.Context, getenv func(string) string) (*place, error) {
	if getenv("SANDBOX_NAMESPACE") == "" {
		return nil, nil //nolint:nilnil // none is not an error
	}
	p := &place{ports: map[string]int{}}
	var connect func() (sandbox.Provider, error)
	switch kind := getenv("SANDBOX_PROVIDER"); kind {
	case "", "docker":
		config, _, err := docker.FromEnv(getenv)
		if err != nil {
			return nil, err
		}
		for name, service := range config.Services {
			p.ports[name] = service.Port
		}
		p.snapshots = environment.Images{Host: config.Host}
		connect = func() (sandbox.Provider, error) { return docker.New(ctx, config) }
	case "kubernetes":
		config, err := kubernetes.FromEnv(getenv)
		if err != nil {
			return nil, err
		}
		for name, service := range config.Services {
			p.ports[name] = service.Port
		}
		registry := environment.Registry{
			URL: getenv("SNAPSHOT_REGISTRY"), Repository: getenv("SNAPSHOT_REPOSITORY"), LoginFile: getenv("SNAPSHOT_LOGIN_FILE"),
		}
		if registry.LoginFile == "" {
			return nil, errors.New("SNAPSHOT_LOGIN_FILE is not set: the registry of snapshots must not be open to everybody")
		}
		if err := registry.Check(); err != nil {
			return nil, err
		}
		p.snapshots = registry
		connect = func() (sandbox.Provider, error) { return kubernetes.New(ctx, config) }
	default:
		return nil, fmt.Errorf("SANDBOX_PROVIDER %q: want docker or kubernetes", kind)
	}
	for _, name := range []string{"model-gateway", "forgejo"} {
		if _, ok := p.ports[name]; !ok {
			return nil, fmt.Errorf("SANDBOX_SERVICES has no %s", name)
		}
	}
	for attempt := 0; ; attempt++ { // docker-proxy, or the network of a new pod, can be later
		provider, err := connect()
		if err == nil {
			p.provider = provider
			break
		}
		if attempt == 30 {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(2 * time.Second):
		}
	}
	log.Printf("sandboxes with the runtime %s in the namespace %s", getenv("SANDBOX_RUNTIME"), getenv("SANDBOX_NAMESPACE"))
	return p, nil
}
