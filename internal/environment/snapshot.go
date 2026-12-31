package environment

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	packagemirror "tada/deploy/package-mirror"
	"tada/internal/language"
	"tada/internal/language/languages"
	"tada/internal/sandbox"
)

const (
	// Workspace is the writable directory of every environment, and so what an
	// agent or a gate works in.
	Workspace = "/workspace"
	// Checkout is where the files of the repository belong.
	Checkout = Workspace + "/repo"

	home    = Workspace + "/home"
	results = Workspace + "/results"
	// user of the toolchains and of the image of the agent.
	user = 10001
	// OpenHands unpacks 320 MB in /tmp when it starts.
	tmpMB = 1024
)

// Snapshot is the environment of a repository at one commit, with the
// dependencies installed. Its image cannot change: the name is the hash.
type Snapshot struct {
	// Image is sha256: and the hash for a Docker daemon, and has the repository
	// and @ before it when it comes from a registry.
	Image         string        `json:"-"`
	Specification Specification `json:"specification"`
	Commit        string        `json:"commit"`
	// Day of the commit, for a specification with the date "commit".
	Day string `json:"day"`
	// DependenciesSHA256 is the hash of the file with the dependencies.
	DependenciesSHA256 string `json:"dependencies_sha256"`
	// Toolchain and Agent are the images that it was made from: in a registry
	// with their digest, so that the job sees when one changed. Empty in older
	// snapshots, and Agent when there is none.
	Toolchain string `json:"toolchain,omitempty"`
	Agent     string `json:"agent,omitempty"`
}

// SHA256 covers the toolchain, the dependencies, the specification and the
// commit. It belongs in run_manifests.environment_sha256.
func (s Snapshot) SHA256() string { return s.Image[strings.LastIndex(s.Image, ":")+1:] }

// Sandbox describes a sandbox with this environment, which Prepare must then
// make ready. The caller can add services, variables and another command.
// Without pull, the providers of the languages keep their tools from the network.
func (s Snapshot) Sandbox(lifetime time.Duration, pull bool) sandbox.Spec {
	env := map[string]string{"HOME": home}
	for line := range strings.Lines(packagemirror.ClientEnv) {
		if name, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok && !strings.HasPrefix(name, "#") {
			env[name] = value
		}
	}
	for _, provider := range languages.All {
		if provider.Sandbox != nil {
			maps.Copy(env, provider.Sandbox(language.Place{Home: home, Mirror: pull}).Env)
		}
	}
	maps.Copy(env, s.Specification.Env)

	limits := s.Specification.Limits
	spec := sandbox.Spec{
		Image: s.Image,
		// The first process must collect those that lost their parent, which
		// a test of market-radar needs.
		Command:      []string{"tini", "--", "sleep", "infinity"},
		Env:          env,
		User:         user,
		Writable:     []sandbox.Dir{{Path: Workspace, Size: limits.DiskMB << 20}, {Path: "/tmp", Size: tmpMB << 20}},
		Limits:       limits.sandbox(),
		PullPackages: pull,
		Lifetime:     lifetime,
	}
	for _, service := range s.Specification.Services {
		sidecar := sandbox.Sidecar{Name: service.Name,
			Image: service.Image, Env: service.Env, User: service.User, Limits: service.Limits.sandbox()}
		for _, dir := range slices.Sorted(maps.Keys(service.Writable)) {
			sidecar.Writable = append(sidecar.Writable, sandbox.Dir{Path: dir, Size: service.Writable[dir] << 20})
		}
		spec.Sidecars = append(spec.Sidecars, sidecar)
	}
	return spec
}

// files returns the paths and the contents of the files that the tools of the
// languages need, for writeFiles.
func files() (args []string) {
	for _, provider := range languages.All {
		if provider.Sandbox != nil {
			// The same with and without the mirror: a variable tells the difference.
			wanted := provider.Sandbox(language.Place{Home: home}).Files
			for _, name := range slices.Sorted(maps.Keys(wanted)) {
				args = append(args, name, wanted[name])
			}
		}
	}
	return args
}

// writeFiles ends a script that has the result of files as its arguments.
const writeFiles = `; while (($#)); do mkdir -p "$(dirname "$1")"; printf %s "$2" >"$1"; shift 2; done`

func (l Limits) sandbox() sandbox.Limits {
	return sandbox.Limits{CPU: l.CPU, Memory: l.MemoryMB << 20, Processes: l.Processes}
}

// Clock returns the variables that give a process the fixed date, or nothing
// when the specification wants the real one. The clock starts at noon and goes
// on; files get the same shift. It works for programs that ask the C library,
// so not for Go, and in Node not for the times of files.
func (s Snapshot) Clock(now time.Time) (map[string]string, error) {
	day := s.Specification.Date
	if day == "commit" {
		day = s.Day
	}
	if day == "real" {
		return nil, nil
	}
	start, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return nil, err
	}
	// Not FAKETIME_DONT_FAKE_MONOTONIC: with it, threads that wait for each other
	// sometimes miss the end, and a test of market-radar failed in half of its runs.
	return map[string]string{
		"LD_PRELOAD": "/usr/lib/x86_64-linux-gnu/faketime/libfaketimeMT.so.1",
		"FAKETIME":   fmt.Sprintf("%+d", int64(start.Add(12*time.Hour).Sub(now).Seconds())),
		"FAKE_UTIME": "1", // also when a program sets the time of a file
	}, nil
}

// Builder makes snapshots. It is a job of its own, and only a Publisher has a
// credential: that to write to the registry.
type Builder struct {
	// Provider must lead to the package mirror.
	Provider sandbox.Provider
	// Store is Images, for the Docker of the sandboxes, or a Publisher, for a
	// registry. Empty means Images of this machine, without the agent.
	Store Store
}

// Store keeps toolchains and snapshots where sandboxes can start them.
type Store interface {
	// toolchain returns the image with the toolchains of a specification.
	toolchain(ctx context.Context, spec Specification) (string, error)
	// agent returns the image of the agent that each snapshot gets, or empty.
	agent() string
	// snapshot puts the file with the dependencies in a new image, which is
	// the newest of its repository when latest is true, and returns its name.
	snapshot(ctx context.Context, toolchain string, snapshot Snapshot, latest bool, file *os.File) (string, error)
}

// Build makes a snapshot of a commit on the default branch; empty means its
// tip. What Install runs is code of others, so it runs in a sandbox that
// reaches nothing but the package mirror.
func (b Builder) Build(ctx context.Context, spec Specification, source *Source, commit string) (_ Snapshot, err error) {
	if b.Store == nil {
		b.Store = Images{}
	}
	snapshot := Snapshot{Specification: spec}
	if snapshot.Commit, err = source.Commit(ctx, commit); err != nil {
		return Snapshot{}, err
	}
	if snapshot.Day, err = source.day(ctx, snapshot.Commit); err != nil {
		return Snapshot{}, err
	}
	toolchain, err := b.Store.toolchain(ctx, spec)
	if err != nil {
		return Snapshot{}, err
	}
	snapshot.Toolchain, snapshot.Agent = toolchain, b.Store.agent()

	snapshot.Image = toolchain
	e := &Environment{provider: b.Provider, id: "build-" + strings.ToLower(rand.Text())[:16], snapshot: snapshot}
	lifetime := time.Duration(spec.TimeoutMinutes) * time.Minute * time.Duration(len(spec.Install)+1)
	if err := b.Provider.Create(ctx, e.id, snapshot.Sandbox(lifetime, true)); err != nil {
		return Snapshot{}, err
	}
	defer func() { err = errors.Join(err, e.Close(ctx)) }()
	if err := e.shell(ctx, nil, nil, "mkdir -p "+home+" "+Checkout+" "+results+writeFiles, files()...); err != nil {
		return Snapshot{}, err
	}
	archive, stop := source.reader(ctx, snapshot.Commit)
	defer stop()
	if err := e.Put(ctx, archive); err != nil {
		return Snapshot{}, err
	}
	if err := e.Install(ctx); err != nil {
		return Snapshot{}, err
	}

	file, err := os.CreateTemp("", "tada-environment-*.tar")
	if err != nil {
		return Snapshot{}, err
	}
	defer func() { err = errors.Join(err, file.Close(), os.Remove(file.Name())) }()
	hash := sha256.New()
	// The writable directory has a size, so more than that is an attack.
	out := &limited{to: io.MultiWriter(file, hash), left: 2 * spec.Limits.DiskMB << 20}
	args := []string{"tar", "-C", Workspace, "-cf", "-", "home"}
	for _, dir := range spec.Keep {
		args = append(args, "repo/"+dir)
	}
	if err := e.exec(ctx, nil, out, args...); err != nil {
		return Snapshot{}, fmt.Errorf("collect what was installed: %w", err)
	}
	if out.left < 0 {
		return Snapshot{}, errors.New("the dependencies are larger than the workspace")
	}
	snapshot.DependenciesSHA256 = hex.EncodeToString(hash.Sum(nil))
	snapshot.Image, err = b.Store.snapshot(ctx, toolchain, snapshot, snapshot.Commit == source.tip, file)
	return snapshot, err
}

// reader returns the files of a commit as a tar. Call stop when done with it.
func (s *Source) reader(ctx context.Context, commit string) (_ io.Reader, stop func()) {
	reader, writer := io.Pipe()
	go func() { writer.CloseWithError(s.Archive(ctx, commit, writer)) }()
	return reader, func() { _ = reader.Close() }
}

// limited passes on only so many bytes, and drops the rest, because output of
// a sandbox can be endless.
type limited struct {
	to   io.Writer
	left int64 // below zero when something was dropped
}

func (l *limited) Write(data []byte) (int, error) {
	if l.left >= 0 {
		l.left -= int64(len(data))
		if l.left >= 0 {
			return l.to.Write(data)
		}
	}
	return len(data), nil
}
