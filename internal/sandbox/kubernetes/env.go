package kubernetes

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// Where Kubernetes puts the access of a pod to its API.
const account = "/var/run/secrets/kubernetes.io/serviceaccount/"

// FromEnv reads the configuration from variables, for the worker in a cluster.
// SANDBOX_SERVICES has the form name:port=host,...
func FromEnv(getenv func(string) string) (Config, error) {
	config := Config{
		CAFile: account + "ca.crt", TokenFile: account + "token",
		Namespace: getenv("SANDBOX_NAMESPACE"), RuntimeClass: getenv("SANDBOX_RUNTIME"),
		// Only a setting that is written out turns it off.
		RequireGVisor: getenv("SANDBOX_ALLOW_WITHOUT_GVISOR") != "true",
		Image:         getenv("SANDBOX_LAUNCHER_IMAGE"), PullSecret: getenv("SANDBOX_PULL_SECRET"), Services: map[string]Service{},
	}
	if host := getenv("KUBERNETES_SERVICE_HOST"); host != "" {
		config.URL = "https://" + net.JoinHostPort(host, getenv("KUBERNETES_SERVICE_PORT"))
	}
	for entry := range strings.SplitSeq(getenv("SANDBOX_SERVICES"), ",") {
		if entry = strings.TrimSpace(entry); entry == "" {
			continue
		}
		here, host, _ := strings.Cut(entry, "=")
		name, port, _ := strings.Cut(here, ":")
		number, err := strconv.Atoi(port)
		if err != nil || host == "" {
			return Config{}, fmt.Errorf("SANDBOX_SERVICES: %q is not name:port=host", entry)
		}
		config.Services[name] = Service{Port: number, Host: host}
	}
	return config, config.Check()
}
