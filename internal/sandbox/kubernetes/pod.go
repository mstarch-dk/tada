package kubernetes

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"tada/internal/sandbox"
)

// Labels and annotations of a pod. The network policies of the chart
// tada-sandboxes select the labels of the services.
const (
	labelID           = "tada.sandbox/id"
	labelService      = "service.tada.sandbox/" // and the name of a service
	annotationExpires = "tada.sandbox/expires"  // seconds since 1970
)

const (
	main          = "sandbox" // the container with the command
	sidecarPrefix = "sidecar-"
	launcherDir   = "/tada-launcher"
	launcher      = launcherDir + "/launcher"
)

// object is JSON. Only the fields that tada uses are written out here, so the
// provider does without the modules of Kubernetes.
type object = map[string]any

// hardening of every container, also of tada's own.
func hardening(user int) object {
	return object{
		"runAsNonRoot": true, "runAsUser": user, "runAsGroup": user, "readOnlyRootFilesystem": true,
		"allowPrivilegeEscalation": false, "capabilities": object{"drop": []string{"ALL"}},
	}
}

func resources(cpu float64, memory int64) object {
	// Requests follow the limits, so a node never promises more than it has.
	// The disk is only for the log.
	return object{"limits": object{
		"cpu": strconv.FormatInt(int64(cpu*1000+0.5), 10) + "m", "memory": strconv.FormatInt(memory, 10), "ephemeral-storage": "64Mi",
	}}
}

// literal protects a value from Kubernetes, which replaces $(NAME).
func literal(value string) string { return strings.ReplaceAll(value, "$", "$$") }

// pod of a sandbox. Everything of a sandbox is in one object, so it is there
// completely or not at all. hosts are the names that answer in it.
func (p *Provider) pod(id string, spec sandbox.Spec, services []string, hosts []object) object {
	labels := object{labelID: id}
	for _, name := range services {
		labels[labelService+name] = "true"
	}
	if len(spec.Sidecars) > 0 {
		// The containers of a pod share their network.
		var names []string
		for _, sidecar := range spec.Sidecars {
			names = append(names, sidecar.Name)
		}
		hosts = append(hosts, object{"ip": "127.0.0.1", "hostnames": names})
	}
	volumes := []object{{"name": "launcher", "emptyDir": object{"medium": "Memory", "sizeLimit": "16Mi"}}}
	var prepare, containers []object
	add := func(name string, c sandbox.Container) {
		// The sandbox comes last: its sidecars are started and limited then.
		p.container(name, c, &volumes, &prepare, &containers)
	}
	for _, sidecar := range spec.Sidecars {
		add(sidecarPrefix+sidecar.Name, sidecar.Container)
	}
	add(main, spec.Container)
	pullSecrets := []object{}
	if p.config.PullSecret != "" {
		pullSecrets = append(pullSecrets, object{"name": p.config.PullSecret})
	}
	return object{
		"apiVersion": "v1", "kind": "Pod",
		"metadata": object{
			"name": id, "labels": labels,
			"annotations": object{annotationExpires: strconv.FormatInt(time.Now().Add(spec.Lifetime).Unix(), 10)},
		},
		"spec": object{
			"runtimeClassName": p.config.RuntimeClass,
			// gVisor has a kernel for each pod, and keeps the users apart itself.
			"hostUsers":                     p.config.RequireGVisor,
			"restartPolicy":                 "Never",
			"activeDeadlineSeconds":         int64(spec.Lifetime.Seconds()),
			"terminationGracePeriodSeconds": 1,
			"automountServiceAccountToken":  false,
			"enableServiceLinks":            false,
			"imagePullSecrets":              pullSecrets, // for the kubelet, and not in the pod
			"securityContext": object{
				"seccompProfile": object{"type": "RuntimeDefault"}, "supplementalGroupsPolicy": "Strict",
			},
			// No name server: what a sandbox may reach is in its /etc/hosts.
			"dnsPolicy": "None", "dnsConfig": object{"nameservers": []string{"127.0.0.1"}},
			"hostname": "sandbox", "hostAliases": hosts,
			"volumes": volumes, "initContainers": prepare, "containers": containers,
		},
	}
}

func (p *Provider) container(name string, c sandbox.Container, volumes, prepare, containers *[]object) {
	// A directory in memory is the only kind with a limit that holds at once;
	// the kubelet looks at others only every few seconds. Its files count as
	// memory, so the limit on memory grows with them.
	memory, fileSize := c.Limits.Memory, int64(64<<20) // of /dev/shm
	mounts := []object{{"name": "launcher", "mountPath": launcherDir, "readOnly": true}}
	var dirs []object
	paths := []string{launcherDir}
	args := []string{"prepare"}
	if p.config.RequireGVisor {
		args = append(args, "-gvisor")
	}
	if len(*prepare) == 0 {
		args = append(args, "-install", launcher)
		dirs = append(dirs, object{"name": "launcher", "mountPath": launcherDir})
	}
	for i, dir := range c.Writable {
		memory += dir.Size
		fileSize = max(fileSize, dir.Size)
		volume, path := fmt.Sprintf("%s-%d", name, i), fmt.Sprintf("/dirs/%d", i)
		*volumes = append(*volumes, object{"name": volume, "emptyDir": object{"medium": "Memory", "sizeLimit": strconv.FormatInt(dir.Size, 10)}})
		mounts = append(mounts, object{"name": volume, "mountPath": dir.Path, "subPath": "dir"}) // which prepare makes
		dirs = append(dirs, object{"name": volume, "mountPath": path})
		args = append(args, path+"="+strconv.FormatInt(dir.Size, 10))
		paths = append(paths, dir.Path)
	}
	// Under gVisor, only the limits of the pod hold: those of the largest init
	// container, or the sum of the others. So none asks for more CPU than its
	// container.
	*prepare = append(*prepare, object{
		"name": "prepare-" + name, "image": p.config.Image, "command": append([]string{"sandbox-launcher"}, args...),
		"volumeMounts": dirs, "securityContext": hardening(c.User), "resources": resources(min(1, c.Limits.CPU), 64<<20),
	})

	var env []object
	for _, key := range sortedKeys(c.Env) {
		env = append(env, object{"name": key, "value": literal(c.Env[key])})
	}
	// One more megabyte, so that a full directory says so before this limit.
	limits := []string{"-processes", strconv.Itoa(c.Limits.Processes), "-file-size", strconv.FormatInt(fileSize+1<<20, 10), "-mounts", strings.Join(paths, ",")}
	if p.config.RequireGVisor { // after the limits, which Exec reads by their place
		limits = append(limits, "-gvisor")
	}
	container := object{
		"name": name, "image": c.Image, "env": env, "volumeMounts": mounts,
		"securityContext": hardening(c.User), "resources": resources(c.Limits.CPU, memory),
		// The kubelet waits for it before it starts the next container, and ends
		// this one if it fails. So no container runs on without its limits, also
		// when the worker crashes in between.
		"lifecycle": object{"postStart": object{"exec": object{"command": slices.Concat([]string{launcher, "adopt"}, limits)}}},
	}
	if len(c.Command) > 0 {
		command := slices.Concat([]string{launcher, "run"}, limits, []string{"--"})
		for _, arg := range c.Command {
			command = append(command, literal(arg))
		}
		container["command"] = command
	}
	*containers = append(*containers, container)
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// podStatus is what the provider reads of a pod.
type podStatus struct {
	Metadata struct {
		Name              string
		UID               string
		Labels            map[string]string
		Annotations       map[string]string
		DeletionTimestamp time.Time
	}
	Spec struct {
		ImagePullSecrets []struct{ Name string }
		Containers       []struct {
			Name      string
			Lifecycle struct {
				PostStart struct{ Exec struct{ Command []string } }
			}
		}
	}
	Status struct {
		Phase, Reason, Message string
		InitContainerStatuses  []containerStatus
		ContainerStatuses      []containerStatus
	}
}

type containerStatus struct {
	Name  string
	State struct {
		Running    *struct{ StartedAt time.Time }
		Waiting    *struct{ Reason, Message string }
		Terminated *struct {
			Reason, Message string
			ExitCode        int
		}
	}
}

func (s *podStatus) container(name string) (containerStatus, bool) {
	i := slices.IndexFunc(s.Status.ContainerStatuses, func(c containerStatus) bool { return c.Name == name })
	if i < 0 {
		return containerStatus{}, false
	}
	return s.Status.ContainerStatuses[i], true
}

// limits are the arguments that the launcher got for the container with the
// command, so that Exec gives the same to another command.
func (s *podStatus) limits() []string {
	for _, c := range s.Spec.Containers {
		if c.Name == main {
			if command := c.Lifecycle.PostStart.Exec.Command; len(command) >= 6 {
				return command[2:6]
			}
		}
	}
	return nil
}
