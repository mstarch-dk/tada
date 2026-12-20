package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"tada/internal/sandbox"
	"tada/internal/sandbox/docker"
	"tada/internal/sandbox/kubernetes"
)

// newProvider makes the provider that SANDBOX_PROVIDER names: docker, which is
// the default, or kubernetes. ports are those of the services in a sandbox.
// Without SANDBOX_NAMESPACE there are no sandboxes, and it returns nil.
func newProvider(ctx context.Context, getenv func(string) string) (p sandbox.Provider, ports map[string]int, err error) {
	if getenv("SANDBOX_NAMESPACE") == "" {
		return nil, nil, nil
	}
	ports = map[string]int{}
	var connect func() (sandbox.Provider, error)
	switch kind := getenv("SANDBOX_PROVIDER"); kind {
	case "", "docker":
		config, _, err := docker.FromEnv(getenv)
		if err != nil {
			return nil, nil, err
		}
		for name, service := range config.Services {
			ports[name] = service.Port
		}
		connect = func() (sandbox.Provider, error) { return docker.New(ctx, config) }
	case "kubernetes":
		config, err := kubernetes.FromEnv(getenv)
		if err != nil {
			return nil, nil, err
		}
		for name, service := range config.Services {
			ports[name] = service.Port
		}
		connect = func() (sandbox.Provider, error) { return kubernetes.New(ctx, config) }
	default:
		return nil, nil, fmt.Errorf("SANDBOX_PROVIDER %q: want docker or kubernetes", kind)
	}
	for attempt := 0; ; attempt++ { // docker-proxy, or the network of a new pod, can be later
		if p, err = connect(); err == nil {
			break
		}
		if attempt == 30 {
			return nil, nil, err
		}
		time.Sleep(2 * time.Second)
	}
	log.Printf("sandboxes with the runtime %s in the namespace %s", os.Getenv("SANDBOX_RUNTIME"), os.Getenv("SANDBOX_NAMESPACE"))
	return p, ports, nil
}
