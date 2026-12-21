package dockerproxy

import (
	"encoding/json"
	"maps"
	"net"
	"regexp"
	"slices"
	"strings"
	"time"

	"tada/internal/sandbox"
	"tada/internal/sandbox/docker"
)

// The types here have every setting that can be used. Any other may be in a
// request only without a value, and is not passed on.

type container struct {
	Hostname                   string `json:",omitempty"`
	User                       string
	AttachStdout, AttachStderr bool
	Env, Cmd, Entrypoint       []string `json:",omitempty"`
	Healthcheck                *struct{ Test []string }
	Image                      string
	Labels                     map[string]string
	HostConfig                 hostConfig
	NetworkingConfig           struct{ EndpointsConfig map[string]struct{} }
}

type hostConfig struct {
	LogConfig struct {
		Type   string
		Config map[string]string
	}
	NetworkMode                             string
	RestartPolicy                           struct{ Name string }
	AutoRemove, ReadonlyRootfs              bool
	CapDrop, SecurityOpt                    []string
	Dns, DnsSearch, ExtraHosts              []string          `json:",omitempty"` //nolint:revive // the name in the API
	Tmpfs                                   map[string]string `json:",omitempty"`
	Runtime                                 string            `json:",omitempty"`
	Memory, MemorySwap, NanoCpus, PidsLimit int64
}

type network struct {
	Name, Driver    string
	EnableIPv6      bool
	Internal        bool
	Options, Labels map[string]string
}

type execConfig struct {
	AttachStdin, AttachStdout, AttachStderr bool
	Cmd                                     []string
}

// empty says whether a value is the same as none.
func empty(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case bool:
		return !v
	case string:
		return v == ""
	case float64:
		return v == 0
	case []any:
		return !slices.ContainsFunc(v, func(v any) bool { return !empty(v) })
	case map[string]any:
		for _, v := range v {
			if !empty(v) {
				return false
			}
		}
		return true
	}
	return false
}

type object = map[string]any

func decode(body []byte) (object, error) {
	var all object
	if err := json.Unmarshal(body, &all); err != nil || all == nil {
		return nil, refuse("the request is not a JSON object")
	}
	return all, nil
}

// part takes an object out of another one, where it may be missing.
func part(of object, name string) (object, error) {
	value, there := of[name]
	inner, ok := value.(object)
	if there && value != nil && !ok {
		return nil, refuse("%s is not an object", name)
	}
	if inner == nil {
		inner = object{}
	}
	return inner, nil
}

// only refuses every field that is not known, unless it is empty, and then
// drops it. The names are compared exactly, although the daemon would accept
// other cases.
func only(where string, fields object, known ...string) error {
	for name, value := range fields {
		if slices.Contains(known, name) {
			continue
		}
		if !empty(value) {
			return refuse("%s%s is not allowed", where, name)
		}
		delete(fields, name)
	}
	return nil
}

// into fills a type of this file with checked fields.
func into(fields object, out any) error {
	data, err := json.Marshal(fields)
	if err == nil {
		err = json.Unmarshal(data, out)
	}
	if err != nil {
		return refuse("%s", err)
	}
	return nil
}

func readContainer(body []byte) (container, error) {
	var c container
	all, err := decode(body)
	if err != nil {
		return c, err
	}
	host, err := part(all, "HostConfig")
	if err != nil {
		return c, err
	}
	// Not the same as none: an empty list shows what Docker hides in /proc.
	for _, name := range []string{"MaskedPaths", "ReadonlyPaths"} {
		if host[name] != nil {
			return c, refuse("HostConfig.%s is not allowed", name)
		}
	}
	if host["MemorySwappiness"] == -1.0 { // the default
		delete(host, "MemorySwappiness")
	}
	networking, err := part(all, "NetworkingConfig")
	if err != nil {
		return c, err
	}
	endpoints, err := part(networking, "EndpointsConfig")
	if err != nil {
		return c, err
	}
	for name, settings := range endpoints {
		if !empty(settings) {
			return c, refuse("settings for the network %s are not allowed", name)
		}
		endpoints[name] = object{}
	}
	all["HostConfig"], all["NetworkingConfig"], networking["EndpointsConfig"] = host, networking, endpoints
	if err := only("", all, "Hostname", "User", "AttachStdout", "AttachStderr", "Env", "Cmd", "Entrypoint", "Healthcheck", "Image", "Labels",
		"HostConfig", "NetworkingConfig"); err != nil {
		return c, err
	}
	if err := only("HostConfig.", host, "LogConfig", "NetworkMode", "RestartPolicy", "AutoRemove", "ReadonlyRootfs", "CapDrop", "SecurityOpt",
		"Dns", "DnsSearch", "ExtraHosts", "Tmpfs", "Runtime", "Memory", "MemorySwap", "NanoCpus", "PidsLimit"); err != nil {
		return c, err
	}
	if err := only("NetworkingConfig.", networking, "EndpointsConfig"); err != nil {
		return c, err
	}
	return c, into(all, &c)
}

var (
	normalUser = regexp.MustCompile(`^([1-9][0-9]{0,8}):([1-9][0-9]{0,8})$`)
	tmpfsPath  = regexp.MustCompile(`^(/[A-Za-z0-9._-]+)+$`)
	tmpfsSize  = regexp.MustCompile(`^size=[1-9][0-9]*$`)
)

func (p *Proxy) checkContainer(name string, body []byte) (container, error) {
	c, err := readContainer(body)
	if err != nil {
		return c, err
	}
	host := c.HostConfig
	id := c.Labels[docker.LabelID]
	prefix := strings.Join([]string{"tada", p.config.Namespace, id, ""}, ".")
	switch {
	case c.Labels[docker.LabelNamespace] != p.config.Namespace:
		return c, refuse("the container has no label for the namespace")
	case !slices.Equal(host.CapDrop, []string{"ALL"}):
		return c, refuse("the container must drop all capabilities")
	case !slices.Equal(host.SecurityOpt, []string{"no-new-privileges"}):
		return c, refuse("the security options must be no-new-privileges and nothing else")
	case !host.ReadonlyRootfs:
		return c, refuse("the root file system must be read-only")
	case !normalUser.MatchString(c.User):
		return c, refuse("the user must be a number and not root")
	case host.Memory <= 0 || host.MemorySwap != host.Memory || host.NanoCpus <= 0 || host.PidsLimit <= 0:
		return c, refuse("the container needs limits on memory without swap, CPU and processes")
	case host.RestartPolicy.Name != "no" && host.RestartPolicy.Name != "":
		return c, refuse("the container must not start again by itself")
	case host.LogConfig.Type != "local" || !maps.Equal(host.LogConfig.Config, map[string]string{"max-size": "1m", "max-file": "2"}):
		return c, refuse("the log needs its limit")
	case c.Healthcheck == nil || !slices.Equal(c.Healthcheck.Test, []string{"NONE"}):
		return c, refuse("a health check is not allowed")
	}
	for path, options := range host.Tmpfs {
		all := strings.Split(options, ",")
		if !tmpfsPath.MatchString(path) || !slices.Contains(all, "nosuid") || !slices.Contains(all, "nodev") || !slices.ContainsFunc(all, tmpfsSize.MatchString) {
			return c, refuse("a writable directory needs a size, nosuid and nodev")
		}
	}
	for _, entry := range host.ExtraHosts {
		host, address, _ := strings.Cut(entry, ":")
		if sandbox.CheckName(host) != nil || net.ParseIP(address) == nil {
			return c, refuse("the host name %q is not allowed", entry)
		}
	}

	networks := map[string]bool{host.NetworkMode: true}
	for network := range c.NetworkingConfig.EndpointsConfig {
		networks[network] = true
	}
	if id == "" {
		// The check whether the runtime is gVisor.
		if name != "" || len(networks) != 1 || !networks["none"] {
			return c, refuse("a container without the label for its sandbox must have no name and no network")
		}
		// It may start before the proof, so it must be nothing else.
		if c.Image != p.config.Image || !slices.Equal(c.Entrypoint, []string{"forwarder"}) || !slices.Equal(c.Cmd, []string{"-kernel"}) ||
			len(c.Env) > 0 || len(host.Tmpfs) > 0 {
			return c, refuse("a container without the label for its sandbox may only show its kernel")
		}
		return c, p.checkRuntime(c)
	}
	if sandbox.CheckID(id) != nil || !strings.HasPrefix(name, prefix) {
		return c, refuse("the name of the container does not fit its labels")
	}
	if !networks[prefix+"net"] {
		return c, refuse("the container must be in the network of its sandbox")
	}
	delete(networks, prefix+"net")
	if networks[p.config.Network] {
		delete(networks, p.config.Network)
		if err := p.checkForwarder(c); err != nil {
			return c, err
		}
	} else if err := p.checkRuntime(c); err != nil {
		return c, err
	}
	for other := range networks {
		return c, refuse("the network %s is not allowed", other)
	}
	return c, nil
}

func (p *Proxy) checkRuntime(c container) error {
	if c.HostConfig.Runtime != p.config.Runtime {
		return refuse("the runtime must be %s", p.config.Runtime)
	}
	return nil
}

// checkForwarder: only tada's own program gets a way out, to the configured
// services.
func (p *Proxy) checkForwarder(c container) error {
	bad := refuse("only the forwarder may be in the network %s, with the configured services", p.config.Network)
	if c.Image != p.config.Image || !slices.Equal(c.Entrypoint, []string{"forwarder"}) || len(c.Env) > 0 || len(c.HostConfig.Tmpfs) > 0 ||
		c.HostConfig.Runtime != "" || len(c.Cmd) < 3 || c.Cmd[0] != "-lifetime" {
		return bad
	}
	if _, err := time.ParseDuration(c.Cmd[1]); err != nil {
		return bad
	}
	for _, target := range c.Cmd[2:] {
		if !slices.Contains(p.targets, target) {
			return bad
		}
	}
	return nil
}

func (p *Proxy) checkNetwork(body []byte) (network, error) {
	var n network
	all, err := decode(body)
	if err != nil {
		return n, err
	}
	ipam, err := part(all, "IPAM")
	if err != nil {
		return n, err
	}
	if ipam["Driver"] == "default" {
		delete(ipam, "Driver")
	}
	if err := only("", all, "Name", "Driver", "EnableIPv6", "Internal", "Options", "Labels"); err != nil {
		return n, err
	}
	if err := into(all, &n); err != nil {
		return n, err
	}
	id := n.Labels[docker.LabelID]
	switch {
	case n.Labels[docker.LabelNamespace] != p.config.Namespace || sandbox.CheckID(id) != nil,
		n.Name != strings.Join([]string{"tada", p.config.Namespace, id, "net"}, "."):
		return n, refuse("the name of the network does not fit its labels")
	case n.Driver != "bridge" || !n.Internal || n.EnableIPv6 || !maps.Equal(n.Options, map[string]string{
		"com.docker.network.bridge.gateway_mode_ipv4": "isolated",
		"com.docker.network.bridge.gateway_mode_ipv6": "isolated",
	}):
		return n, refuse("the network must be internal and isolated")
	}
	return n, nil
}

func checkExec(body []byte) (execConfig, error) {
	var e execConfig
	all, err := decode(body)
	if err != nil {
		return e, err
	}
	if err := only("", all, "AttachStdin", "AttachStdout", "AttachStderr", "Cmd"); err != nil {
		return e, err
	}
	return e, into(all, &e)
}
