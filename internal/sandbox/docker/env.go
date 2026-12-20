package docker

import (
	"fmt"
	"strconv"
	"strings"
)

// FromEnv reads the configuration from variables, for the worker and for
// docker-proxy. Without SANDBOX_NAMESPACE there are no sandboxes, and ok is
// false. SANDBOX_SERVICES has the form name:port=host:port,...
func FromEnv(getenv func(string) string) (config Config, ok bool, err error) {
	config = Config{
		Host: getenv("SANDBOX_HOST"), Namespace: getenv("SANDBOX_NAMESPACE"), Runtime: getenv("SANDBOX_RUNTIME"),
		// Only a setting that is written out turns it off.
		RequireGVisor: getenv("SANDBOX_ALLOW_WITHOUT_GVISOR") != "true",
		Image:         getenv("SANDBOX_FORWARDER_IMAGE"), Network: getenv("SANDBOX_NETWORK"), Services: map[string]Service{},
	}
	if config.Namespace == "" {
		return Config{}, false, nil
	}
	for entry := range strings.SplitSeq(getenv("SANDBOX_SERVICES"), ",") {
		if entry = strings.TrimSpace(entry); entry == "" {
			continue
		}
		here, target, _ := strings.Cut(entry, "=")
		name, port, _ := strings.Cut(here, ":")
		number, err := strconv.Atoi(port)
		if err != nil || target == "" {
			return Config{}, false, fmt.Errorf("SANDBOX_SERVICES: %q is not name:port=host:port", entry)
		}
		config.Services[name] = Service{Port: number, Target: target}
	}
	return config, true, config.Check()
}
