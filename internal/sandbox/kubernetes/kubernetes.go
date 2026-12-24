// Package kubernetes runs sandboxes as pods, in a namespace of their own that
// the chart deploy/helm/tada-sandboxes makes. See ../README.md for how they are
// isolated, and for what differs from package docker.
package kubernetes

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"tada/internal/sandbox"
)

// startTimeout is for a pod that waits for a free node, or for its image.
const startTimeout = 5 * time.Minute

// Config is decided by tada and not by a run.
type Config struct {
	// URL, CAFile and TokenFile lead to the Kubernetes API. The token needs only
	// the rights of the Role in the chart.
	URL, CAFile, TokenFile string
	// Namespace is for sandboxes and nothing else. List, and so Sweep, sees
	// every sandbox in it.
	Namespace string
	// RuntimeClass of every pod. It also chooses the nodes. There is no default
	// and no fallback.
	RuntimeClass string
	// RequireGVisor refuses a runtime that is not gVisor, whatever its name.
	RequireGVisor bool
	// Image has the command sandbox-launcher: the image of tada's services.
	Image string
	// PullSecret is a Secret in Namespace, of the type
	// kubernetes.io/dockerconfigjson, with which the nodes pull the images of
	// sandboxes. Only the kubelet reads it: no container gets it. Empty: they
	// pull without a login.
	PullSecret string
	// Services are what a sandbox may reach, by the name that it uses. The
	// network policies of the chart must name the same ones.
	Services map[string]Service
}

// Service is a permitted way out of a sandbox.
type Service struct {
	Port int    // of the Service in Kubernetes, and so in the sandbox
	Host string // name or address of the Service, as the worker finds it
}

// Provider implements sandbox.Provider.
type Provider struct {
	config Config
	api    *api
}

var _ sandbox.Provider = (*Provider)(nil)

// New checks the configuration and the access to the namespace. Whether the
// runtime is gVisor, and whether the limits hold, each pod checks for itself
// before it starts anything.
func New(ctx context.Context, config Config) (*Provider, error) {
	if err := config.Check(); err != nil {
		return nil, fmt.Errorf("sandboxes with Kubernetes: %w", err)
	}
	api, err := newAPI(config)
	if err != nil {
		return nil, fmt.Errorf("sandboxes with Kubernetes: %w", err)
	}
	p := &Provider{config: config, api: api}
	if _, err := p.List(ctx); err != nil {
		return nil, err
	}
	return p, nil
}

var classPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$`)

// Check says what is wrong with the configuration itself.
func (c Config) Check() error {
	if address, err := url.Parse(c.URL); err != nil || address.Scheme != "https" || address.Host == "" {
		return fmt.Errorf("the address of the API is %q and not https://", c.URL)
	}
	if c.CAFile == "" || c.TokenFile == "" || c.Image == "" {
		return errors.New("certificate, token and image are required")
	}
	// The whole name of a Kubernetes namespace can be longer, but one for
	// sandboxes needs no more.
	if err := sandbox.CheckName(c.Namespace); err != nil {
		return fmt.Errorf("namespace: %w", err)
	}
	if !classPattern.MatchString(c.RuntimeClass) {
		return fmt.Errorf("the runtime class %q is not a name", c.RuntimeClass)
	}
	if c.PullSecret != "" && !classPattern.MatchString(c.PullSecret) {
		return fmt.Errorf("the pull secret %q is not a name", c.PullSecret)
	}
	for name, service := range c.Services {
		if err := sandbox.CheckName(name); err != nil {
			return err
		}
		if service.Host == "" || service.Port < 1 || service.Port > 65535 {
			return fmt.Errorf("service %s: want a host and a port", name)
		}
	}
	return nil
}

// Create implements sandbox.Provider.
func (p *Provider) Create(ctx context.Context, id string, spec sandbox.Spec) (err error) {
	if err := errors.Join(sandbox.CheckID(id), spec.Check()); err != nil {
		return err
	}
	for _, c := range append([]sandbox.Sidecar{{Container: spec.Container}}, spec.Sidecars...) {
		// A user namespace of a pod has no more users.
		if c.User > 65535 {
			return fmt.Errorf("the user %d is above 65535", c.User)
		}
	}
	services := slices.Clone(spec.Services)
	if spec.PullPackages {
		services = append(services, sandbox.PackageMirror)
	}
	var hosts []object
	for _, name := range services {
		service, ok := p.config.Services[name]
		if !ok {
			return fmt.Errorf("the service %q is not configured", name)
		}
		// Here and not in the sandbox, which has no name server. The address of
		// a Service stays the same as long as the Service exists.
		addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", service.Host)
		if err != nil {
			return fmt.Errorf("service %s: %w", name, err)
		}
		hosts = append(hosts, object{"ip": addresses[0].Unmap().String(), "hostnames": []string{name}})
	}

	// Kubernetes makes only one pod with a name: of two calls for the same id,
	// one ends here and touches nothing.
	var pod podStatus
	err = p.api.pods(ctx, http.MethodPost, "", p.pod(id, spec, services, hosts), &pod)
	if is(err, http.StatusConflict) {
		return fmt.Errorf("%s: %w", id, sandbox.ErrExists)
	}
	var refused *status
	if errors.As(err, &refused) && refused.Code < 500 {
		return err // there is no pod
	}
	defer func() {
		if err != nil {
			// Also when the caller gave up.
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
			defer cancel()
			err = errors.Join(err, p.Remove(ctx, id))
		}
	}()
	if err != nil {
		return err
	}
	for deadline := time.Now().Add(startTimeout); ; {
		if started, err := pod.started(); err != nil || started {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the sandbox did not start in %s: %s", startTimeout, pod.waitsFor())
		}
		if err := wait(ctx, 200*time.Millisecond); err != nil {
			return err
		}
		pod = podStatus{}
		if err := p.api.pods(ctx, http.MethodGet, "/"+id, nil, &pod); err != nil {
			return err
		}
	}
}

// refusals are reasons to wait that do not pass by themselves.
var refusals = []string{
	"ErrImagePull", "ImagePullBackOff", "InvalidImageName", "ErrImageNeverPull", "ImageInspectError", "RegistryUnavailable",
	"CreateContainerConfigError", "CreateContainerError", "RunContainerError", "PostStartHookError",
}

// started tells whether the command of the sandbox has started, with everything
// that comes before it. An error means that it never will.
func (s *podStatus) started() (bool, error) {
	for _, c := range slices.Concat(s.Status.InitContainerStatuses, s.Status.ContainerStatuses) {
		if waiting := c.State.Waiting; waiting != nil && slices.Contains(refusals, waiting.Reason) {
			return false, fmt.Errorf("%s: %s: %s%s", c.Name, waiting.Reason, waiting.Message, s.refusedLogin(waiting.Message))
		}
		ended := c.State.Terminated
		if ended == nil {
			continue
		}
		isPrepare := strings.HasPrefix(c.Name, "prepare-")
		switch {
		// Nothing but the launcher has run by now in what it refuses.
		case strings.HasPrefix(ended.Message, "tada: "), isPrepare && ended.ExitCode != 0:
			return false, fmt.Errorf("%s: %s (%s, exit code %d)", c.Name, ended.Message, ended.Reason, ended.ExitCode)
		case !isPrepare && c.Name != main:
			return false, fmt.Errorf("%s ended when it started, with exit code %d", c.Name, ended.ExitCode)
		}
	}
	c, ok := s.container(main)
	if ok && (c.State.Running != nil || c.State.Terminated != nil) {
		return true, nil
	}
	if s.Status.Phase == "Failed" || !s.Metadata.DeletionTimestamp.IsZero() {
		return false, fmt.Errorf("the pod failed: %s %s", s.Status.Reason, s.Status.Message)
	}
	return false, nil
}

// loginRefused matches what containerd says when a registry wants another login.
var loginRefused = regexp.MustCompile(`401 Unauthorized|403 Forbidden|authorization failed|pull access denied|no basic auth credentials`)

// refusedLogin explains a failed pull, if the login is its cause. The kubelet
// also tries without one when the Secret is missing.
func (s *podStatus) refusedLogin(message string) string {
	switch secrets := s.Spec.ImagePullSecrets; {
	case !loginRefused.MatchString(message):
		return ""
	case len(secrets) == 0:
		return "; the registry asks for a login, and no pull secret is configured"
	default:
		return fmt.Sprintf("; the registry refuses the login: the Secret %s in the namespace of the sandboxes is missing, wrong or has expired", secrets[0].Name)
	}
}

func (s *podStatus) waitsFor() string {
	for _, c := range slices.Concat(s.Status.InitContainerStatuses, s.Status.ContainerStatuses) {
		if waiting := c.State.Waiting; waiting != nil && waiting.Reason != "PodInitializing" {
			return c.Name + ": " + waiting.Reason + " " + waiting.Message
		}
	}
	return "phase " + s.Status.Phase + "; perhaps no node has room for it, or the node does not have the runtime"
}

// Exec implements sandbox.Provider.
func (p *Provider) Exec(ctx context.Context, id string, command sandbox.Command) (int, error) {
	if len(command.Args) == 0 {
		return 0, errors.New("no command")
	}
	pod, err := p.get(ctx, id)
	if err != nil {
		return 0, err
	}
	if err := pod.running(); err != nil {
		return 0, err
	}
	limits := pod.limits()
	if limits == nil {
		return 0, fmt.Errorf("%s is not a sandbox of tada", id)
	}
	mode := []string{launcher, "exec"}
	if command.Stdin != nil {
		mode = append(mode, "-drain")
	}
	command.Args = slices.Concat(mode, limits, []string{"--"}, command.Args)

	// A node that fails takes the connection with it, and nobody closes that.
	watched, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	go p.watch(watched, pod, cancel)
	code, err := p.api.exec(watched, id, main, command)
	switch {
	case ctx.Err() != nil:
		return 0, ctx.Err()
	case err != nil && !errors.Is(err, errConnection):
		return 0, err
	case err == nil && code != 137:
		return code, nil
	}
	// Either only the command was killed, or the whole container. Kubernetes
	// needs a moment to notice the latter, so first ask the container itself.
	_, dead := p.api.exec(ctx, id, main, sandbox.Command{Args: []string{launcher, "alive"}})
	for attempt := 0; ; attempt++ {
		switch now, getErr := p.get(ctx, id); {
		case errors.Is(getErr, sandbox.ErrNotFound):
			return 0, getErr
		case getErr != nil:
			return 0, errors.Join(err, getErr)
		case now.Metadata.UID != pod.Metadata.UID:
			return 0, fmt.Errorf("%s: %w", id, sandbox.ErrNotFound)
		default:
			if err := now.running(); err != nil {
				return 0, err
			}
		}
		if dead == nil || attempt == 60 {
			return code, err // of the command
		}
		if err := wait(ctx, 250*time.Millisecond); err != nil {
			return 0, err
		}
	}
}

// watch ends a connection when its sandbox is gone.
func (p *Provider) watch(ctx context.Context, pod *podStatus, cancel context.CancelCauseFunc) {
	for ended := 0; ended < 2; { // the output of a command that just ended may still come
		if wait(ctx, 15*time.Second) != nil {
			return
		}
		now, err := p.get(ctx, pod.Metadata.Name)
		switch {
		case err == nil && now.Metadata.UID == pod.Metadata.UID && now.running() == nil:
			ended = 0
		case err == nil || errors.Is(err, sandbox.ErrNotFound):
			ended++
		}
	}
	cancel(sandbox.ErrStopped)
}

// get returns a sandbox that has started.
func (p *Provider) get(ctx context.Context, id string) (*podStatus, error) {
	if err := sandbox.CheckID(id); err != nil {
		return nil, err
	}
	var pod podStatus
	err := p.api.pods(ctx, http.MethodGet, "/"+id, nil, &pod)
	if is(err, http.StatusNotFound) {
		return nil, fmt.Errorf("%s: %w", id, sandbox.ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	// A pod that Kubernetes is deleting counts until its end, unless its node
	// does not answer any more, because then it stays as it is.
	deleted := pod.Metadata.DeletionTimestamp
	if !deleted.IsZero() && time.Since(deleted) > 30*time.Second {
		return nil, fmt.Errorf("%s: %w", id, sandbox.ErrNotFound)
	}
	if c, ok := pod.container(main); pod.Status.Phase != "Failed" && (!ok || c.State.Waiting != nil) {
		return nil, fmt.Errorf("%s has not started: %w", id, sandbox.ErrNotFound)
	}
	return &pod, nil
}

// running returns sandbox.ErrStopped with the reason if the sandbox has ended.
func (s *podStatus) running() error {
	if state := s.state(); !state.Running {
		return fmt.Errorf("%w: %s, exit code %d", sandbox.ErrStopped, state.Reason, state.ExitCode)
	}
	return nil
}

func (s *podStatus) state() sandbox.State {
	c, _ := s.container(main)
	if c.State.Running != nil && s.Status.Phase != "Failed" {
		return sandbox.State{Running: true}
	}
	// Without an end of its own, Kubernetes ended the pod: the node was full,
	// for example, or the lifetime was over.
	state := sandbox.State{ExitCode: 137, Reason: sandbox.Exited}
	if ended := c.State.Terminated; ended != nil {
		state.ExitCode = ended.ExitCode
		if ended.Reason == "OOMKilled" {
			state.Reason = sandbox.OutOfMemory
		}
	}
	// The kubelet ends pods before the node runs out.
	if s.Status.Reason == "Evicted" && strings.Contains(s.Status.Message, "low on resource: memory") {
		state.Reason = sandbox.ServerMemory
	}
	return state
}

// State implements sandbox.Provider.
func (p *Provider) State(ctx context.Context, id string) (sandbox.State, error) {
	pod, err := p.get(ctx, id)
	if err != nil {
		return sandbox.State{}, err
	}
	return pod.state(), nil
}

// Remove implements sandbox.Provider.
func (p *Provider) Remove(ctx context.Context, id string) error {
	if err := sandbox.CheckID(id); err != nil {
		return err
	}
	err := p.api.pods(ctx, http.MethodDelete, "/"+id, nil, nil)
	for deadline := time.Now().Add(time.Minute); ; {
		if is(err, http.StatusNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s: its node does not answer, so nobody knows whether the pod has ended", id)
		}
		// Until the pod is gone, its processes can still run.
		if err := wait(ctx, 200*time.Millisecond); err != nil {
			return err
		}
		err = p.api.pods(ctx, http.MethodGet, "/"+id, nil, &podStatus{})
	}
}

// Ready implements sandbox.Provider. A cluster has no record of a proof.
func (p *Provider) Ready(context.Context) error { return nil }

// List implements sandbox.Provider.
func (p *Provider) List(ctx context.Context) ([]sandbox.Info, error) {
	var list struct{ Items []podStatus }
	if err := p.api.pods(ctx, http.MethodGet, "?labelSelector="+url.QueryEscape(labelID), nil, &list); err != nil {
		return nil, err
	}
	var all []sandbox.Info
	for _, pod := range list.Items {
		seconds, _ := strconv.ParseInt(pod.Metadata.Annotations[annotationExpires], 10, 64)
		all = append(all, sandbox.Info{ID: pod.Metadata.Name, Expires: time.Unix(seconds, 0)})
	}
	slices.SortFunc(all, func(a, b sandbox.Info) int { return cmp.Compare(a.ID, b.ID) })
	return all, nil
}
