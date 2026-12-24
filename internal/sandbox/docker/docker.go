// Package docker runs sandboxes as Docker containers, on this machine or over
// SSH on another one (ADR-0005). See ../README.md for how it isolates them.
//
// It uses the docker command, and for another machine also ssh, so both must
// be installed where it runs.
package docker

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"tada/internal/sandbox"
)

// Labels of every container and network.
const (
	LabelNamespace = "tada.sandbox.namespace"
	LabelID        = "tada.sandbox.id"
	labelExpires   = "tada.sandbox.expires" // seconds since 1970
	labelMemory    = "tada.sandbox.memory"  // of a network: bytes that the whole sandbox may use
)

// How docker-proxy tells that the server has not passed the proof of ADR-0005.
// The docker command gives only text.
const (
	// Unproven is in the answer to every request for a sandbox then.
	Unproven = "this server has not passed the proof since its last change"
	// AskProof is a name in a list of networks. No network has it, so a daemon
	// answers with nothing, and docker-proxy with Unproven if that is so.
	AskProof = "tada.proof"
	// AskMemory and the id of a container that ran out of memory are such a name
	// too. docker-proxy answers with OwnLimit or ServerFull if the server has
	// recorded it.
	AskMemory  = "tada.memory."
	OwnLimit   = "the container reached its own limit on memory"
	ServerFull = "the server had no memory left"
)

const (
	// kept is the memory of the server that sandboxes never get: for its
	// system, Docker and docker-proxy.
	kept = 1 << 30
	// waitForRoom is longer than a try of an agent (45 minutes), and with the
	// gates after it (25 minutes) shorter than the time after which a run
	// without a sign of life ends (90 minutes).
	waitForRoom = time.Hour
)

// Config is decided by tada and not by a run.
type Config struct {
	// Host is the Docker daemon, such as ssh://tada@10.0.0.3. Empty means that
	// of this machine. For SSH, the configuration of ssh decides about keys and
	// known hosts; connections that are kept open make every call faster.
	Host string
	// Namespace separates the sandboxes of environments that share a daemon.
	// List, and so Sweep, sees only those of its own.
	Namespace string
	// Runtime is the Docker runtime of every sandbox and sidecar, such as
	// runsc. There is no default and no fallback.
	Runtime string
	// RequireGVisor refuses a runtime that is not gVisor, whatever its name.
	RequireGVisor bool
	// Image has the command forwarder: the image of tada's services.
	Image string
	// Network is an existing Docker network from which the addresses in
	// Services can be reached. Only the forwarders join it, never a sandbox.
	Network string
	// Services are what a sandbox may reach, by the name that it uses.
	Services map[string]Service
}

// Service is a permitted way out of a sandbox.
type Service struct {
	Port   int    // in the sandbox; each service needs another one
	Target string // host:port, as the forwarder reaches it
}

// Provider implements sandbox.Provider.
type Provider struct {
	config   Config
	env      []string      // of the docker command
	capacity int64         // bytes of memory for all sandboxes together
	wait     time.Duration // for room
	poll     time.Duration

	making sync.Mutex // from the look for room to the network that takes it
}

var _ sandbox.Provider = (*Provider)(nil)

// New checks the configuration and the daemon. It fails if the runtime is
// missing, if gVisor is required and the runtime is something else, or if the
// daemon would ignore a limit.
func New(ctx context.Context, config Config) (*Provider, error) {
	if err := config.Check(); err != nil {
		return nil, fmt.Errorf("sandboxes with Docker: %w", err)
	}
	p := &Provider{config: config, wait: waitForRoom, poll: 5 * time.Second}
	// Not the whole environment: the credentials of the worker are none of
	// docker's business.
	for _, name := range []string{"PATH", "HOME", "SSH_AUTH_SOCK", "DOCKER_CONFIG", "DOCKER_HOST"} {
		if value := os.Getenv(name); value != "" && (name != "DOCKER_HOST" || config.Host == "") {
			p.env = append(p.env, name+"="+value)
		}
	}
	if config.Host != "" {
		p.env = append(p.env, "DOCKER_HOST="+config.Host)
	}

	out, err := p.docker(ctx, nil, "info", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}
	var info struct {
		Runtimes                                       map[string]any
		MemoryLimit, SwapLimit, CPUCfsQuota, PidsLimit bool
		MemTotal                                       int64
	}
	if err := json.Unmarshal([]byte(out), &info); err != nil {
		return nil, fmt.Errorf("docker info: %w", err)
	}
	if _, ok := info.Runtimes[config.Runtime]; !ok {
		return nil, fmt.Errorf("docker has no runtime %q", config.Runtime)
	}
	// Docker only warns about a limit that the kernel does not support.
	if !info.MemoryLimit || !info.SwapLimit || !info.CPUCfsQuota || !info.PidsLimit {
		return nil, errors.New("docker cannot limit memory, swap, CPU and processes on this machine")
	}
	if p.capacity = info.MemTotal - kept; p.capacity <= 0 {
		return nil, fmt.Errorf("the machine has %s of memory, and sandboxes leave %s to its system", gigabytes(info.MemTotal), gigabytes(kept))
	}
	if config.RequireGVisor {
		// The name of a runtime proves nothing, so ask its kernel.
		kernel, err := p.docker(ctx, nil, slices.Concat([]string{"run", "--rm", "--label", LabelNamespace + "=" + config.Namespace}, hardening, small, []string{
			"--runtime", config.Runtime, "--network", "none", "--entrypoint", "forwarder", config.Image, "-kernel",
		})...)
		if err != nil {
			return nil, err
		}
		if !strings.Contains(strings.ToLower(kernel), "gvisor") {
			return nil, fmt.Errorf("gVisor is required, but the runtime %q is not gVisor", config.Runtime)
		}
	}
	return p, nil
}

// Check says what is wrong with the configuration itself.
func (c Config) Check() error {
	if err := sandbox.CheckName(c.Namespace); err != nil {
		return fmt.Errorf("namespace: %w", err)
	}
	if c.Runtime == "" || c.Image == "" || c.Network == "" {
		return errors.New("runtime, image and network are required")
	}
	names := map[int]string{}
	for name, service := range c.Services {
		if err := sandbox.CheckName(name); err != nil {
			return err
		}
		if _, _, err := net.SplitHostPort(service.Target); err != nil {
			return fmt.Errorf("service %s: %w", name, err)
		}
		// The forwarder has one address, so only the port tells services apart.
		if other := names[service.Port]; other != "" || service.Port < 1024 || service.Port > 65535 {
			return fmt.Errorf("service %s: port %d is used twice or not between 1024 and 65535", name, service.Port)
		}
		names[service.Port] = name
	}
	return nil
}

// Ready implements sandbox.Provider.
func (p *Provider) Ready(ctx context.Context) error {
	_, err := p.docker(ctx, nil, append([]string{"network", "ls", "--quiet", "--filter", "name=" + AskProof}, p.filter("")...)...)
	return err
}

// Create implements sandbox.Provider.
func (p *Provider) Create(ctx context.Context, id string, spec sandbox.Spec) (err error) {
	if err := errors.Join(sandbox.CheckID(id), spec.Check()); err != nil {
		return err
	}
	services := slices.Clone(spec.Services)
	if spec.PullPackages {
		services = append(services, sandbox.PackageMirror)
	}
	for _, name := range services {
		if _, ok := p.config.Services[name]; !ok {
			return fmt.Errorf("the service %q is not configured", name)
		}
	}
	labels := []string{
		"--label", LabelNamespace + "=" + p.config.Namespace, "--label", LabelID + "=" + id,
		"--label", labelExpires + "=" + strconv.FormatInt(time.Now().Add(spec.Lifetime).Unix(), 10),
	}

	// The network comes first, because Docker makes only one with a name: of
	// two calls for the same id, one ends here and touches nothing. It also takes
	// the memory.
	if err := p.reserve(ctx, id, memoryOf(spec, len(services) > 0), labels); err != nil {
		if errors.Is(err, sandbox.ErrNoRoom) || errors.Is(err, sandbox.ErrTooLarge) {
			return err
		}
		if all, listErr := p.List(ctx); listErr == nil && slices.ContainsFunc(all, func(i sandbox.Info) bool { return i.ID == id }) {
			return fmt.Errorf("%s: %w", id, sandbox.ErrExists)
		}
		return err
	}
	defer func() {
		if err != nil {
			// Also when the caller gave up.
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
			defer cancel()
			err = errors.Join(err, p.Remove(ctx, id))
		}
	}()

	var hosts []string
	if len(services) > 0 {
		forwarder := p.name(id, "forwarder")
		if _, err := p.docker(ctx, nil, slices.Concat([]string{"run", "--detach", "--name", forwarder}, labels, p.forwarderArgs(id, spec.Lifetime, services))...); err != nil {
			return err
		}
		address, err := p.address(ctx, id, forwarder)
		if err != nil {
			return err
		}
		for _, name := range services {
			hosts = append(hosts, name+":"+address)
		}
	}
	for _, sidecar := range spec.Sidecars {
		name := p.name(id, "sidecar-"+sidecar.Name)
		if err := p.start(ctx, id, name, labels, sidecar.Container, nil); err != nil {
			return fmt.Errorf("sidecar %s: %w", sidecar.Name, err)
		}
		address, err := p.address(ctx, id, name)
		if err != nil {
			return fmt.Errorf("sidecar %s: %w", sidecar.Name, err)
		}
		hosts = append(hosts, sidecar.Name+":"+address)
	}
	return p.start(ctx, id, p.name(id, "sandbox"), labels, spec.Container, hosts)
}

// memoryOf is the most that all containers of a sandbox can use together.
func memoryOf(spec sandbox.Spec, forwarder bool) int64 {
	memory := spec.AllMemory()
	for _, sidecar := range spec.Sidecars {
		memory += sidecar.AllMemory()
	}
	if forwarder {
		memory += smallMemory
	}
	return memory
}

// reserve makes the network of a sandbox as soon as its memory fits on the
// server beside that of the others. What a sandbox may use counts, and not what
// it uses, because it can take the rest at any time. One that has ended counts
// until it is removed.
//
// It sees only the sandboxes of its own namespace, and of other workers only
// those that were there before.
func (p *Provider) reserve(ctx context.Context, id string, memory int64, labels []string) error {
	if memory > p.capacity {
		return fmt.Errorf("%w: %s, and all sandboxes together get %s", sandbox.ErrTooLarge, gigabytes(memory), gigabytes(p.capacity))
	}
	started := time.Now()
	for {
		used, err := p.tryReserve(ctx, id, memory, labels)
		if !errors.Is(err, sandbox.ErrNoRoom) {
			if waited := time.Since(started); err == nil && waited > p.poll {
				slog.Info("a sandbox has room now", "sandbox", id, "waited", waited.Round(time.Second).String())
			}
			return err
		}
		if time.Since(started) >= p.wait {
			return fmt.Errorf("%w: it may use %s, the others %s, and all together get %s. It waited %s",
				err, gigabytes(memory), gigabytes(used), gigabytes(p.capacity), p.wait)
		}
		if time.Since(started) < p.poll {
			slog.Info("a sandbox waits for memory", "sandbox", id, "needs", gigabytes(memory), "others", gigabytes(used), "all", gigabytes(p.capacity))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(p.poll):
		}
	}
}

func (p *Provider) tryReserve(ctx context.Context, id string, memory int64, labels []string) (used int64, err error) {
	p.making.Lock()
	defer p.making.Unlock()
	out, err := p.docker(ctx, nil, slices.Concat([]string{"network", "ls"}, p.filter(""), []string{"--format", `{{.Label "` + LabelID + `"}} {{.Label "` + labelMemory + `"}}`})...)
	if err != nil {
		return 0, err
	}
	exists := false // then Docker says so below
	for line := range strings.Lines(out) {
		other, bytes, _ := strings.Cut(strings.TrimSpace(line), " ")
		exists = exists || other == id
		size, _ := strconv.ParseInt(bytes, 10, 64) // none if an older version made it
		used += size
	}
	if used+memory > p.capacity && !exists {
		return used, sandbox.ErrNoRoom
	}
	_, err = p.docker(ctx, nil, slices.Concat([]string{"network", "create"}, labels, []string{"--label", labelMemory + "=" + strconv.FormatInt(memory, 10)},
		networkArgs, []string{p.name(id, "net")})...)
	return used, err
}

func gigabytes(bytes int64) string { return fmt.Sprintf("%.1f GB", float64(bytes)/1e9) }

// networkArgs: "internal" alone has no route out, but the host still has an
// address in the network. With "isolated" it has none (ADR-0005).
var networkArgs = []string{
	"--internal", "--ipv6=false",
	"--opt", "com.docker.network.bridge.gateway_mode_ipv4=isolated",
	"--opt", "com.docker.network.bridge.gateway_mode_ipv6=isolated",
}

// hardening is the same for every container. A log on the disk of the host has
// a limit too.
var hardening = []string{
	"--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--read-only", "--restart", "no", "--no-healthcheck",
	"--log-driver", "local", "--log-opt", "max-size=1m", "--log-opt", "max-file=2",
}

// small is for the containers with tada's own command.
var small = []string{
	"--user", "65532:65532", "--cpus", "1", "--memory", strconv.Itoa(smallMemory), "--memory-swap", strconv.Itoa(smallMemory), "--pids-limit", "256",
}

const smallMemory = 128 << 20

// forwarderArgs: the forwarder is tada's own code, so it uses the normal
// runtime of Docker. Under gVisor it could not use Docker's names.
func (p *Provider) forwarderArgs(id string, lifetime time.Duration, services []string) []string {
	args := slices.Concat(hardening, small, []string{
		"--network", p.name(id, "net"), "--network", p.config.Network,
		"--entrypoint", "forwarder", p.config.Image, "-lifetime", lifetime.String(),
	})
	for _, name := range services {
		service := p.config.Services[name]
		args = append(args, fmt.Sprintf("%d=%s", service.Port, service.Target))
	}
	return args
}

// containerArgs are those of a sandbox or a sidecar. The variables are not
// among them, because others can read the arguments of a command.
func (p *Provider) containerArgs(id string, c sandbox.Container, hosts []string) []string {
	user := strconv.Itoa(c.User)
	// A tmpfs is the only kind of directory with a limit that works on every
	// file system of the host. Its files count as memory, so the limit on
	// memory grows with them.
	var writable []string
	for _, dir := range c.Writable {
		writable = append(writable, "--tmpfs", fmt.Sprintf("%s:rw,exec,nosuid,nodev,size=%d,mode=0700,uid=%s,gid=%s", dir.Path, dir.Size, user, user))
	}
	limit := strconv.FormatInt(c.AllMemory(), 10)
	args := slices.Concat(hardening, writable, []string{
		"--runtime", p.config.Runtime, "--user", user + ":" + user,
		"--cpus", strconv.FormatFloat(c.Limits.CPU, 'f', 2, 64), "--memory", limit, "--memory-swap", limit, "--pids-limit", strconv.Itoa(c.Limits.Processes),
		// No name server: what a sandbox may reach is in its /etc/hosts.
		"--network", p.name(id, "net"), "--hostname", "sandbox", "--dns", "0.0.0.0", "--dns-search", ".",
		"--env-file", "/dev/stdin",
	})
	for _, host := range hosts {
		args = append(args, "--add-host", host)
	}
	if len(c.Command) == 0 {
		return append(args, c.Image)
	}
	return slices.Concat(args, []string{"--entrypoint", c.Command[0], c.Image}, c.Command[1:])
}

func (p *Provider) start(ctx context.Context, id, name string, labels []string, c sandbox.Container, hosts []string) error {
	var env strings.Builder
	for key, value := range c.Env {
		fmt.Fprintf(&env, "%s=%s\n", key, value)
	}
	if _, err := p.docker(ctx, strings.NewReader(env.String()), slices.Concat([]string{"create", "--name", name}, labels, p.containerArgs(id, c, hosts))...); err != nil {
		return err
	}
	// A volume in the image would be a directory on the disk of the host,
	// writable and without a limit.
	mounts, err := p.docker(ctx, nil, "inspect", "--format", "{{range .Mounts}}{{.Destination}} {{end}}", name)
	if err != nil {
		return err
	}
	if mounts != "" {
		return fmt.Errorf("the image %s declares volumes; make them writable directories with a size: %s", c.Image, mounts)
	}
	_, err = p.docker(ctx, nil, "start", name)
	return err
}

// address of a container in the network of the sandbox.
func (p *Provider) address(ctx context.Context, id, name string) (string, error) {
	address, err := p.docker(ctx, nil, "inspect", "--format", `{{(index .NetworkSettings.Networks "`+p.name(id, "net")+`").IPAddress}}`, name)
	if err == nil && net.ParseIP(address) == nil {
		err = fmt.Errorf("%s ended when it started", name)
	}
	return address, err
}

// Exec implements sandbox.Provider.
func (p *Provider) Exec(ctx context.Context, id string, command sandbox.Command) (int, error) {
	if err := sandbox.CheckID(id); err != nil {
		return 0, err
	}
	if len(command.Args) == 0 {
		return 0, errors.New("no command")
	}
	args := []string{"exec"}
	if command.Stdin != nil {
		args = append(args, "--interactive")
	}
	cmd := p.command(ctx, slices.Concat(args, []string{p.name(id, "sandbox")}, command.Args)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = command.Stdin, command.Stdout, command.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, nil
	case ctx.Err() != nil:
		return 0, ctx.Err()
	case !errors.As(err, &exit) || exit.ExitCode() < 0:
		return 0, fmt.Errorf("docker exec: %w", err)
	}
	// The code of docker looks like that of the command, so ask whether the
	// sandbox still runs. Docker needs a moment to notice that gVisor ended;
	// exec gives 128 then.
	for attempt := 0; ; attempt++ {
		state, err := p.State(ctx, id)
		switch {
		case err != nil:
			return 0, err
		case !state.Running:
			return 0, fmt.Errorf("%w: %s, exit code %d", sandbox.ErrStopped, state.Reason, state.ExitCode)
		case exit.ExitCode() != 128 || attempt == 4:
			return exit.ExitCode(), nil
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// State implements sandbox.Provider.
func (p *Provider) State(ctx context.Context, id string) (sandbox.State, error) {
	if err := sandbox.CheckID(id); err != nil {
		return sandbox.State{}, err
	}
	out, err := p.docker(ctx, nil, append([]string{"ps", "--all", "--no-trunc", "--quiet", "--filter", "name=^" + strings.ReplaceAll(p.name(id, "sandbox"), ".", `\.`) + "$"}, p.filter("")...)...)
	if err != nil {
		return sandbox.State{}, err
	}
	if out == "" {
		return sandbox.State{}, fmt.Errorf("%s: %w", id, sandbox.ErrNotFound)
	}
	container := out
	out, err = p.docker(ctx, nil, "inspect", "--format", "{{json .State}}", container)
	if err != nil {
		return sandbox.State{}, err
	}
	var state struct {
		Status    string
		OOMKilled bool
		ExitCode  int
	}
	if err := json.Unmarshal([]byte(out), &state); err != nil {
		return sandbox.State{}, fmt.Errorf("docker inspect: %w", err)
	}
	if state.Status == "running" {
		return sandbox.State{Running: true}, nil
	}
	reason := sandbox.Exited
	switch {
	case state.OOMKilled && state.ExitCode == 137:
		reason = p.memoryReason(ctx, container)
	case p.config.RequireGVisor && state.ExitCode == 2:
		reason = sandbox.TooManyProcesses
	}
	return sandbox.State{ExitCode: state.ExitCode, Reason: reason}, nil
}

// memoryReason says whose memory a container used up. Docker does not know it,
// but docker-proxy does on a server that records it. That can come a moment
// later than the end.
func (p *Provider) memoryReason(ctx context.Context, container string) sandbox.Reason {
	for attempt := 0; ; attempt++ {
		_, err := p.docker(ctx, nil, append([]string{"network", "ls", "--quiet", "--filter", "name=" + AskMemory + container}, p.filter("")...)...)
		switch {
		case err != nil && strings.Contains(err.Error(), OwnLimit):
			return sandbox.OwnMemory
		case err != nil && strings.Contains(err.Error(), ServerFull):
			return sandbox.ServerMemory
		case attempt == 2:
			return sandbox.OutOfMemory
		}
		select {
		case <-ctx.Done():
			return sandbox.OutOfMemory
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// Remove implements sandbox.Provider.
func (p *Provider) Remove(ctx context.Context, id string) error {
	if err := sandbox.CheckID(id); err != nil {
		return err
	}
	var failed error
	for range 5 {
		containers, err := p.docker(ctx, nil, append([]string{"ps", "--all", "--quiet"}, p.filter(id)...)...)
		if err != nil {
			return err
		}
		networks, err := p.docker(ctx, nil, append([]string{"network", "ls", "--quiet"}, p.filter(id)...)...)
		if err != nil {
			return err
		}
		if containers == "" && networks == "" {
			return nil
		}
		failed = nil
		if containers != "" {
			_, err := p.docker(ctx, nil, append([]string{"rm", "--force", "--volumes"}, strings.Fields(containers)...)...)
			failed = errors.Join(failed, err)
		}
		if networks != "" {
			_, err := p.docker(ctx, nil, append([]string{"network", "rm"}, strings.Fields(networks)...)...)
			failed = errors.Join(failed, err)
		}
		if failed == nil {
			return nil
		}
		// Something else removes it too, or Docker is still creating a part.
		select {
		case <-ctx.Done():
			return errors.Join(ctx.Err(), failed)
		case <-time.After(500 * time.Millisecond):
		}
	}
	return failed
}

// List implements sandbox.Provider.
func (p *Provider) List(ctx context.Context) ([]sandbox.Info, error) {
	format := []string{"--format", `{{.Label "` + LabelID + `"}} {{.Label "` + labelExpires + `"}}`}
	containers, err := p.docker(ctx, nil, slices.Concat([]string{"ps", "--all"}, p.filter(""), format)...)
	if err != nil {
		return nil, err
	}
	networks, err := p.docker(ctx, nil, slices.Concat([]string{"network", "ls"}, p.filter(""), format)...)
	if err != nil {
		return nil, err
	}
	var all []sandbox.Info
	for line := range strings.Lines(containers + "\n" + networks) {
		id, expires, _ := strings.Cut(strings.TrimSpace(line), " ")
		// The check of the runtime in New has no id.
		if id == "" || slices.ContainsFunc(all, func(i sandbox.Info) bool { return i.ID == id }) {
			continue
		}
		seconds, _ := strconv.ParseInt(expires, 10, 64)
		all = append(all, sandbox.Info{ID: id, Expires: time.Unix(seconds, 0)})
	}
	slices.SortFunc(all, func(a, b sandbox.Info) int { return cmp.Compare(a.ID, b.ID) })
	return all, nil
}

// filter selects what this provider made, for one sandbox or for all.
func (p *Provider) filter(id string) []string {
	args := []string{"--filter", "label=" + LabelNamespace + "=" + p.config.Namespace}
	if id != "" {
		args = append(args, "--filter", "label="+LabelID+"="+id)
	}
	return args
}

// name of a part of a sandbox. Neither a namespace nor an id has a dot.
func (p *Provider) name(id, part string) string {
	return strings.Join([]string{"tada", p.config.Namespace, id, part}, ".")
}

func (p *Provider) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Env = p.env
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

func (p *Provider) docker(ctx context.Context, stdin io.Reader, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := p.command(ctx, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if strings.Contains(stderr.String(), Unproven) {
			err = sandbox.ErrUnproven
		}
		return "", fmt.Errorf("docker %s: %w: %s", args[0], cmp.Or(ctx.Err(), err), strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}
