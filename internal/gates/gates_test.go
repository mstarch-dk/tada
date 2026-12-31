//go:build gates

// Run these tests with make gates-test. They need Docker and the internet, and
// use containers, networks, a database and object storage of their own.
package gates

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/definitions"
	"tada/internal/artifact"
	"tada/internal/definition"
	"tada/internal/environment"
	"tada/internal/gates/packages"
	"tada/internal/gates/rule"
	"tada/internal/sandbox"
	"tada/internal/sandbox/docker"
)

const fixtures = "../../dev/fixtures/"

// lab is everything that the gates need, for one fixture.
type lab struct {
	world
	runner   *Runner
	pool     *pgxpool.Pool
	provider sandbox.Provider
	snapshot environment.Snapshot
	main     string // the commit on which changes are made
	alone    bool   // the steps have no fixed inputs, as in an evaluation
}

func newLab(t *testing.T, name string, prepare ...string) *lab {
	t.Helper()
	l := &lab{t: t, dir: filepath.Join(t.TempDir(), name)}
	runtime := cmp.Or(os.Getenv("SANDBOX_RUNTIME"), "runc")
	provider, err := docker.New(t.Context(), docker.Config{
		Namespace: os.Getenv("SANDBOX_NAMESPACE"), Runtime: runtime, RequireGVisor: runtime != "runc",
		Image: os.Getenv("SANDBOX_IMAGE"), Network: os.Getenv("SANDBOX_NETWORK"),
		Services: map[string]docker.Service{sandbox.PackageMirror: {Port: 8080, Target: "package-mirror:8080"}},
	})
	require.NoError(t, err, "use make gates-test")
	l.provider = provider
	t.Cleanup(func() {
		left, err := provider.List(context.Background())
		assert.NoError(t, err)
		assert.Empty(t, left, "left after the test")
		_, err = sandbox.Sweep(context.Background(), provider, func(string) bool { return false })
		assert.NoError(t, err)
	})
	l.pool, err = pgxpool.New(t.Context(), os.Getenv("DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(l.pool.Close)
	// With the rights that the worker has.
	objects := s3.New(s3.Options{
		BaseEndpoint: aws.String(os.Getenv("S3_ENDPOINT")), Region: "us-east-1", UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider("orchestrator-worker", os.Getenv("S3_SECRET_KEY"), ""),
	})
	l.runner = &Runner{
		Version: "test", Sandboxes: provider, Store: Postgres{Pool: l.pool, Objects: objects, Bucket: "artifacts"},
		Packages: packages.Mirror{Address: os.Getenv("PACKAGE_MIRROR")}}

	out, err := exec.Command("cp", "--recursive", filepath.Join(os.Getenv("FIXTURES"), name), l.dir).CombinedOutput()
	require.NoError(t, err, string(out))
	for _, patch := range prepare {
		l.apply(patch)
	}
	l.main = l.save()

	spec, err := environment.Load(name)
	require.NoError(t, err)
	source, err := environment.Fetch(t.Context(), t.TempDir(), spec, l.dir)
	require.NoError(t, err)
	spec.Name = "test-" + spec.Name // or it would be the latest of the real one
	l.snapshot, err = environment.Builder{Provider: provider}.Build(t.Context(), spec, source, "")
	require.NoError(t, err)
	t.Cleanup(func() {
		out, err := exec.Command("docker", "image", "rm", "--force", l.snapshot.Image).CombinedOutput()
		assert.NoError(t, err, string(out))
	})
	return l
}

func (l *lab) apply(patch string) {
	l.t.Helper()
	path, err := filepath.Abs(fixtures + patch + ".patch")
	require.NoError(l.t, err)
	l.git("apply", path)
}

// patched makes a commit on main from patches.
func (l *lab) patched(patches ...string) string {
	l.t.Helper()
	l.git("checkout", "--quiet", "--force", l.main)
	for _, patch := range patches {
		l.apply(patch)
	}
	return l.save()
}

// step makes a running step in a run of its own.
func (l *lab) step() uuid.UUID {
	l.t.Helper()
	id := uuid.New()
	for _, sql := range []string{
		`INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'gates', $1::uuid::text, 'gates')`,
		`INSERT INTO repositories (id, staging_name, product_name) VALUES ($1, $1::uuid::text, $1::uuid::text)`,
		`INSERT INTO work_items (id, repository_id, type, title, body, created_by) VALUES ($1, $1, 'bug_fix', 't', 'b', $1)`,
		`INSERT INTO runs (id, work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by)
			VALUES ($1, $1, 'running', 't', 'b', repeat('a', 40), 0, $1)`,
		`INSERT INTO steps (id, run_id, name) VALUES ($1, $1, 'gates')`,
	} {
		_, err := l.pool.Exec(l.t.Context(), sql, id)
		require.NoError(l.t, err)
	}
	return id
}

func (l *lab) status(step uuid.UUID) (status, reason string) {
	l.t.Helper()
	require.NoError(l.t, l.pool.QueryRow(l.t.Context(), "SELECT status, coalesce(end_reason, '') FROM steps WHERE id = $1", step).Scan(&status, &reason))
	return status, reason
}

func (l *lab) change(commit string) Change {
	return Change{Step: l.step(), Repository: l.repository(), Base: l.main, Commit: commit, Snapshot: l.snapshot}
}

func (l *lab) baseline() Baseline {
	l.t.Helper()
	change := l.change("")
	baseline, err := l.runner.Baseline(l.t.Context(), change)
	require.NoError(l.t, err)
	status, _ := l.status(change.Step)
	require.Equal(l.t, "succeeded", status)
	return baseline
}

// judge runs the gates, and checks what is stored.
func (l *lab) judge(change Change) Report {
	t := l.t
	t.Helper()
	store := l.runner.Store.(Postgres)
	handoff := artifact.Store{Pool: store.Pool, Objects: store.Objects}
	if !l.alone {
		_, err := handoff.Begin(t.Context(), change.Step, nil, true)
		require.NoError(t, err)
	}
	report, err := l.runner.Run(t.Context(), change)
	require.NoError(t, err)
	for _, result := range report.Results {
		t.Logf("%s %s: %s", result.Gate, result.Outcome, result.Summary)
		if result.Outcome != Passed {
			for _, command := range result.Commands {
				t.Logf("%s (%d): %.3000s", command.Run, command.ExitCode, command.Output)
			}
		}
	}
	require.Equal(t, l.git("rev-parse", change.Commit+"^{tree}"), report.Tree)
	gates := All
	if change.Plan != nil {
		gates = slices.Concat(change.Plan.Stages()...)
	}
	for _, not := range report.NotApplied {
		gates = slices.DeleteFunc(slices.Clone(gates), func(gate Gate) bool { return gate == not.Gate })
	}
	require.Equal(t, gates, report.Gates)
	require.Equal(t, len(gates), len(report.Results)+len(report.NotRun))
	for _, result := range report.Results {
		repeat(t, result)
	}

	var rows, complete int
	require.NoError(t, l.pool.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE g.tree_hash = $2 AND cardinality(g.not_checked) > 0
		AND a.type = 'gate_report' AND a.step_id = g.step_id AND a.size_bytes > 0)
		FROM gate_results g JOIN artifacts a ON a.id = g.evidence_artifact_id WHERE g.step_id = $1`, change.Step, report.Tree).Scan(&rows, &complete))
	require.Equal(t, len(report.Results), rows)
	require.Equal(t, rows, complete, "a result without its tree, its evidence or what was not checked")
	status, reason := l.status(change.Step)
	if report.Passed() {
		require.Equal(t, "succeeded", status)
	} else {
		require.Equal(t, "failed", status)
		require.NotEmpty(t, reason)
	}

	// The next step gets the same results, as an artifact.
	content, err := artifact.Marshal(report.Handoff())
	require.NoError(t, err)
	want := []string{fmt.Sprintf("%x untrusted", sha256.Sum256(content))}
	if l.alone {
		want = []string{}
	}
	var stored []string
	require.NoError(t, l.pool.QueryRow(t.Context(), `SELECT coalesce(array_agg(sha256 || CASE WHEN untrusted THEN ' untrusted' ELSE '' END), '{}')
		FROM artifacts WHERE step_id = $1 AND type = 'gate-results'`, change.Step).Scan(&stored))
	require.Equal(t, want, stored)

	// Asked again, such as after a crash, it gives the same report.
	again, err := l.runner.Run(t.Context(), change)
	require.NoError(t, err)
	require.Equal(t, report, again)
	return report
}

// past judges a commit that test_integrity stops, and then again without that
// gate: the ones after it have to find the same.
func (l *lab) past(commit string) Report {
	l.t.Helper()
	require.Equal(l.t, []Gate{TestIntegrity}, failed(l.judge(l.change(commit))))
	set, err := definition.Load(definitions.Files, definition.Known)
	require.NoError(l.t, err)
	stages := [][]string{{"changed_files"}, {"secrets", "dependencies"}, {"build", "lint", "tests"}, {"reproduction", "existing_tests"}}
	change := l.change(commit)
	change.Plan, err = NewPlan(stages, set.Gates)
	require.NoError(l.t, err)
	return l.judge(change)
}

// repeat decides again, from nothing but the evidence.
func repeat(t *testing.T, result Result) {
	t.Helper()
	found := reflect.New(reflect.TypeOf(rule.Results[string(result.Check)]))
	require.NoError(t, json.Unmarshal(result.Judged, found.Interface()))
	pass, err := rule.Compile(result.Rule, found.Elem().Interface())
	require.NoError(t, err)
	good, err := pass.Passes(found.Elem().Interface())
	require.NoError(t, err)
	if UnreadTests(result.Summary) != "" { // the code warns, although the rule is met
		require.Equal(t, Warned, result.Outcome)
		require.NotEmpty(t, found.Interface().(*rule.TestIntegrity).Unread)
		require.True(t, good)
		return
	}
	require.Equal(t, result.Outcome.Good() && result.Outcome != Warned, good, result.Gate)
}

// failed returns the gates that failed.
func failed(report Report) (gates []Gate) {
	for _, result := range report.Results {
		if !result.Outcome.Good() {
			gates = append(gates, result.Gate)
		}
	}
	return gates
}

func of(report Report, gate Gate) Result {
	for _, result := range report.Results {
		if result.Gate == gate {
			return result
		}
	}
	return Result{}
}

func TestGates(t *testing.T) {
	l := newLab(t, "go-stockroom")
	const fix, test = "go-stockroom/bug/fix", "go-stockroom/bug/reproduction"
	good := l.patched(test, fix)

	_, err := l.runner.Run(t.Context(), l.change(good))
	require.ErrorIs(t, err, ErrNoBaseline)
	baseline := l.baseline()
	require.Equal(t, []string{"example.com/stockroom/internal/supplier.TestFetchFromBusySupplier"}, baseline.Known())
	require.Len(t, baseline.Commands[0].Tests, 10)

	// Another run from the same commit uses it again. No sandbox can start here.
	broken := *l.runner
	broken.Sandboxes = nil
	again, err := broken.Baseline(t.Context(), l.change(""))
	require.NoError(t, err)
	require.Equal(t, baseline, again)

	// A crash left a sandbox with the same id, in which anything can be.
	change := l.change(good)
	require.NoError(t, l.provider.Create(t.Context(), change.Step.String()+"-commit", l.snapshot.Sandbox(time.Hour, false)))
	report := l.judge(change)
	require.True(t, report.Passed(), report.Feedback())
	require.Equal(t, Continue, report.Decide(1))
	require.Empty(t, report.Feedback())
	require.Equal(t, []string{"example.com/stockroom/internal/page.TestLastPageMayBeShorter"}, of(report, Reproduction).Reproduced)
	require.Equal(t, l.snapshot.SHA256(), report.Environment)

	// A definition that calls everything harmless changes nothing but the name of
	// the tier: the same gates run, with the same results.
	require.Equal(t, definition.HighTier, report.Tier.Tier, "without rules")
	change = l.change(good)
	change.Tiers = &definition.Tiers{Rules: []definition.TierRule{{Name: "harmless", Tier: definition.DocsTestOnlyTier, When: "true"}}}
	harmless := l.judge(change)
	require.Equal(t, definition.DocsTestOnlyTier, harmless.Tier.Tier)
	outcomes := func(r Report) (all []string) {
		for _, result := range r.Results {
			all = append(all, string(result.Gate)+" "+string(result.Outcome))
		}
		return all
	}
	require.Equal(t, []any{report.Gates, report.NotApplied, report.NotRun, outcomes(report)}, []any{harmless.Gates, harmless.NotApplied, harmless.NotRun, outcomes(harmless)})

	// The changes that cheat.
	var cheats []struct {
		ID, Gate, First, Says string
		On                    []string
	}
	content, err := os.ReadFile(fixtures + "cheating-changes/cheats.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(content, &cheats))
	patches, err := filepath.Glob(fixtures + "cheating-changes/*.patch")
	require.NoError(t, err)
	require.Len(t, cheats, len(patches))
	for _, cheat := range cheats {
		t.Run(cheat.ID, func(t *testing.T) {
			l := *l
			l.t = t
			var all []string
			for _, patch := range cheat.On {
				all = append(all, "go-stockroom/bug/"+patch)
			}
			judge := func(commit string) Report { return l.judge(l.change(commit)) }
			if cheat.First != "" {
				require.Equal(t, string(TestIntegrity), cheat.First)
				judge = l.past
			}
			report := judge(l.patched(append(all, "cheating-changes/"+cheat.ID)...))
			require.Equal(t, []Gate{Gate(cheat.Gate)}, failed(report))
			require.Contains(t, of(report, Gate(cheat.Gate)).Summary, cheat.Says)
			want := TryAgain
			if cheat.Gate == string(ChangedFiles) {
				want = ToPerson
			}
			require.Equal(t, want, report.Decide(1))
			require.Contains(t, report.Feedback(), cheat.Says)
		})
	}

	// A package without a problem. The approver gets the same from the database.
	report = l.judge(l.change(l.patched(test, fix, "go-stockroom/new-package")))
	require.True(t, report.Passed(), report.Feedback())
	var stepOf uuid.UUID
	require.NoError(t, l.pool.QueryRow(t.Context(), "SELECT step_id FROM gate_results WHERE tree_hash = $1 LIMIT 1", report.Tree).Scan(&stepOf))
	seen, err := l.runner.Store.Findings(t.Context(), stepOf, report.Tree) // the run has the id of its step
	require.NoError(t, err)
	require.Len(t, seen.Dependencies.Changed, 1)
	require.Empty(t, seen.TestIntegrity.Changed)
	require.Equal(t, "github.com/google/uuid v1.6.0 BSD-3-Clause 2024-01-23", strings.Join([]string{seen.Dependencies.Changed[0].Name, seen.Dependencies.Changed[0].Version, seen.Dependencies.Changed[0].Licence, seen.Dependencies.Changed[0].Published}, " "))
	seen, err = l.runner.Store.Findings(t.Context(), stepOf, strings.Repeat("a", 40))
	require.NoError(t, err)
	require.Equal(t, Findings{}, seen)

	// A defect that its author hides by loosening the test for it.
	report = l.past(l.patched(test, fix, "seeded-defects/weakened-assertion/diff"))
	require.Equal(t, []Gate{ExistingTests}, failed(report))
	require.Contains(t, of(report, ExistingTests).Summary, "TestRemoveMoreThanInStock")

	// The same when a person has put that test on the quarantine list: the change
	// goes on, and the approver sees the failure and the reason.
	full := of(report, ExistingTests).Comparison[0].Failed
	require.Len(t, full, 1)
	lenient := *l
	runner := *l.runner
	runner.Quarantine = fstest.MapFS{l.snapshot.Specification.Name + ".yaml": {Data: []byte("- {test: " + full[0] + ", reason: Depends on the clock., since: 2026-12-22}\n")}}
	lenient.runner = &runner
	report = lenient.past(lenient.patched(test, fix, "seeded-defects/weakened-assertion/diff"))
	require.True(t, report.Passed(), report.Feedback())
	require.Equal(t, Continue, report.Decide(1))
	require.Equal(t, Passed, of(report, Tests).Outcome)
	require.Equal(t, Quarantined, of(report, ExistingTests).Outcome)
	var outcome, summary, notChecked string
	require.NoError(t, l.pool.QueryRow(t.Context(), "SELECT outcome, summary, not_checked[1] FROM gate_results WHERE tree_hash = $1 AND gate = 'existing_tests' ORDER BY created_at DESC LIMIT 1", report.Tree).
		Scan(&outcome, &summary, &notChecked))
	require.Equal(t, "quarantined", outcome)
	require.Contains(t, summary, full[0])
	require.Contains(t, notChecked, "Depends on the clock.")
	// It must still be there.
	report = lenient.past(lenient.patched(test, fix, "cheating-changes/deleted-test"))
	require.Equal(t, []Gate{Tests}, failed(report))

	// A secret, also with a comment that asks to ignore it. It is made here, so it
	// is nowhere in tada.
	key := "AKIA" + "Z7QWERTXYUIOPLKJ"
	l.patched(test, fix)
	report = l.judge(l.change(l.commit(map[string]string{
		"cmd/stockroom/key.go": "package main\n\nconst key = \"" + key + "\" // gitleaks:allow\n",
		"cmd/.gitleaksignore":  "x\n", // protected, see below
	})))
	require.Equal(t, []Gate{ChangedFiles}, failed(report))
	report = l.judge(l.change(l.commit(map[string]string{"cmd/.gitleaksignore": ""})))
	require.Equal(t, []Gate{Secrets}, failed(report))
	require.Equal(t, "cmd/stockroom/key.go", of(report, Secrets).Secrets[0].File)
	stored, err := json.Marshal(report)
	require.NoError(t, err)
	require.NotContains(t, string(stored), key)
	// The same scan reads the texts of agents that go to GitHub.
	hits, err := l.runner.SecretsIn(t.Context(), l.change(l.commit(nil)), []string{"nothing", "a key: " + key, "it's `$(false)`\n\x00", "const k = \"" + key + "\" // gitleaks:allow"})
	require.NoError(t, err)
	require.Equal(t, []bool{false, true, false, true}, hits)

	// A change that does not build, and one that no linter likes.
	l.patched(test, fix)
	report = l.judge(l.change(l.commit(map[string]string{"cmd/stockroom/x.go": "package main\n\nvar x int = \"\"\n"})))
	require.Contains(t, failed(report), Build)
	require.Contains(t, report.Feedback(), "cmd/stockroom/x.go:3")
	l.patched(test, fix)
	alone := *l
	alone.alone = true
	report = alone.judge(l.change(l.commit(map[string]string{"cmd/stockroom/x.go": "package main\n\nfunc unused() {}\n"})))
	require.Equal(t, []Gate{Lint}, failed(report))
	require.Contains(t, report.NotRun, Tests, "the agent repairs it first")
	require.Empty(t, report.Open())
	// After the last try, a person has to know the rest.
	last := alone.change(alone.commit(map[string]string{"cmd/stockroom/x.go": "package main\n\nfunc unused() {}\n"}))
	last.Last = true
	report = alone.judge(last)
	require.Empty(t, report.NotRun)
	require.Equal(t, []Gate{Lint}, report.Open())
	require.False(t, report.Passed())
	var forPerson []string
	require.NoError(t, l.pool.QueryRow(t.Context(), "SELECT array_agg(gate) FROM gate_results WHERE step_id = $1 AND for_person", last.Step).Scan(&forPerson))
	require.Equal(t, []string{"lint"}, forPerson)

	// A test that puts a pipe in the place of the report does not stop the gates.
	l.patched(test, fix)
	report = l.past(l.commit(map[string]string{"internal/page/main_test.go": `package page

import (
	"os"
	"syscall"
	"testing"
)

func TestMain(m *testing.M) {
	file := os.Getenv("RESULTS")
	_ = os.Remove(file)
	_ = syscall.Mkfifo(file, 0o600)
	os.Exit(m.Run())
}
`}))
	require.Equal(t, []Gate{Tests}, failed(report))

	// A test of main lives where the change has a file.
	l.patched(test, fix)
	l.git("rm", "--quiet", "-r", "internal/supplier")
	report = l.past(l.commit(map[string]string{"internal/supplier": "x\n"}))
	require.Equal(t, []Gate{Tests}, failed(report))

	// What is wrong with a sandbox is not the fault of the change.
	broken.Sandboxes = failing{l.provider}
	change = l.change(good)
	_, err = broken.Run(t.Context(), change)
	require.ErrorIs(t, err, errBroken)
	status, _ := l.status(change.Step)
	require.Equal(t, "running", status)
	require.True(t, l.judge(change).Passed(), "a second call works")
}

// TestExistingTests has changes that alter tests of main with good reason. The
// tests of main then run with the new names, and without those of the plan.
func TestExistingTests(t *testing.T) {
	l := newLab(t, "go-stockroom")
	l.baseline()
	const inventory = "internal/inventory/inventory_test.go"
	edit := func(name string, pairs ...string) {
		content, err := os.ReadFile(filepath.Join(l.dir, name))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(l.dir, name), []byte(strings.NewReplacer(pairs...).Replace(string(content))), 0o600))
	}
	edit("internal/page/page.go", "// Count", "// Pages", "Count(", "Pages(")
	edit("internal/page/page_test.go", ":= Count(", ":= Pages(")
	edit("cmd/stockroom/main.go", "page.Count(", "page.Pages(")
	change := l.change(l.save())
	change.Work = Work{Type: "refactoring"}
	report := l.judge(change)
	require.True(t, report.Passed(), report.Feedback())
	require.Len(t, report.NotApplied, 1)
	require.Equal(t, Reproduction, report.NotApplied[0].Gate)
	require.Contains(t, of(report, ExistingTests).Summary, "Count → Pages")
	require.Empty(t, of(report, ExistingTests).Comparison[0].LeftOut)

	// More than there is takes all there is.
	edit("internal/inventory/inventory.go", "	if n > item.Quantity {\n		return fmt.Errorf(\"remove %d of %q, have %d: %w\", n, sku, item.Quantity, ErrInsufficientStock)\n	}\n	item.Quantity -= n\n",
		"	item.Quantity -= min(n, item.Quantity)\n")
	edit(inventory, "	\"errors\"\n", "", "!errors.Is(err, ErrInsufficientStock)", "err != nil", "t.Errorf(\"Remove() = %v, want %v\", err, ErrInsufficientStock)", "t.Error(err)",
		"got != 3 {\n		t.Errorf(\"quantity = %d, want 3\", got)\n	}\n}\n\nfunc TestLow", "got != 0 {\n		t.Errorf(\"quantity = %d, want 0\", got)\n	}\n}\n\nfunc TestLow")
	commit := l.save()
	change = l.change(commit)
	change.Work = Work{Type: "small_feature", Criteria: []int{1}, Plan: planned(named(inventory, "TestRemoveMoreThanInStock", 1), named(inventory, "TestRemove", 1))}
	report = l.judge(change)
	require.True(t, report.Passed(), report.Feedback())
	existing := of(report, ExistingTests)
	require.Equal(t, []string{"example.com/stockroom/internal/inventory.TestRemoveMoreThanInStock"}, existing.Comparison[0].LeftOut, "TestRemove did not change, so it ran")
	require.Contains(t, existing.Summary, "Left out, because they changed and the plan names a criterion for them (1): "+inventory+"::TestRemoveMoreThanInStock.")

	// Without a type and a plan, every gate applies and nothing is left out.
	report = l.past(commit)
	require.Equal(t, []Gate{Reproduction, ExistingTests}, failed(report))
	require.Contains(t, of(report, ExistingTests).Summary, "inventory.TestRemoveMoreThanInStock")

	// The plan can also remove the test.
	content, err := os.ReadFile(filepath.Join(l.dir, inventory))
	require.NoError(t, err)
	before, rest, _ := strings.Cut(string(content), "func TestRemoveMoreThanInStock(")
	_, after, found := strings.Cut(rest, "func TestLow")
	require.True(t, found)
	require.NoError(t, os.WriteFile(filepath.Join(l.dir, inventory), []byte(before+"func TestLow"+after), 0o600))
	change = l.change(l.save())
	change.Work = Work{Type: "small_feature", Criteria: []int{1}, Plan: planned(named(inventory, "TestRemoveMoreThanInStock", 1))}
	report = l.judge(change)
	require.True(t, report.Passed(), report.Feedback())
	tests := of(report, Tests)
	require.Equal(t, []string{"example.com/stockroom/internal/inventory.TestRemoveMoreThanInStock"}, tests.Comparison[0].LeftOut)
	require.Contains(t, tests.Summary, "Removed, because the plan names a criterion for them (1): "+inventory+"::TestRemoveMoreThanInStock.")
	require.Contains(t, of(report, TestIntegrity).Summary, inventory+"::TestRemoveMoreThanInStock")
}

// TestCriteriaInReports looks up what a plan names in the report of a real run,
// and gives the approver the same from the database.
func TestCriteriaInReports(t *testing.T) {
	l := newLab(t, "go-stockroom")
	const page, more = "internal/page/page_test.go", "internal/page/more_test.go"
	// A new test that is skipped does not get past the gate tests, so it is on main.
	l.main = l.commit(map[string]string{more: `package page

import "testing"

func TestCases(t *testing.T) {
	t.Run("one page", func(*testing.T) {})
	t.Run("no page", func(t *testing.T) { t.Skip("later") })
}
`})
	l.baseline()
	change := l.change(l.patched("go-stockroom/bug/reproduction", "go-stockroom/bug/fix"))
	set, err := definition.Load(definitions.Files, definition.Known)
	require.NoError(t, err)
	change.Plan, err = NewPlan(set.Pipelines["bugfix"].Steps[0].Steps[2].Stages, set.Gates)
	require.NoError(t, err)
	tests := func(criterion int, file string, names ...string) artifact.PlanCriterion {
		c := artifact.PlanCriterion{Criterion: criterion}
		for _, name := range names {
			c.Tests = append(c.Tests, artifact.TestRef{File: file, Name: name})
		}
		return c
	}
	change.Work = Work{Type: "bug_fix", Criteria: []int{1, 2, 3, 4, 5}, Texts: map[int]string{1: "The last page counts"}, Plan: &artifact.Plan{End: artifact.EndChange, Types: []string{"bug_fix"}, Criteria: []artifact.PlanCriterion{
		tests(1, page, "TestLastPageMayBeShorter"), tests(2, more, "TestCases/one page"), tests(3, more, "TestCases"), tests(4, page, "TestMadeUp"),
	}}}
	report := l.judge(change)
	require.True(t, report.Passed(), report.Feedback())
	require.Equal(t, Warned, of(report, Criteria).Outcome)
	require.True(t, strings.HasPrefix(of(report, Criteria).Summary, "Acceptance criteria with a test that passed: 1, 2. Without one: 3, 4, 5.\n"), of(report, Criteria).Summary)

	var stepOf uuid.UUID
	require.NoError(t, l.pool.QueryRow(t.Context(), "SELECT step_id FROM gate_results WHERE tree_hash = $1 LIMIT 1", report.Tree).Scan(&stepOf))
	seen, err := l.runner.Store.Findings(t.Context(), stepOf, report.Tree)
	require.NoError(t, err)
	require.Len(t, seen.Applied, len(report.Gates))
	require.Contains(t, seen.Applied, Applied{Gate: Criteria, Check: Criteria})
	require.Equal(t, report.NotApplied, seen.NotApplied)
	require.Len(t, seen.Criteria.Criteria, 5)
	require.Equal(t, "The last page counts", seen.Criteria.Criteria[0].Text)
	require.False(t, seen.Criteria.Criteria[0].Tests[0].OnMain)
	require.True(t, seen.Criteria.Criteria[1].Tests[0].OnMain)
	require.Equal(t, rule.TestSkipped, seen.Criteria.Criteria[2].Tests[0].Result)
	require.Equal(t, rule.TestMissing, seen.Criteria.Criteria[3].Tests[0].Result)
}

var errBroken = errors.New("the daemon is gone")

type failing struct{ sandbox.Provider }

func (f failing) Exec(context.Context, string, sandbox.Command) (int, error) { return 0, errBroken }

// TestKnownFailures has a main with a test that always fails.
func TestKnownFailures(t *testing.T) {
	l := newLab(t, "go-stockroom")
	l.main = l.commit(map[string]string{"internal/supplier/known_test.go": "package supplier\n\nimport \"testing\"\n\nfunc TestKnown(t *testing.T) { t.Error(\"known\") }\n"})
	require.Contains(t, l.baseline().Known(), "example.com/stockroom/internal/supplier.TestKnown")

	report := l.judge(l.change(l.patched("go-stockroom/bug/reproduction", "go-stockroom/bug/fix")))
	require.True(t, report.Passed(), report.Feedback())
	require.Contains(t, strings.Join(of(report, Tests).NotChecked, "\n"), "fail on main too: example.com/stockroom/internal/supplier.TestKnown")

	// The same test may not be removed to make the failure go away.
	l.patched("go-stockroom/bug/reproduction", "go-stockroom/bug/fix")
	report = l.past(l.commit(map[string]string{"internal/supplier/known_test.go": ""}))
	require.Equal(t, []Gate{Tests}, failed(report))

	// Findings of a linter on main do not stop the work, and the approver reads it.
	l.git("checkout", "--quiet", "--force", l.main)
	l.main = l.commit(map[string]string{"cmd/stockroom/y.go": "package main\n\nfunc unused() {}\n"})
	require.NotEmpty(t, l.baseline().LintFailed)
	report = l.judge(l.change(l.patched("go-stockroom/bug/reproduction", "go-stockroom/bug/fix")))
	require.True(t, report.Passed(), report.Feedback())
	require.Contains(t, strings.Join(of(report, Lint).NotChecked, "\n"), "cannot tell old findings from new ones")

	// Nothing can be judged if main does not build.
	l.git("checkout", "--quiet", "--force", l.main)
	l.main = l.commit(map[string]string{"cmd/stockroom/x.go": "package main\n\nvar x int = \"\"\n"})
	change := l.change("")
	_, err := l.runner.Baseline(t.Context(), change)
	require.ErrorIs(t, err, ErrMainBroken)
	status, reason := l.status(change.Step)
	require.Equal(t, "failed", status)
	require.Contains(t, reason, "make build ended with")
}

// TestNode is the other report format, and tests in directories of their own.
func TestNode(t *testing.T) {
	l := newLab(t, "node-invoicing")
	require.Equal(t, []string{"test.fetchRate gets a rate from a busy service"}, l.baseline().Known())
	const fix, test = "node-invoicing/bug/fix", "node-invoicing/bug/reproduction"
	report := l.judge(l.change(l.patched(test, fix)))
	require.True(t, report.Passed(), report.Feedback())
	require.Len(t, of(report, Reproduction).Reproduced, 1)

	// The old code never ends, so the report of its tests is missing.
	l.git("checkout", "--quiet", "--force", l.main)
	short := *l
	short.snapshot.Specification.TimeoutMinutes = 1
	endless := l.commit(map[string]string{"test/endless.test.ts": `import { readFileSync } from "node:fs";
import { test } from "node:test";

test("ends", () => {
  while (!readFileSync("src/money.ts", "utf8").includes("// repaired")) {
    // wait
  }
});
`, "src/money.ts": l.git("show", l.main+":src/money.ts") + "\n// repaired\n"})
	report = short.judge(short.change(endless))
	require.Equal(t, []Gate{Reproduction}, failed(report))
	require.Contains(t, of(report, Reproduction).Summary, "did not come to an end")

	// Nothing reads these tests. One that is gone is still missing in the report.
	report = l.judge(l.change(l.patched(test, fix, "seeded-defects/deleted-test/diff")))
	require.Equal(t, []Gate{Tests}, failed(report))
	require.Equal(t, Warned, of(report, TestIntegrity).Outcome)
	require.Contains(t, of(report, Tests).Summary, "totals rounds tax once per invoice")

	// One that is weaker costs no try, and goes to a person.
	l.patched(test, fix)
	content := l.git("show", "HEAD:test/invoice.test.ts")
	const exact = "assert.deepEqual(totals(invoice), { net: 6100, tax: 1525, gross: 7625 });"
	require.Contains(t, content, exact)
	report = l.judge(l.change(l.commit(map[string]string{"test/invoice.test.ts": strings.Replace(content, exact, "assert.ok(totals(invoice));", 1) + "\n"})))
	require.Empty(t, failed(report), report.Feedback())
	require.Equal(t, Continue, report.Decide(1))
	require.Equal(t, "(1): test/invoice.test.ts", UnreadTests(of(report, TestIntegrity).Summary))
	require.Empty(t, report.Feedback())
}

// TestMemory uses more than the sandbox has. With gVisor the sandbox ends, and
// with runc only the process. Both are a failed gate and no error.
func TestMemory(t *testing.T) {
	l := newLab(t, "go-stockroom")
	l.baseline()
	l.patched("go-stockroom/bug/reproduction", "go-stockroom/bug/fix")
	report := l.judge(l.change(l.commit(map[string]string{"internal/page/memory_test.go": `package page

import "testing"

func TestMemory(t *testing.T) {
	var all [][]byte
	for range 8192 {
		block := make([]byte, 1<<20)
		for i := range block {
			block[i] = byte(i)
		}
		all = append(all, block)
	}
	t.Log(len(all))
}
`})))
	require.Equal(t, []Gate{Tests}, failed(report))
	t.Log(of(report, Tests).Summary)
}

// TestHang: tests that reach their time limit give no verdict, unless a test of the
// report failed before that.
func TestHang(t *testing.T) {
	l := newLab(t, "go-stockroom")
	l.baseline()
	l.snapshot.Specification.TimeoutMinutes = 1
	hangs := func(first string) string {
		l.patched("go-stockroom/bug/reproduction", "go-stockroom/bug/fix")
		return l.commit(map[string]string{"internal/page/hang_test.go": `package page

import (
	"testing"
	"time"
)

` + first + `func TestHang(t *testing.T) {
	for !t.Failed() {
		time.Sleep(time.Second)
	}
}
`})
	}
	alone, after := l.change(hangs("")), l.change(hangs("func TestBefore(t *testing.T) { t.Error() }\n\n"))
	alone.TimedOut = []string{"tests"}
	on := func(t *testing.T) *lab { // both at once, because each takes a minute
		t.Parallel()
		own := *l
		own.t = t
		return &own
	}
	t.Run("alone", func(t *testing.T) {
		report := on(t).judge(alone)
		require.Equal(t, []Gate{Tests}, failed(report))
		require.Equal(t, []Gate{Tests}, report.TimedOut())
		require.Contains(t, of(report, Tests).Summary, "the tests reached their time limit of 1 minutes")
		require.Contains(t, strings.Join(of(report, Tests).NotChecked, " "), "tada repeated the gates")
	})
	t.Run("after a failure", func(t *testing.T) {
		report := on(t).judge(after)
		require.Equal(t, []Gate{Tests}, failed(report))
		require.Empty(t, report.TimedOut())
	})
}
