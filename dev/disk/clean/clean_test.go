package clean

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var noon = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

// fake is a machine with a Docker that answers from a list and writes down
// what it was asked to do.
type fake struct {
	*Machine
	out     *bytes.Buffer
	free    []uint64 // the last one stays
	calls   []string
	answers map[string]string // by the start of the command
	fails   string            // the start of a command that fails
}

func machine(t *testing.T) *fake {
	t.Helper()
	f := &fake{out: &bytes.Buffer{}, free: []uint64{500 * GB}, answers: map[string]string{
		"docker system df":     "Images|38GB\nLocal Volumes|70GB\nBuild Cache|85.95GB\n",
		"docker image ls":      "tada:35536cc4ab16\ntada-worker:35536cc4ab16\ntada-worker:kind\ntada:aaaaaaaaaaaa\ntada:bbbbbbbbbbbb\ncms-api:35536cc4ab16\ntada-environment:35536cc4ab16\nlocalhost:5001/tada:35536cc4ab16\n<none>:<none>\n",
		"docker image inspect": "sha256:1|\"2026-12-23T22:32:30.49+01:00\"|[\"tada:35536cc4ab16\",\"other:35536cc4ab16\"]\nsha256:2|\"2026-12-23T22:32:30.49+01:00\"|[\"tada-worker:35536cc4ab16\"]\nsha256:3|\"2026-12-29T22:32:30.49+01:00\"|[\"tada:aaaaaaaaaaaa\"]\nsha256:4|\"2026-12-20T22:32:30.49+01:00\"|[\"tada:bbbbbbbbbbbb\"]\n",
		"docker ps --all":      "c1\nc2\n",
		"docker inspect":       "sha256:4\nsha256:9\n",
		"docker ps --filter":   "tada-control-plane\ntada-worker\n",
		"docker exec tada-control-plane crictl imagefsinfo": `{"status":{"imageFilesystems":[{"usedBytes":{"value":"2000000000"}}]}}`,
		"docker exec tada-worker crictl imagefsinfo":        `{"status":{"imageFilesystems":[{"usedBytes":{"value":"19000000000"}}]}}`,
	}}
	f.Machine = &Machine{
		out: f.out, state: t.TempDir(), goCache: t.TempDir(), goLimit: 40 * GB, dockerLimit: 40 * GB, least: Least,
		now: func() time.Time { return noon },
		left: func() (space, error) {
			free := f.free[0]
			if len(f.free) > 1 {
				f.free = f.free[1:]
			}
			return space{free, "a disk"}, nil
		},
		run: func(_ context.Context, name string, args ...string) (string, error) {
			call := strings.Join(append([]string{name}, args...), " ")
			f.calls = append(f.calls, call)
			if f.fails != "" && strings.HasPrefix(call, f.fails) {
				return "", errors.New("broken")
			}
			for start, answer := range f.answers {
				if strings.HasPrefix(call, start) {
					return answer, nil
				}
			}
			return "", nil
		},
	}
	return f
}

// changes are the commands that delete something.
func (f *fake) changes() []string {
	found := slices.DeleteFunc(slices.Clone(f.calls), func(call string) bool {
		return !strings.Contains(call, "prune") && !strings.Contains(call, " rm")
	})
	slices.Sort(found)
	return found
}

func (f *fake) entry(t *testing.T, name string, kilobytes int, age time.Duration) string {
	t.Helper()
	path := filepath.Join(f.goCache, name)
	file := path
	if strings.HasPrefix(filepath.Base(name), "program") {
		require.NoError(t, os.MkdirAll(path, 0o755))
		file = filepath.Join(path, "tool")
	}
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
	require.NoError(t, os.WriteFile(file, bytes.Repeat([]byte("x"), kilobytes*1024), 0o644))
	require.NoError(t, os.Chtimes(path, noon.Add(-age), noon.Add(-age)))
	return path
}

func TestGoCacheLosesTheOldestFirst(t *testing.T) {
	f := machine(t)
	oldest := f.entry(t, "00/program-d", 400, 50*time.Hour)
	old := f.entry(t, "ff/b-a", 400, 40*time.Hour)
	middle := f.entry(t, "0a/c-d", 400, 20*time.Hour)
	fresh := f.entry(t, "0a/d-d", 400, time.Hour)
	foreign := f.entry(t, "0a/notes.txt", 400, 90*time.Hour)
	outside := f.entry(t, "fuzz/x-d", 400, 90*time.Hour)

	f.Dry = true
	_, err := f.trimGo(1200 * 1024)
	require.NoError(t, err)
	require.DirExists(t, oldest, "a dry run deletes nothing")
	f.Dry = false

	_, err = f.trimGo(1200 * 1024) // 1600 kB and a little, down to 900
	require.NoError(t, err)
	require.NoDirExists(t, oldest)
	require.NoFileExists(t, old)
	for _, stays := range []string{middle, fresh, foreign, outside} {
		require.FileExists(t, stays)
	}

	said, err := f.trimGo(1000)
	require.NoError(t, err)
	require.NoFileExists(t, middle)
	require.FileExists(t, fresh, "in use in the last 3 hours")
	require.Contains(t, said, "last 3 hours")
}

func TestOnlyOldThingsOfTadaGo(t *testing.T) {
	f := machine(t)
	require.NoError(t, f.Clean(t.Context()), f.out)
	require.Equal(t, []string{
		"docker buildx prune --builder default --force --max-used-space 40000000000",
		"docker exec tada-worker crictl rmi --prune",
		"docker image rm tada-worker:35536cc4ab16",
		"docker image rm tada:35536cc4ab16",
	}, f.changes())
	log, err := os.ReadFile(filepath.Join(f.state, "disk.log"))
	require.NoError(t, err)
	require.Equal(t, 1, strings.Count(string(log), "\n"))
}

func TestDryRunChangesNothing(t *testing.T) {
	f := machine(t)
	f.Dry = true
	require.NoError(t, f.Clean(t.Context()))
	require.Empty(t, f.changes())
	require.Contains(t, f.out.String(), "would delete 2 of 4")
	left, err := os.ReadDir(f.state)
	require.NoError(t, err)
	require.Empty(t, left)
}

func TestAFailedStepDoesNotStopTheOthers(t *testing.T) {
	f := machine(t)
	f.fails = "docker image ls"
	require.ErrorContains(t, f.Clean(t.Context()), "old images of tada: broken")
	require.Len(t, f.changes(), 2)
	require.Contains(t, f.out.String(), "FAILED")
}

func TestKindIsLeftAloneWhileInUse(t *testing.T) {
	f := machine(t)
	unlock, taken, err := f.lock("kind", false)
	require.NoError(t, err)
	require.True(t, taken)
	require.NoError(t, f.Clean(t.Context()))
	require.Contains(t, f.out.String(), "the cluster is in use")
	require.NotContains(t, strings.Join(f.calls, "\n"), "crictl rmi")
	unlock()
	require.NoError(t, f.Clean(t.Context()))
	require.Contains(t, strings.Join(f.calls, "\n"), "crictl rmi")
}

func TestGuard(t *testing.T) {
	for _, tt := range []struct {
		name          string
		free          []uint64
		cleans, stops bool
	}{
		{"enough", []uint64{Low}, false, false},
		{"low, and better afterwards", []uint64{40 * GB, 40 * GB, 90 * GB}, true, false},
		{"low, but it can start", []uint64{40 * GB}, true, false},
		{"too little", []uint64{10 * GB}, true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := machine(t)
			f.free = tt.free
			err := f.Guard(t.Context())
			if tt.stops {
				require.ErrorContains(t, err, "only 10.0 GB left on a disk")
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tt.cleans, slices.Contains(f.calls, "docker buildx prune --builder default --force --max-used-space 10000000000"))
		})
	}
}

func TestLogStaysShort(t *testing.T) {
	f := machine(t)
	for i := range logLines + 5 {
		require.NoError(t, f.log(fmt.Sprint("line ", i)))
	}
	log, err := os.ReadFile(filepath.Join(f.state, "disk.log"))
	require.NoError(t, err)
	require.Equal(t, logLines, strings.Count(string(log), "\n"))
	require.Contains(t, string(log), fmt.Sprint("line ", logLines+4))
}

func TestSettings(t *testing.T) {
	t.Setenv("TADA_GO_CACHE_GB", "15")
	limit, err := setting("TADA_GO_CACHE_GB")
	require.NoError(t, err)
	require.EqualValues(t, 15*GB, limit)
	t.Setenv("TADA_GO_CACHE_GB", "-1")
	_, err = setting("TADA_GO_CACHE_GB")
	require.Error(t, err)
}

func TestTimerProblem(t *testing.T) {
	answers := map[string]string{"is-active": "active\n", "version": Version() + "\n"}
	ask := func(_ string, args ...string) (string, error) {
		for _, arg := range args {
			if answer, found := answers[arg]; found {
				return answer, nil
			}
		}
		return "", errors.New("exit status 1")
	}
	require.Empty(t, TimerProblem(ask))
	answers["version"] = "older"
	require.Contains(t, TimerProblem(ask), "another version")
	answers["is-failed"] = "failed\n"
	require.Contains(t, TimerProblem(ask), "last clean-up failed")
	delete(answers, "is-active")
	require.Contains(t, TimerProblem(ask), "not installed")
}

// Go reads its cache while the clean-up deletes from it.
func TestGoBuildsWhileItsCacheIsTrimmed(t *testing.T) {
	cache, project := t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(project, "go.mod"), []byte("module small\n\ngo 1.27\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(project, "main.go"), []byte("package main\n\nimport \"strings\"\n\nfunc main() { println(strings.ToUpper(\"a\")) }\n"), 0o644))
	build := func() error {
		cmd := exec.Command("go", "build", "-o", filepath.Join(project, "small"), ".")
		cmd.Dir = project
		cmd.Env = append(os.Environ(), "GOCACHE="+cache, "GOFLAGS=")
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("%w: %s", err, out)
		}
		return nil
	}
	require.NoError(t, build())
	// Half of it is old, as after a day of work elsewhere.
	entries, err := goEntries(cache)
	require.NoError(t, err)
	old := time.Now().Add(-24 * time.Hour)
	for i, one := range entries {
		if i%2 == 0 {
			require.NoError(t, os.Chtimes(one.path, old, old))
		}
	}
	m := &Machine{goCache: cache, now: time.Now}
	done := make(chan error, 1)
	go func() { done <- build() }()
	_, err = m.trimGo(0)
	require.NoError(t, err)
	require.NoError(t, <-done)
	after, err := goEntries(cache)
	require.NoError(t, err)
	require.NotEmpty(t, after)
	require.NoError(t, build())
}
