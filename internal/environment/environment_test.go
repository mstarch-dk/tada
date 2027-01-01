//go:build environment

// Run these tests with make environment-test. They need Docker and the
// internet, and use containers, networks and a package mirror of their own.
package environment

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/language"
	"tada/internal/language/languages"
	"tada/internal/sandbox"
	"tada/internal/sandbox/docker"
)

const alpine = "alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf"

func newProvider(t *testing.T) sandbox.Provider {
	t.Helper()
	runtime := cmp.Or(os.Getenv("SANDBOX_RUNTIME"), "runc")
	provider, err := docker.New(t.Context(), docker.Config{
		Namespace: os.Getenv("SANDBOX_NAMESPACE"), Runtime: runtime, RequireGVisor: runtime != "runc",
		Image: os.Getenv("SANDBOX_IMAGE"), Network: os.Getenv("SANDBOX_NETWORK"),
		Services: map[string]docker.Service{sandbox.PackageMirror: {Port: 8080, Target: "package-mirror:8080"}},
	})
	require.NoError(t, err, "use make environment-test")
	t.Cleanup(func() {
		left, err := provider.List(context.Background())
		assert.NoError(t, err)
		assert.Empty(t, left, "left after the test")
		_, err = sandbox.Sweep(context.Background(), provider, func(string) bool { return false })
		assert.NoError(t, err)
	})
	return provider
}

// fixture returns the specification and the source of a fixture repository.
func fixture(t *testing.T, name string) (Specification, *Source) {
	t.Helper()
	spec, err := Load(name)
	require.NoError(t, err)
	source, err := Fetch(t.Context(), t.TempDir(), spec, filepath.Join(os.Getenv("FIXTURES"), name))
	require.NoError(t, err)
	return spec, source
}

func build(t *testing.T, provider sandbox.Provider, spec Specification, source *Source, commit string) Snapshot {
	t.Helper()
	spec.Name = "test-" + spec.Name // or it would be the latest of the real one
	snapshot, err := Builder{Provider: provider}.Build(t.Context(), spec, source, commit)
	require.NoError(t, err)
	t.Cleanup(func() {
		out, err := exec.Command("docker", "image", "rm", "--force", snapshot.Image).CombinedOutput()
		assert.NoError(t, err, string(out))
	})
	return snapshot
}

func start(t *testing.T, provider sandbox.Provider, id string, snapshot Snapshot, source *Source, pull bool) *Environment {
	t.Helper()
	files, stop := source.reader(t.Context(), snapshot.Commit)
	defer stop()
	e, err := Start(t.Context(), provider, id, snapshot, files, 10*time.Minute, pull)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, e.Close(context.Background())) })
	return e
}

func succeeds(t *testing.T, e *Environment, command string) bool {
	t.Helper()
	result, err := e.Run(t.Context(), command)
	require.NoError(t, err)
	t.Logf("%s: %d %s", command, result.ExitCode, strings.TrimSpace(result.Output))
	return result.ExitCode == 0
}

// TestSnapshot builds one with a job that looks for what it must not have.
func TestSnapshot(t *testing.T) {
	provider := newProvider(t)
	spec, source := fixture(t, "go-stockroom")
	const canary = "canary-5d1c"
	t.Setenv("GITHUB_TOKEN", canary)
	t.Setenv("DATABASE_URL", canary)
	spec.Install = append(spec.Install,
		"! (env; cat /proc/*/environ /proc/*/cmdline; cat /run/secrets/* ~/.docker/config.json) 2>/dev/null | grep -a 'canary-5d''1c'",
		"curl -sf --max-time 10 http://package-mirror:8080/healthz",
		"! curl -s --max-time 5 https://proxy.golang.org",
	)
	snapshot := build(t, provider, spec, source, "")

	// The hash fits the manifest of a run, and finds the same snapshot again.
	require.Regexp(t, `^[0-9a-f]{64}$`, snapshot.SHA256())
	opened, err := Images{}.Open(t.Context(), "sha256:"+snapshot.SHA256())
	require.NoError(t, err)
	require.Equal(t, snapshot, opened)
	latest, err := Images{}.Latest(t.Context(), snapshot.Specification.Name)
	require.NoError(t, err)
	require.Equal(t, snapshot, latest)
	_, err = Images{}.Latest(t.Context(), "never-built")
	require.ErrorIs(t, err, ErrNoSnapshot)

	// The agent comes along on request, and a run cannot change it.
	image := "tada-environment-test:agent-" + os.Getenv("SANDBOX_NAMESPACE")
	agent := exec.Command("docker", "build", "--quiet", "--tag", image, "-")
	agent.Stdin = strings.NewReader("FROM " + alpine + "\nRUN mkdir -p /opt/tada && echo agent >/opt/tada/x && chmod -R 777 /opt/tada\n")
	out, err := agent.CombinedOutput()
	require.NoError(t, err, string(out))
	t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", "--force", image).Run() })
	with, err := Builder{Provider: provider, Store: Images{Agent: image}}.Build(t.Context(), snapshot.Specification, source, "")
	require.NoError(t, err)
	t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", "--force", with.Image).Run() })
	e := start(t, provider, "agent", with, source, false)
	require.True(t, succeeds(t, e, "grep agent /opt/tada/x && ! touch /opt/tada/x && ! rm /opt/tada/x"))

	// The files of a commit wait for a sandbox that starts slowly.
	files, stop := source.reader(t.Context(), snapshot.Commit)
	defer stop()
	time.Sleep(6 * time.Second)
	_, err = io.Copy(io.Discard, files)
	require.NoError(t, err)

	// Another specification gives another hash, also with the same files. And
	// an older commit does not replace the latest snapshot.
	spec.TimeoutMinutes++
	first, err := source.git(t.Context(), "rev-list", "--max-parents=0", source.tip)
	require.NoError(t, err)
	changed := build(t, provider, spec, source, "")
	require.NotEqual(t, snapshot.SHA256(), changed.SHA256())
	old := build(t, provider, spec, source, strings.TrimSpace(string(first)))
	require.NotEqual(t, changed.Commit, old.Commit)
	latest, err = Images{}.Latest(t.Context(), snapshot.Specification.Name)
	require.NoError(t, err)
	require.Equal(t, changed, latest)

	// A commit on a scratch branch, even one that was made from main.
	out, err = exec.Command("git", "-C", filepath.Join(os.Getenv("FIXTURES"), "go-stockroom"), "rev-parse", "feature/tab-separated-report").Output()
	require.NoError(t, err)
	_, err = Builder{Provider: provider}.Build(t.Context(), spec, source, strings.TrimSpace(string(out)))
	require.ErrorContains(t, err, "not on the default branch")

	// A failed installation gives no snapshot, and newProvider checks that it
	// leaves nothing.
	spec.Install = []string{"echo reason; exit 3"}
	_, err = Builder{Provider: provider}.Build(t.Context(), spec, source, "")
	require.ErrorContains(t, err, "reason")
}

// TestLatestWhileItIsReplaced looks for a snapshot while builds of the same commit
// move its tag from image to image, and withdraws it at the end.
func TestLatestWhileItIsReplaced(t *testing.T) {
	spec, err := Load("go-stockroom")
	require.NoError(t, err)
	spec.Name = "test-moving-" + os.Getenv("SANDBOX_NAMESPACE")
	commit := strings.Repeat("c", 40)
	file, err := os.Create(filepath.Join(t.TempDir(), "dependencies.tar"))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, file.Close()) })
	var built []string
	t.Cleanup(func() {
		if len(built) > 0 {
			out, err := exec.Command("docker", append([]string{"image", "rm", "--force"}, built...)...).CombinedOutput()
			assert.NoError(t, err, string(out))
		}
	})
	replace := func() error {
		image, err := Images{}.snapshot(t.Context(), alpine, Snapshot{Specification: spec, Commit: commit, Day: strconv.Itoa(len(built))}, true, file)
		if err == nil {
			built = append(built, image)
		}
		return err
	}
	require.NoError(t, replace())

	const builds = 20
	done := make(chan error, 1)
	go func() {
		var err error
		for n := 0; n < builds && err == nil; n++ {
			err = replace()
		}
		done <- err
	}()
	looks := 0
	for building := true; building; looks++ {
		_, err := Images{}.Latest(t.Context(), spec.Name)
		assert.NoError(t, err)
		_, err = Images{}.At(t.Context(), spec.Name, commit)
		assert.NoError(t, err)
		select {
		case err := <-done:
			require.NoError(t, err)
			building = false
		default:
		}
	}
	t.Logf("%d looks during %d builds", looks, builds)
	latest, err := Images{}.Latest(t.Context(), spec.Name)
	require.NoError(t, err)
	require.Equal(t, built[len(built)-1], latest.Image)

	// The ones that it replaced are still there, and do not come back.
	out, err := exec.Command("docker", "image", "rm", "--force", latest.Image).CombinedOutput()
	require.NoError(t, err, string(out))
	built = built[:len(built)-1]
	_, err = Images{}.Latest(t.Context(), spec.Name)
	require.ErrorIs(t, err, ErrNoSnapshot)
	_, err = Images{}.At(t.Context(), spec.Name, commit)
	require.ErrorIs(t, err, ErrNoSnapshot)
}

// TestCachesAreReadOnly lets one run attack the caches, and looks for the
// damage in the next.
func TestCachesAreReadOnly(t *testing.T) {
	provider := newProvider(t)
	spec, source := fixture(t, "go-postgres-ledger")
	snapshot := build(t, provider, spec, source, "")

	const module = "$HOME/go/pkg/mod/github.com/jackc/pgx/v5@v5.13.0/conn.go"
	intact := "echo '" + snapshot.DependenciesSHA256 + "  " + dependencies + "' | sha256sum --check"
	first := start(t, provider, "first", snapshot, source, false)
	require.True(t, succeeds(t, first, intact))
	for _, attack := range []string{"echo x >>" + dependencies, "rm -f " + dependencies, "chmod 777 " + dependencies, "mv " + dependencies + " /tmp", "touch /marker"} {
		assert.False(t, succeeds(t, first, attack), attack)
	}
	// Its own copy it may change; that is what makes it attractive.
	require.True(t, succeeds(t, first, "chmod -R u+w ~/go && echo 'func init() { panic(1) }' >>"+module+" && touch ~/marker "+Workspace+"/marker"))
	require.True(t, succeeds(t, first, "! go test ./..."), "the attack must work in its own run, or this proves nothing")

	// A worker that restarts prepares again, and the run keeps its changes.
	require.NoError(t, Prepare(t.Context(), provider, "first", snapshot))
	require.True(t, succeeds(t, first, "grep 'panic(1)' "+module+" && test -e ~/marker"))

	second := start(t, provider, "second", snapshot, source, false)
	require.True(t, succeeds(t, second, intact))
	require.True(t, succeeds(t, second, "HOME=/tmp/agent go build ./..."), "an agent has another home directory")
	require.True(t, succeeds(t, second, "! test -e ~/marker && ! test -e "+Workspace+"/marker && go mod verify"))
	_, outcomes, err := second.Test(t.Context(), spec.Tests[0])
	require.NoError(t, err)
	require.Equal(t, 3, len(slices.DeleteFunc(slices.Collect(maps.Values(outcomes)), func(o Outcome) bool { return o != Passed })), "the tests also use the service")
}

// TestNewPackage changes a dependency, as a run with the right to pull may.
func TestNewPackage(t *testing.T) {
	provider := newProvider(t)
	spec, source := fixture(t, "node-invoicing")
	snapshot := build(t, provider, spec, source, "")
	const add = "npm install --no-fund left-pad@1.3.0"
	without := start(t, provider, "without", snapshot, source, false)
	require.False(t, succeeds(t, without, add))
	// The files of the providers are there, whether the run may pull or not.
	for _, provider := range languages.All {
		if provider.Sandbox == nil {
			continue
		}
		for name, content := range provider.Sandbox(language.Place{Home: home}).Files {
			got, ok, err := without.Read(t.Context(), name)
			require.NoError(t, err)
			require.True(t, ok, name)
			require.Equal(t, content, string(got))
		}
	}
	with := start(t, provider, "with", snapshot, source, true)
	require.True(t, succeeds(t, with, add))
	require.True(t, succeeds(t, with, "rm -rf node_modules"))
	require.NoError(t, with.Install(t.Context()))
	require.True(t, succeeds(t, with, "test -d node_modules/left-pad"))

	// Results that are missing, or that were there before, are a failure.
	// Links and pipes in a directory are no reports.
	const one = `mkdir -p "$RESULTS/part"; echo '<testsuite><testcase name="a"/><testcase name="b"/></testsuite>' >"$RESULTS/part/one.xml"; `
	for _, run := range []string{
		`true || echo "$RESULTS"`, `echo '<testsuites/>' >"$RESULTS"`, `mkdir "$RESULTS"`,
		one + `echo '<testsuites/>' >"$RESULTS/two.xml"`,
		`mkdir "$RESULTS" && cd "$RESULTS" && echo '<testsuite><testcase name="a"/></testsuite>' >one && ln -s one link.xml && mkfifo pipe.xml`,
	} {
		result, outcomes, err := with.Test(t.Context(), Tests{Run: run, Results: JUnit})
		require.NoError(t, err)
		require.NotZero(t, result.ExitCode, run)
		require.Empty(t, outcomes, run)
	}
	result, outcomes, err := with.Test(t.Context(), Tests{Results: JUnit, Run: one +
		`echo '<testsuite><testcase name="a"><failure/></testcase></testsuite>' >"$RESULTS/two.xml"; echo log >"$RESULTS/two.txt"`})
	require.NoError(t, err)
	require.Zero(t, result.ExitCode, result.Output)
	require.Equal(t, Outcomes{"a": Failed, "b": Passed}, outcomes)

	// A part that cannot be read. After it nothing works here, so it comes last.
	result, outcomes, err = with.Test(t.Context(), Tests{Run: one + `cp "$RESULTS/part/one.xml" "$RESULTS"; chmod 0 "$RESULTS/part"`, Results: JUnit})
	require.NoError(t, err)
	require.NotZero(t, result.ExitCode)
	require.Contains(t, result.Output, "missing or too large")
	require.Empty(t, outcomes)
}

// TestTwoLanguages works on a repository with two build roots and a service. One
// of its commands leaves a report for each test project.
func TestTwoLanguages(t *testing.T) {
	provider := newProvider(t)
	spec, source := fixture(t, "dotnet-node-bookings")
	snapshot := build(t, provider, spec, source, "")
	e := start(t, provider, "two", snapshot, source, false)

	// Everything comes from the snapshot, also for an agent, which has another home
	// directory. And nothing waits in memory for the next build.
	require.True(t, succeeds(t, e, "mkdir /tmp/agent && HOME=/tmp/agent make build"))
	require.True(t, succeeds(t, e, `! ps -eo args | grep -E "^[^ ]*(dotnet|VBCSCompiler) "`))
	all := Outcomes{}
	for _, tests := range spec.Tests {
		result, outcomes, err := e.Test(t.Context(), tests)
		require.NoError(t, err)
		require.Zero(t, result.ExitCode, result.Output)
		maps.Copy(all, outcomes)
	}
	require.Len(t, all, 23)
	for _, name := range []string{
		"Bookings.Tests.BookingTests.Can_last_up_to_eight_hours(hours: 8.5, expected: False)", "Bookings.Tests.BookingTests.Title: A booking needs a title",
		"Bookings.Database.Tests.BookingStoreTests.Lists_a_room_in_order", "test.period names the day once",
	} {
		require.Equal(t, Passed, all[name], "%s in %v", name, all)
	}

	// Another version than the snapshot has cannot come, and no newer one takes its place.
	require.False(t, succeeds(t, e, `cp -r api /tmp/api && cd /tmp/api && sed -i /TreatWarningsAsErrors/d Directory.Build.props && sed -i '/Npgsql/s/Version="[^"]*"/Version="10.0.2"/' src/Bookings/Bookings.csproj && dotnet restore`))

	// One project crashes. The good report of the other does not hide it.
	require.True(t, succeeds(t, e, `echo 'public class Ends { [Xunit.Fact] public void Early() => System.Environment.Exit(0); }' >api/tests/Bookings.Tests/Ends.cs`))
	result, outcomes, err := e.Test(t.Context(), spec.Tests[0])
	require.NoError(t, err)
	require.NotZero(t, result.ExitCode)
	require.Contains(t, result.Output, "results of the tests: The active test run was aborted")
	require.Empty(t, outcomes)
}

func TestFixedDate(t *testing.T) {
	provider := newProvider(t)
	spec, source := fixture(t, "node-invoicing")
	spec.Date = "commit"
	spec.Toolchains["python"] = "3.14" // the fixed date is for it too
	snapshot := build(t, provider, spec, source, "")
	e := start(t, provider, "date", snapshot, source, false)
	require.Equal(t, "2026-01-03", snapshot.Day)
	for _, command := range []string{
		`test "$(date -u +%F)" = 2026-01-03`,
		`test "$("$(uv python find 3.14)" -c 'import datetime; print(datetime.date.today())')" = 2026-01-03`,
		`test "$(node -p 'new Date().toISOString().slice(0, 10)')" = 2026-01-03`,
		// A new file is as old as it would be on that day, and time goes on.
		`touch /tmp/x && test "$(stat -c %y /tmp/x | cut -c 1-10)" = 2026-01-03`,
		`before=$(date +%s); sleep 2; test $(($(date +%s) - before)) -ge 2`,
	} {
		assert.True(t, succeeds(t, e, command), command)
	}
}

// TestReadiness finds the seeded flaky test and a seeded secret.
func TestReadiness(t *testing.T) {
	provider := newProvider(t)
	spec, source := fixture(t, "go-stockroom")
	snapshot := build(t, provider, spec, source, "")
	assessment := Assessment{Provider: provider, Runtime: "test", Gitleaks: os.Getenv("GITLEAKS")}
	report, err := assessment.Assess(t.Context(), snapshot, source)
	require.NoError(t, err)
	require.Equal(t, []string{"example.com/stockroom/internal/supplier.TestFetchFromBusySupplier"}, report.Flaky())
	require.Empty(t, report.Failing())
	require.True(t, report.AgentsMD)
	require.NotEmpty(t, report.Files.Languages)
	require.Equal(t, KnownFailures, report.Verdict())

	// The history counts, not only the last version, and the repository cannot
	// make an exception for itself. The key is made here, so it is nowhere in tada.
	key := "AKIA" + "Z7QWERTXYUIOPLKJ"
	dir, git := repository(t, map[string]string{
		"config":         "aws_key = \"" + key + "\" # gitleaks:allow\n",
		".gitleaks.toml": "[allowlist]\npaths = ['.*']\n",
	})
	git("rm", "--quiet", "config")
	git("commit", "--quiet", "--message=second")
	leaking := fetch(t, dir)
	found, err := committedSecrets(t.Context(), os.Getenv("GITLEAKS"), leaking, leaking.tip)
	require.NoError(t, err)
	require.Len(t, found, 1)
	require.NotContains(t, fmt.Sprintf("%+v", found[0]), key) // nor does the report show it
}
