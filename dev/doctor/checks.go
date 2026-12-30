package main

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"tada/dev/disk/clean"
)

type level int

const (
	ok level = iota
	warn
	fail
)

func (l level) String() string {
	return [...]string{"ok", "WARN", "FAIL"}[l]
}

type result struct {
	level  level
	name   string
	detail string
	fix    string // what to do about it; empty when level is ok
}

// Limits from plan v3 section 15.2. They are decimal gigabytes: a VM given
// "8GB" reports a little under 8 GiB after the kernel takes its share, and
// that must still pass.
const (
	gb         = clean.GB
	coreMemory = 8 * gb
	fullMemory = 12 * gb // core with obs or kind
)

// The plan sets no limits for these. They are estimates to revise once the
// stack has been measured.
const (
	minCPUs  = 2
	goodCPUs = 4
	minDisk  = clean.Least
	goodDisk = clean.Low
)

// system is everything the checks need from the machine, so that tests can
// replace it.
type system struct {
	osRelease string
	run       func(name string, args ...string) (string, error)
	bind      func(port int) error
	diskFree  func(path string) (uint64, error)
	timer     func() string // what is wrong with the timer of the clean-up
}

func (s system) isWSL2() bool {
	return clean.OnWSL2(s.osRelease)
}

// diagnose runs every check. The second value is extra advice to print after
// the results, or empty.
func diagnose(s system) ([]result, string) {
	var results []result
	var advice string

	docker, info := checkDocker(s)
	results = append(results, docker, checkCompose(s))
	for _, t := range kindTools {
		results = append(results, checkKindTool(s, t))
	}
	if docker.level == ok {
		memory, cpus := checkMemory(info.memory), checkCPUs(info.cpus)
		results = append(results, memory, cpus)
		if s.isWSL2() && (memory.level != ok || cpus.level != ok) {
			advice = wslAdvice
		}
	} else {
		results = append(results, result{warn, "memory and CPUs", "unknown while Docker is unreachable", "fix Docker first, then run make doctor again"})
	}
	results = append(results, checkDisk(s, info.rootDir)...)
	results = append(results, checkPorts(s)...)
	return results, advice
}

const wslAdvice = `This is WSL2, where .wslconfig sets the memory and CPUs that Docker gets.
Recommended content of %UserProfile%\.wslconfig on Windows:

  [wsl2]
  memory=16GB     # at least 12GB for obs or kind, 8GB for core only
  processors=8    # at least 4

Leave Windows at least 4 GB, and do not set more processors than the machine
has. Then run "wsl --shutdown" in PowerShell and start WSL again. With Docker
Desktop, restart it as well.`

type dockerInfo struct {
	memory  uint64
	cpus    int
	rootDir string
}

func checkDocker(s system) (result, dockerInfo) {
	const name = "Docker daemon"
	const fix = "start Docker (Docker Desktop, or: sudo systemctl start docker) and check that your user may use it: docker info"

	out, err := s.run("docker", "info", "--format", "{{.ServerVersion}}|{{.MemTotal}}|{{.NCPU}}|{{.DockerRootDir}}")
	if err != nil {
		return result{fail, name, "not reachable: " + err.Error(), fix}, dockerInfo{}
	}
	f := strings.Split(strings.TrimSpace(out), "|")
	if len(f) != 4 || f[0] == "" {
		return result{fail, name, "not reachable: docker info returned no server details", fix}, dockerInfo{}
	}
	memory, memErr := strconv.ParseUint(f[1], 10, 64)
	cpus, cpuErr := strconv.Atoi(f[2])
	if err := errors.Join(memErr, cpuErr); err != nil {
		return result{fail, name, "unexpected docker info output: " + err.Error(), fix}, dockerInfo{}
	}
	return result{ok, name, f[0], ""}, dockerInfo{memory, cpus, f[3]}
}

func checkCompose(s system) result {
	const name = "Docker Compose"
	const fix = "install the Compose plugin, 2.30 or newer: https://docs.docker.com/compose/install/"

	out, err := s.run("docker", "compose", "version", "--short")
	if err != nil {
		return result{fail, name, "not available: " + err.Error(), fix}
	}
	v, found := parseVersion(out)
	if !found {
		return result{fail, name, fmt.Sprintf("cannot read version from %q", strings.TrimSpace(out)), fix}
	}
	// compose.yaml uses post_start hooks, which 2.30 introduced.
	if v.less(version{2, 30}) {
		return result{fail, name, v.String() + " is too old, need 2.30 or newer", fix}
	}
	return result{ok, name, v.String(), ""}
}

type tool struct {
	name string
	args []string
	min  version
	url  string
}

// kindTools are for use by hand. The make targets install their own copies, at
// the versions in tools.mk. kubectl must be within one minor version of the
// cluster in dev/kind/cluster.yaml.
var kindTools = []tool{
	{"kubectl", []string{"version", "--client"}, version{1, 35}, "https://kubernetes.io/docs/tasks/tools/"},
	{"kind", []string{"version"}, version{0, 24}, "https://kind.sigs.k8s.io/docs/user/quick-start/#installation"},
	{"helm", []string{"version", "--short"}, version{3, 14}, "https://helm.sh/docs/intro/install/"},
}

func checkKindTool(s system, t tool) result {
	out, err := s.run(t.name, t.args...)
	if errors.Is(err, exec.ErrNotFound) {
		return result{ok, t.name, "not on the PATH; make uses its own copy", ""}
	}
	fix := fmt.Sprintf("make uses its own copy; for use by hand with the kind profile, install %s or newer: %s", t.min, t.url)
	if err != nil {
		return result{warn, t.name, "does not work: " + err.Error(), fix}
	}
	v, found := parseVersion(out)
	if !found {
		return result{warn, t.name, fmt.Sprintf("cannot read version from %q", strings.TrimSpace(out)), fix}
	}
	if v.less(t.min) {
		return result{warn, t.name, v.String() + " is too old", fix}
	}
	return result{ok, t.name, v.String(), ""}
}

func checkMemory(bytes uint64) result {
	r := result{name: "memory for Docker", detail: fmt.Sprintf("%.1f GB", float64(bytes)/gb)}
	switch {
	case bytes < coreMemory:
		r.level, r.fix = fail, "the core profile needs 8 GB, and 12 GB with obs or kind; give Docker more memory"
	case bytes < fullMemory:
		r.level, r.fix = warn, "enough for the core profile; the obs and kind profiles need 12 GB"
	}
	return r
}

func checkCPUs(n int) result {
	r := result{name: "CPUs for Docker", detail: strconv.Itoa(n)}
	switch {
	case n < minCPUs:
		r.level, r.fix = fail, fmt.Sprintf("the core profile needs at least %d CPUs", minCPUs)
	case n < goodCPUs:
		r.level, r.fix = warn, fmt.Sprintf("the core profile will be slow; the obs and kind profiles need %d CPUs", goodCPUs)
	}
	return r
}

func checkDisk(s system, dockerRoot string) []result {
	// With Docker Desktop the root directory is in another VM and cannot be
	// seen from here, so fall back to the current directory.
	path := dockerRoot
	free, err := uint64(0), error(syscall.ENOENT)
	if path != "" {
		free, err = s.diskFree(path)
	}
	if err != nil {
		path = "."
		free, err = s.diskFree(path)
	}
	results := []result{diskResult("free disk", path, free, err)}

	// The WSL2 disk is a file on Windows that grows on demand. Its own free
	// space is only an upper limit; the Windows drive can fill up first.
	if s.isWSL2() {
		if free, err := s.diskFree("/mnt/c"); err == nil {
			results = append(results, diskResult("free disk on Windows", "C:", free, nil))
		}
		timer := result{name: "disk clean-up"}
		if problem := s.timer(); problem != "" {
			timer.level, timer.detail, timer.fix = warn, "the hourly timer: "+problem, "the disk file of WSL2 grows until the Windows drive is full; run make disk-timer"
		} else {
			timer.detail = "every hour"
		}
		results = append(results, timer)
	}
	return results
}

func diskResult(name, path string, free uint64, err error) result {
	if err != nil {
		return result{warn, name, "unknown: " + err.Error(), fmt.Sprintf("check by hand that Docker has %d GB free", goodDisk/gb)}
	}
	r := result{name: name, detail: fmt.Sprintf("%d GB (%s)", free/gb, path)}
	switch {
	case free < minDisk:
		r.level, r.fix = fail, fmt.Sprintf("the core profile needs %d GB; free some space, for example with: make disk-clean", minDisk/gb)
	case free < goodDisk:
		r.level, r.fix = warn, fmt.Sprintf("enough for the core profile; the obs and kind profiles need %d GB", goodDisk/gb)
	}
	return r
}

func checkPorts(s system) []result {
	own := ownPorts(s)
	var conflicts []result
	for _, p := range ports {
		if own[p.number] {
			continue
		}
		err := s.bind(p.number)
		if err == nil {
			continue
		}
		r := result{warn, fmt.Sprintf("port %d", p.number), "", ""}
		if p.profile == "core" {
			r.level = fail
		}
		if errors.Is(err, syscall.EADDRINUSE) {
			r.detail = fmt.Sprintf("in use, needed by %s (%s profile)", p.service, p.profile)
			r.fix = fmt.Sprintf("stop the program that uses it; find it with: sudo ss -ltnp 'sport = :%d'", p.number)
		} else {
			r.detail = fmt.Sprintf("cannot be opened, needed by %s (%s profile): %v", p.service, p.profile, err)
			r.fix = "check the system's reserved ports and permissions"
		}
		conflicts = append(conflicts, r)
	}
	if conflicts == nil {
		return []result{{ok, "ports", fmt.Sprintf("all %d available", len(ports)), ""}}
	}
	return conflicts
}

var publishedPort = regexp.MustCompile(`:(\d+)(?:-(\d+))?->`)

// ownPorts returns the host ports published by tada's own running containers,
// which are not conflicts.
func ownPorts(s system) map[int]bool {
	own := map[int]bool{}
	for _, label := range []string{"com.docker.compose.project=tada", "io.x-k8s.kind.cluster=tada", "tada.component=kind-registry"} {
		out, err := s.run("docker", "ps", "--filter", "label="+label, "--format", "{{.Ports}}")
		if err != nil {
			continue // checkDocker reports an unreachable daemon
		}
		for _, m := range publishedPort.FindAllStringSubmatch(out, -1) {
			first, _ := strconv.Atoi(m[1])
			last := first
			if m[2] != "" {
				last, _ = strconv.Atoi(m[2])
			}
			for p := first; p <= last; p++ {
				own[p] = true
			}
		}
	}
	return own
}

type version struct{ major, minor int }

func (v version) String() string { return fmt.Sprintf("%d.%d", v.major, v.minor) }

func (v version) less(o version) bool {
	return v.major < o.major || v.major == o.major && v.minor < o.minor
}

var versionPattern = regexp.MustCompile(`(\d+)\.(\d+)`)

func parseVersion(s string) (version, bool) {
	m := versionPattern.FindStringSubmatch(s)
	if m == nil {
		return version{}, false
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	return version{major, minor}, true
}
