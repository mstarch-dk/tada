package environment

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"tada/internal/language"
	"tada/internal/language/present"
	"tada/internal/sandbox"
)

// Verdict says whether tada can work on a repository.
type Verdict string

// The verdicts.
const (
	Ready Verdict = "ready"
	// KnownFailures: it builds, but some tests fail or are flaky. A gate must
	// not blame a change for them.
	KnownFailures Verdict = "ready, with known failures"
	NotReady      Verdict = "not ready"
	// Blocked: a secret was found, and no run may start before it is gone.
	Blocked Verdict = "blocked"
)

// Report says how well a repository works without a person.
type Report struct {
	Snapshot Snapshot
	Made     time.Time
	Runtime  string // of the sandboxes
	Rounds   int
	// Prepared is how long it took to get a sandbox with the dependencies, the
	// services and the checkout, in each round.
	Prepared []time.Duration
	Commands []Measured
	// Tests has the outcome of each test in each round; empty when it was
	// missing there.
	Tests     map[string][]Outcome
	AgentsMD  bool
	Files     present.Files // for people: all providers count, whatever was found
	CI        CI
	Committed []string // secrets in the history
	Harmless  []string // findings there that the owner of tada has looked at, with why
}

// Measured is a command and how it went in each round.
type Measured struct {
	Kind      string // build, lint or test
	Command   string
	Durations []time.Duration
	Failures  int
	Output    string // of the last failure
}

// Assessment makes a report.
type Assessment struct {
	Provider sandbox.Provider
	Runtime  string
	GitHub   GitHub // not needed for a fixture
	Gitleaks string // the command
}

// Assess runs everything, in as many rounds as the specification says, on the commit of a snapshot, each time
// in a new environment that cannot get packages. TADA_ROUND has the number of
// the round, with which a test can show that it is flaky.
func (a Assessment) Assess(ctx context.Context, snapshot Snapshot, source *Source) (Report, error) {
	report := Report{Snapshot: snapshot, Made: time.Now().UTC(), Runtime: a.Runtime, Rounds: snapshot.Specification.Rounds, Tests: map[string][]Outcome{}}
	// What is quick, and can block, comes first.
	var err error
	if report.CI, err = scanCI(ctx, source, snapshot.Commit); err != nil {
		return Report{}, err
	}
	if !report.fixture() {
		if err := a.GitHub.list(ctx, snapshot.Specification.Repository, &report.CI); err != nil {
			return Report{}, err
		}
	}
	found, err := committedSecrets(ctx, a.Gitleaks, source, snapshot.Commit)
	if err != nil {
		return Report{}, err
	}
	report.history(found)
	agents, err := source.files(ctx, snapshot.Commit, "AGENTS.md")
	if err != nil {
		return Report{}, err
	}
	report.AgentsMD = len(agents) > 0
	names, err := source.files(ctx, snapshot.Commit)
	if err != nil {
		return Report{}, err
	}
	report.Files = countFiles(names)

	for _, command := range snapshot.Specification.Build {
		report.Commands = append(report.Commands, Measured{Kind: "build", Command: command})
	}
	for _, command := range snapshot.Specification.Lint {
		report.Commands = append(report.Commands, Measured{Kind: "lint", Command: command})
	}
	for _, tests := range snapshot.Specification.Tests {
		report.Commands = append(report.Commands, Measured{Kind: "test", Command: tests.Run})
	}
	for round := range report.Rounds {
		if err := a.round(ctx, &report, source, round); err != nil {
			return Report{}, fmt.Errorf("round %d: %w", round, err)
		}
	}
	return report, nil
}

func (a Assessment) round(ctx context.Context, report *Report, source *Source, round int) (err error) {
	spec := report.Snapshot.Specification
	lifetime := time.Duration(spec.TimeoutMinutes*(len(report.Commands)+1)) * time.Minute
	started := time.Now()
	reader, stop := source.reader(ctx, report.Snapshot.Commit)
	defer stop()
	e, err := Start(ctx, a.Provider, "readiness-"+strings.ToLower(rand.Text())[:16], report.Snapshot, reader, lifetime, false)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, e.Close(ctx)) }()
	report.Prepared = append(report.Prepared, time.Since(started))
	e.Set("TADA_ROUND", fmt.Sprint(round))

	tests := 0
	for i := range report.Commands {
		measured := &report.Commands[i]
		var result Result
		if measured.Kind == "test" {
			var outcomes Outcomes
			if result, outcomes, err = e.Test(ctx, spec.Tests[tests]); err != nil {
				return err
			}
			tests++
			for name, outcome := range outcomes {
				if report.Tests[name] == nil {
					report.Tests[name] = make([]Outcome, report.Rounds)
				}
				// Two commands can have a test with the same name.
				report.Tests[name][round] = language.Worse(report.Tests[name][round], outcome)
			}
		} else if result, err = e.Run(ctx, measured.Command); err != nil {
			return err
		}
		measured.Durations = append(measured.Durations, result.Duration)
		if result.ExitCode != 0 {
			measured.Failures++
			measured.Output = result.Output
		}
	}
	return nil
}

// history sorts the findings into those that block and those that the owner of tada
// has looked at.
func (r *Report) history(found []Finding) {
	for _, f := range found {
		at := slices.IndexFunc(r.Snapshot.Specification.Harmless, func(h Finding) bool {
			return h.Rule == f.Rule && h.File == f.File && h.Line == f.Line && h.Commit == f.Commit
		})
		if at < 0 {
			r.Committed = append(r.Committed, f.String())
			continue
		}
		r.Harmless = append(r.Harmless, f.String()+": "+r.Snapshot.Specification.Harmless[at].Why)
	}
}

func (r Report) fixture() bool {
	return strings.HasPrefix(r.Snapshot.Specification.Repository, fixturePrefix)
}

// Failing returns the tests that never passed although they ran.
func (r Report) Failing() []string {
	return r.tests(func(rounds []Outcome) bool {
		return !slices.ContainsFunc(rounds, func(o Outcome) bool { return o != Failed })
	})
}

// Flaky returns the tests that did not end the same way in every round.
func (r Report) Flaky() []string {
	return r.tests(func(rounds []Outcome) bool {
		return slices.ContainsFunc(rounds, func(o Outcome) bool { return o != rounds[0] })
	})
}

func (r Report) tests(match func([]Outcome) bool) []string {
	var names []string
	for _, name := range slices.Sorted(maps.Keys(r.Tests)) {
		if match(r.Tests[name]) {
			names = append(names, name)
		}
	}
	return names
}

// Verdict weighs the report.
func (r Report) Verdict() Verdict {
	if len(r.CI.Secrets) > 0 || len(r.Committed) > 0 || (!r.CI.HostAsked && !r.fixture()) {
		return Blocked
	}
	passed := r.tests(func(rounds []Outcome) bool {
		return !slices.ContainsFunc(rounds, func(o Outcome) bool { return o != Passed })
	})
	if len(passed) == 0 {
		return NotReady
	}
	known, linted := len(r.Failing())+len(r.Flaky()) > 0, false
	for _, command := range r.Commands {
		// A test command that fails without a test to blame did not do its work.
		if command.Failures > 0 && command.Kind == "lint" { // the gates do not blame a change for it
			linted = true
			continue
		}
		if command.Failures > 0 && (command.Kind != "test" || !known) {
			return NotReady
		}
	}
	if known || linted {
		return KnownFailures
	}
	return Ready
}

// Markdown writes the report for people. Names and output come from untrusted
// code, so they are cut and cannot leave their place.
func (r Report) Markdown() string {
	spec := r.Snapshot.Specification
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	line("# Readiness of %s", spec.Name)
	line("")
	line("Made by `env-builder report`; do not edit. What it means: [internal/environment](../../internal/environment/README.md#the-readiness-report).")
	line("")
	line("**Verdict: %s.**", r.Verdict())
	line("")
	line("| | |")
	line("| --- | --- |")
	line("| Repository | %s |", code(spec.Repository))
	line("| Commit | %s of %s |", code(r.Snapshot.Commit), r.Snapshot.Day)
	line("| Snapshot | %s |", code(r.Snapshot.Image))
	line("| Measured | %s, rounds: %d, each in a new sandbox without package sources, %s |", r.Made.Format(time.DateOnly), r.Rounds, code(r.Runtime))
	line("| Limits | %g CPUs, %d MB for processes, %d MB for files |", spec.Limits.CPU, spec.Limits.MemoryMB, spec.Limits.DiskMB)
	line("| Date | %s |", map[bool]string{true: "the real one", false: code(spec.Date)}[spec.Date == "real"])
	line("| `AGENTS.md` | %s |", map[bool]string{true: "Yes", false: "**Missing**"}[r.AgentsMD])
	line("")
	line("## Commands")
	line("")
	line("| | Command | Failed | Seconds in each round |")
	line("| --- | --- | --- | --- |")
	line("| start | Sandbox, dependencies and checkout | – | %s |", seconds(r.Prepared))
	for _, command := range r.Commands {
		line("| %s | %s | %d of %d | %s |", command.Kind, code(command.Command), command.Failures, r.Rounds, seconds(command.Durations))
	}
	line("")
	line("## Tests")
	line("")
	skipped := r.tests(func(rounds []Outcome) bool { return rounds[0] == Skipped })
	line("%d tests, of which %d were skipped in the first round.", len(r.Tests), len(skipped))
	line("")
	r.list(line, "Fail in every round", r.Failing(), true)
	if r.Rounds > 1 {
		r.list(line, "Flaky", r.Flaky(), true)
	} else {
		line("- **Flaky:** not judged, because everything ran once")
	}
	line("")
	line("## Secrets that CI can reach")
	if !r.CI.HostAsked {
		line("")
		if r.fixture() {
			line("A fixture has no product on a git host, so only its workflows were read.")
		} else {
			line("**The git host was not asked,** so this is incomplete.")
		}
	}
	line("")
	r.list(line, "Secrets of CI", r.CI.Secrets, false)
	r.list(line, "Secrets in the git history", r.Committed, false)
	if len(r.Harmless) > 0 {
		r.list(line, "In the git history, and harmless in the judgement of the owner of tada", r.Harmless, false)
	}
	r.list(line, "Rights of the CI token to write", r.CI.Rights, false)
	if len(r.CI.Elsewhere) > 0 {
		r.list(line, "Only in workflows that no branch or pull request of tada can start", r.CI.Elsewhere, false)
	}
	r.capabilities(line)
	r.checks(line)
	for _, command := range r.Commands {
		if command.Failures > 0 {
			line("")
			line("## Output of `%s`", strings.ReplaceAll(command.Command, "`", "'"))
			line("")
			lines := strings.Split(strings.TrimSpace(command.Output), "\n")
			for _, text := range lines[max(0, len(lines)-40):] {
				line("    %s", clean(text))
			}
		}
	}
	return b.String()
}

// checks says which required checks can fail although everything above passes.
func (r Report) checks(line func(string, ...any)) {
	line("")
	line("## Required checks on the git host")
	line("")
	if !r.CI.HostAsked {
		if r.fixture() {
			line("A fixture has no product on a git host.")
		} else {
			line("**The git host was not asked.**")
		}
		return
	}
	if len(r.CI.Required) == 0 {
		line("The git host demands none before a merge.")
	} else {
		line("A change that passes here can still fail there. What tada does not check:")
		line("")
		line("| Check | Not covered |")
		line("| --- | --- |")
	}
	covered := r.Snapshot.Specification.RequiredChecks
	for _, name := range r.CI.Required {
		missing, compared := covered[name]
		switch {
		case !compared:
			line("| %s | **All of it, because nobody has compared it with the commands above** |", code(name))
		case len(missing) == 0:
			line("| %s | Nothing |", code(name))
		default:
			line("| %s | %s |", code(name), strings.ReplaceAll(strings.Join(missing, ". "), "|", `\|`))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(covered)) {
		if !slices.Contains(r.CI.Required, name) {
			line("")
			line("The environment names %s, which the git host does not demand.", code(name))
		}
	}
}

func (r Report) list(line func(string, ...any), title string, entries []string, tests bool) {
	if len(entries) == 0 {
		line("- **%s:** none", title)
		return
	}
	line("- **%s:** %d", title, len(entries))
	for i, entry := range entries {
		if i == 50 {
			line("  - and %d more", len(entries)-i)
			return
		}
		if tests {
			var rounds []string
			for _, outcome := range r.Tests[entry] {
				if outcome == "" {
					outcome = "missing"
				}
				rounds = append(rounds, string(outcome))
			}
			line("  - %s: %s", code(entry), strings.Join(rounds, ", "))
			continue
		}
		line("  - %s", code(entry))
	}
}

// code makes text safe for a code span, also in a table.
func code(text string) string {
	return "`" + strings.NewReplacer("`", "'", "|", `\|`).Replace(clean(text)) + "`"
}

// clean keeps one short line without control characters.
func clean(text string) string {
	text = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || r >= 0x80 && r < 0xa0 || r >= 0x200b && r <= 0x200f || r >= 0x2028 && r <= 0x202e || r >= 0x2060 && r <= 0x2069 {
			return ' '
		}
		return r
	}, text)
	if runes := []rune(text); len(runes) > 200 {
		return string(runes[:200]) + "…"
	}
	return text
}

func seconds(durations []time.Duration) string {
	var all []string
	for _, duration := range durations {
		all = append(all, fmt.Sprintf("%.1f", duration.Seconds()))
	}
	return strings.Join(all, ", ")
}
