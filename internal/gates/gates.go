// Package gates decides whether the commit of an agent is good enough for a
// person to look at. It runs the commands of the repository in new sandboxes
// that the agent never saw, and judges the results outside of them (threat T18).
// Which gates there are is decided in ADR-0034, and their rules are in
// definitions/gates (ADR-0034). See README.md.
package gates

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"tada/internal/artifact"
	"tada/internal/definition"
	"tada/internal/environment"
	"tada/internal/gates/packages"
	"tada/internal/gates/rule"
	"tada/internal/language"
	"tada/internal/language/languages"
	"tada/internal/redact"
	"tada/internal/sandbox"
	"tada/internal/untrusted"
)

// Gate is the name of a check.
type Gate string

// The gates of phase 1 and their checks, which have the same names, in the order in which they run.
const (
	ChangedFiles  Gate = "changed_files"  // no protected path and no refused type
	Secrets       Gate = "secrets"        // no new secret
	Dependencies  Gate = "dependencies"   // no new package with a known vulnerability or a licence that is not allowed
	TestIntegrity Gate = "test_integrity" // no test of main is gone, skipped or loosened, unless a criterion asks for it
	Build         Gate = "build"          // it builds
	Lint          Gate = "lint"           // the linters find nothing
	Tests         Gate = "tests"          // every test of main still reports, and none is worse
	Reproduction  Gate = "reproduction"   // a new test fails on the old code and passes now
	ExistingTests Gate = "existing_tests" // the tests as they are on main pass with the new code
)

// Gates for other types of work than a bug fix (ADR-0039). A pipeline that has
// them says in their definitions when they apply. None is in All.
const (
	ChangedLines   Gate = "changed_lines"   // not too many lines; only warns
	OnlyTests      Gate = "only_tests"      // nothing but tests changed; only warns
	UnchangedTests Gate = "unchanged_tests" // the tests of main are as they were
)

// Criteria is for every item that has acceptance criteria: each has a test that
// passed. It only warns, so it is not in All.
const Criteria Gate = "criteria"

// All gates of phase 1. A change without a plan is good only if each of them let
// it go on for its tree.
var All = []Gate{ChangedFiles, Secrets, Dependencies, TestIntegrity, Build, Lint, Tests, Reproduction, ExistingTests}

// gatesOfSchema1 are the gates of a report of schema 1.
var gatesOfSchema1 = []Gate{ChangedFiles, Secrets, Build, Lint, Tests, Reproduction, ExistingTests}

// MaxTries is how often an agent may work on one work item in a run, the first
// time included.
const MaxTries = 3

// Change is what the gates judge.
type Change struct {
	// Step is a running step in the database. Its id is the start of the ids of
	// the sandboxes, so that agentrun.Sweep knows them.
	Step       uuid.UUID
	Repository Repository
	// Base is the commit of main on which the agent began, and Commit its result.
	Base, Commit string
	Snapshot     environment.Snapshot
	// Pull says whether the run may pull packages. The gates then have the same
	// right, or they could not install what the agent added (ADR-0021).
	Pull bool
	// Plan has the gates to run. Nil: those of phase 1.
	Plan *Plan
	// Work says what the change is for. Without it, every gate applies and no
	// existing test may change.
	Work Work
	// Tiers are the rules for the tier of the change. Nil: there are none, and the
	// most cautious tier counts. They change nothing about the gates.
	Tiers *definition.Tiers
	// TimedOut are the gates whose tests reached their time limit when this change
	// was judged before. The report says so.
	TimedOut []string
	// Last says that the agent gets no other try. The gates then go on after one
	// that a person can approve in spite of, so that the person knows the rest.
	Last bool
}

// Outcome of a gate, as in gate_results.
type Outcome string

// The outcomes. A gate that could not work has none: Run returns an error.
const (
	Passed Outcome = "passed"
	Failed Outcome = "failed"
	// Quarantined lets a change go on like Passed, but a test on the quarantine
	// list of the repository failed. The approver must see that.
	Quarantined Outcome = "quarantined"
	// Warned lets a change go on too. It does not meet the rule of a gate whose
	// definition only warns. The reviewer and the approver must see that.
	Warned Outcome = "warned"
)

// Good says whether a change may go on after this outcome.
func (o Outcome) Good() bool { return o == Passed || o == Quarantined || o == Warned }

// Result of one gate. Everything but the outcome can have text from untrusted
// code in it.
type Result struct {
	Gate    Gate    `json:"gate"`
	Check   Gate    `json:"check"` // that found what the gate judged
	Outcome Outcome `json:"outcome"`
	Summary string  `json:"summary"`
	// NotChecked is for the person who approves.
	NotChecked []string `json:"not_checked"`
	// Stop means that another try cannot help, because the work is of a type
	// that tada refuses.
	Stop bool `json:"stop,omitempty"`
	// ForPerson: the gate failed, and its definition lets a person approve the
	// change in spite of it. The outcome stays failed.
	ForPerson bool `json:"for_person,omitempty"`
	// TimedOut: the gate failed only because its tests reached their time limit. No
	// test in the report says anything against the change, and none for it.
	TimedOut bool `json:"timed_out,omitempty"`
	// Rule is the rule of the definition, and Judged the typed result that it
	// read. So everybody can repeat the decision.
	Rule   string          `json:"rule"`
	Judged json.RawMessage `json:"judged"`

	Files      []string     `json:"files,omitempty"`      // that changed
	Secrets    []Secret     `json:"secrets,omitempty"`    // where, and not what
	Commands   []Command    `json:"commands,omitempty"`   // that ran
	Comparison []Comparison `json:"comparison,omitempty"` // for each command with tests
	// Reproduced are the new tests that failed on the old code.
	Reproduced []string `json:"reproduced,omitempty"`
}

// Command that ran in a sandbox.
type Command struct {
	Run      string               `json:"run"`
	ExitCode int                  `json:"exit_code"`
	Seconds  float64              `json:"seconds"`
	Output   string               `json:"output"` // the end
	Outcomes environment.Outcomes `json:"outcomes,omitempty"`
	// Unfinished are the tests that began and did not end. In Outcomes they have failed.
	Unfinished []string `json:"unfinished,omitempty"`
}

// noExit is the exit code of a command whose sandbox ended.
const noExit = -1

// Report has the results for one tree.
type Report struct {
	Schema      int       `json:"schema"`
	Version     string    `json:"version"` // of tada
	Base        string    `json:"base"`
	Commit      string    `json:"commit"`
	Tree        string    `json:"tree"`
	Environment string    `json:"environment"` // hash of the snapshot
	Baseline    string    `json:"baseline"`    // key of the object
	Started     time.Time `json:"started"`
	Ended       time.Time `json:"ended"`
	// Gates are all that had to run. Reports of schema 1 have none.
	Gates []Gate `json:"gates"`
	// NotApplied are the other gates of the pipeline, and why this change did not
	// have to pass them.
	NotApplied []NotApplied `json:"not_applied,omitempty"`
	Results    []Result     `json:"results"`
	// NotRun are the gates after the first one that failed.
	NotRun []Gate `json:"not_run,omitempty"`
	// Tier of the change, for this tree. Nil in a report from before TASK-21.13.
	Tier *Tier `json:"tier,omitempty"`
}

// Passed says whether every gate ran and let the change go on.
func (r Report) Passed() bool {
	gates := r.Gates
	if len(gates) == 0 {
		gates = gatesOfSchema1
	}
	for _, gate := range gates {
		if !slices.ContainsFunc(r.Results, func(result Result) bool { return result.Gate == gate && result.Outcome.Good() }) {
			return false
		}
	}
	return true
}

// Shown are the checks without which nothing of a change is shown outside of tada,
// whatever else failed: a protected path and a refused type, a secret, and a
// package, whose code would run in the checks of GitHub.
var Shown = []Gate{ChangedFiles, Secrets, Dependencies}

// Safe says that all of Shown passed. A warning is not enough.
func (r Report) Safe() bool {
	for _, check := range Shown {
		ran := false
		for _, result := range r.Results {
			if result.Check != check {
				continue
			}
			if ran = true; result.Outcome != Passed {
				return false
			}
		}
		if !ran {
			return false
		}
	}
	return true
}

// Open returns the gates that failed, if a person can approve the change in spite
// of all of them and every other gate let it go on. Otherwise there are none: a
// gate that did not run could hide something worse.
func (r Report) Open() []Gate {
	var open []Gate
	for _, gate := range r.Gates {
		at := slices.IndexFunc(r.Results, func(result Result) bool { return result.Gate == gate })
		switch {
		case at < 0:
			return nil
		case r.Results[at].Outcome.Good():
		case r.Results[at].ForPerson:
			open = append(open, gate)
		default:
			return nil
		}
	}
	return open
}

// TimedOut returns the gates that failed, if nothing but the time limit of their
// tests speaks against the change. Only then may they judge the same change again:
// a failure must never pass because somebody repeats it.
func (r Report) TimedOut() []Gate {
	var all []Gate
	for _, result := range r.Results {
		switch {
		case result.Outcome.Good():
		case result.TimedOut && !result.Stop:
			all = append(all, result.Gate)
		default:
			return nil
		}
	}
	return all
}

// Decision is what happens after the gates.
type Decision string

// The decisions.
const (
	Continue Decision = "continue" // to the approval
	TryAgain Decision = "try_again"
	ToPerson Decision = "to_person"
)

// Decide says what happens after a try, counted from 1. After the last one, a
// person takes over, or approves in spite of the gates in Open.
func (r Report) Decide(try int) Decision {
	switch {
	case r.Passed():
		return Continue
	case try >= MaxTries || slices.ContainsFunc(r.Results, func(result Result) bool { return result.Stop }):
		return ToPerson
	}
	return TryAgain
}

// Handoff is the report for the next steps of the run, without what only a
// person needs as evidence.
func (r Report) Handoff() artifact.GateResults {
	handoff := artifact.GateResults{Tree: r.Tree, Results: []artifact.GateResult{}}
	for _, result := range r.Results {
		short := artifact.GateResult{
			Gate: string(result.Gate), Outcome: string(result.Outcome), Summary: untrusted.Shorten(strings.TrimSpace(result.Summary), 10000), NotChecked: []string{},
			ForPerson: result.ForPerson,
		}
		short.Summary = cmp.Or(short.Summary, short.Outcome)
		for _, text := range result.NotChecked {
			if text = untrusted.Shorten(text, 2000); text != "" && len(short.NotChecked) < 1000 {
				short.NotChecked = append(short.NotChecked, text)
			}
		}
		if !result.Outcome.Good() {
			short.Feedback = cut(result.feedback(), 2*maxFeedback) // Feedback cuts all of them together
		}
		handoff.Results = append(handoff.Results, short)
	}
	handoff.Criteria = r.criteria()
	for _, gate := range r.NotRun {
		handoff.NotRun = append(handoff.NotRun, string(gate))
	}
	return handoff
}

// criteria are what the gate for them found, for the reviewer.
func (r Report) criteria() (all []artifact.CriterionResult) {
	at := slices.IndexFunc(r.Results, func(result Result) bool { return result.Check == Criteria })
	var found rule.Criteria
	if at < 0 || json.Unmarshal(r.Results[at].Judged, &found) != nil { // tada made it, so it can be read
		return nil
	}
	for _, c := range found.Criteria {
		one := artifact.CriterionResult{Criterion: c.Number, Text: c.Text, Shown: c.Shown, Why: c.Why, Tests: []artifact.TestResult{}}
		for _, t := range c.Tests {
			one.Tests = append(one.Tests, artifact.TestResult{File: t.File, Name: t.Name, Result: t.Result})
		}
		all = append(all, one)
	}
	return all
}

func (r Result) feedback() string {
	const most = 8000 // characters of each output
	var b strings.Builder
	fmt.Fprintf(&b, "The check %q failed.\n%s\n", r.Gate, r.Summary)
	if r.TimedOut {
		b.WriteString("The tests only reached their time limit, so no test says that your change is wrong, or that it is right. Look for the cause in your change first, such as an endless loop, a lock or a wait. If you are sure that it is not the cause, leave the change as it is and say why in your plan: the checks then judge it again.\n")
	}
	for _, command := range r.Commands {
		if command.ExitCode == 0 || cmp.Or(r.Check, r.Gate) == Reproduction { // there, the old code should fail
			continue
		}
		output := []rune(command.Output)
		if len(output) > most {
			output = append([]rune("…"), output[len(output)-most:]...)
		}
		fmt.Fprintf(&b, "\n%s ended with %d:\n%s\n", command.Run, command.ExitCode, string(output))
	}
	b.WriteString("\n")
	return b.String()
}

// Feedback tells the agent what to repair. It can have output of its own code in
// it, and no secrets.
func (r Report) Feedback() string { return Feedback(r.Handoff()) }

// Feedback is what Report.Feedback says, for a step that has only the artifact.
// Empty if every gate let the change go on.
func Feedback(r artifact.GateResults) string {
	var b strings.Builder
	for _, result := range r.Results {
		b.WriteString(result.Feedback)
	}
	if len(r.NotRun) > 0 {
		fmt.Fprintf(&b, "Not checked yet: %v\n", r.NotRun)
	}
	return cut(b.String(), maxFeedback)
}

// maxFeedback is what an agent gets to read, in bytes.
const maxFeedback = 16 << 10

// cut keeps the start of a text. It counts bytes, unlike untrusted.Shorten.
func cut(text string, most int) string {
	if len(text) <= most {
		return text
	}
	return strings.ToValidUTF8(text[:most-len("…")], "") + "…"
}

// Runner runs the gates. Any number of workers can have one.
type Runner struct {
	Version   string // of tada
	Sandboxes sandbox.Provider
	Store     Store
	// Quarantine has the lists. Nil: QuarantineLists.
	Quarantine fs.FS
	// Packages knows licences and vulnerabilities. Without it, a change with a
	// new package is an error.
	Packages packages.Registry
	// Languages are the providers that the gates ask. Nil: all of them.
	Languages language.Set
}

var (
	// ErrNoBaseline means that Baseline must be called first, for this commit and
	// this environment.
	ErrNoBaseline = errors.New("the tests of main have not been recorded")
	// ErrMainBroken means that main itself does not build, or
	// has no test that passes. Nothing can be judged then; a person must look.
	ErrMainBroken = errors.New("main does not pass its own checks")
)

// Run judges a change. After an error or a crash, call it again with the same
// change: it begins again with new sandboxes, and the first report that is
// stored counts. An error means that a gate could not work; what is wrong with
// the change is in the report.
func (r *Runner) Run(ctx context.Context, change Change) (Report, error) {
	if report, err := r.Store.Begin(ctx, change.Step); err != nil || report != nil {
		if err != nil {
			return Report{}, err
		}
		return *report, nil
	}
	j, err := r.open(ctx, change)
	if err != nil {
		return Report{}, err
	}
	if j.plan = change.Plan; j.plan == nil {
		if j.plan, err = Phase1(); err != nil {
			return Report{}, err
		}
	}
	lists := r.Quarantine
	if lists == nil {
		lists = QuarantineLists
	}
	if j.quarantine, err = quarantineOf(lists, j.spec.Name); err != nil {
		return Report{}, err
	}
	j.packages, j.now = r.Packages, time.Now()
	if j.after, err = change.Repository.tree(ctx, change.Commit); err != nil {
		return Report{}, err
	}
	baseline, key, err := r.Store.Baseline(ctx, change.Snapshot.SHA256(), j.before.hash)
	if err != nil {
		return Report{}, err
	}
	if baseline == nil || len(baseline.Commands) != len(j.spec.Tests) {
		return Report{}, fmt.Errorf("commit %s: %w", change.Base, ErrNoBaseline)
	}
	j.baseline = *baseline
	var not []NotApplied
	j.plan, not = j.plan.applying(change.Work, j.paths())
	report := Report{
		Schema: 2, NotApplied: not, Gates: slices.Concat(j.plan.Stages()...), Version: r.Version, Base: change.Base, Commit: change.Commit, Tree: j.after.hash,
		Environment: change.Snapshot.SHA256(), Baseline: key, Started: time.Now().UTC(),
	}
	if report.Results, err = j.run(ctx); err != nil {
		return Report{}, fmt.Errorf("gates of step %s: %w", change.Step, err)
	}
	for _, gate := range report.Gates {
		if !slices.ContainsFunc(report.Results, func(result Result) bool { return result.Gate == gate }) {
			report.NotRun = append(report.NotRun, gate)
		}
	}
	tier, err := j.tier(ctx, change.Tiers) // after the gates, so that it cannot change them
	if err != nil {
		return Report{}, fmt.Errorf("the tier of step %s: %w", change.Step, err)
	}
	report.Tier = &tier
	report.Ended = time.Now().UTC()
	return r.Store.End(ctx, change.Step, report)
}

// Baseline records how the tests of change.Base go, before an agent begins.
// Commit is not used. What was recorded for the same files in the same
// environment is used again, so that a repository with heavy tests runs them
// once. It ends the step, which must be one of its own.
func (r *Runner) Baseline(ctx context.Context, change Change) (Baseline, error) {
	j, err := r.open(ctx, change)
	if err != nil {
		return Baseline{}, err
	}
	known, _, err := r.Store.Baseline(ctx, change.Snapshot.SHA256(), j.before.hash)
	if err != nil {
		return Baseline{}, err
	}
	if known != nil {
		return *known, r.Store.EndBaseline(ctx, change.Step, nil, "")
	}
	baseline := Baseline{Schema: 1, Environment: change.Snapshot.SHA256(), Commit: change.Base, Tree: j.before.hash}
	for _, tests := range j.spec.Tests {
		baseline.Commands = append(baseline.Commands, BaselineTests{Run: tests.Run, Tests: map[string][]environment.Outcome{}})
	}
	for round := range j.spec.Rounds {
		broken, err := j.record(ctx, &baseline, round)
		if err != nil {
			return Baseline{}, fmt.Errorf("baseline of step %s, round %d: %w", change.Step, round, err)
		}
		if broken != "" {
			return Baseline{}, errors.Join(fmt.Errorf("%w: %s", ErrMainBroken, broken), r.Store.EndBaseline(ctx, change.Step, nil, broken))
		}
	}
	return baseline, r.Store.EndBaseline(ctx, change.Step, &baseline, "")
}

// job is the work on one change.
type job struct {
	sandboxes     sandbox.Provider
	change        Change
	spec          environment.Specification
	before, after tree
	date          time.Time

	// Only for the gates.
	plan       *Plan
	baseline   Baseline
	quarantine quarantine
	packages   packages.Registry
	languages  language.Set
	now        time.Time // for the age of packages
	results    []Result  // of the gates so far
	tests      *compared // by compareTests
}

// of returns the result of a check that ran before.
func (j *job) of(check Gate) Result {
	for _, result := range j.results {
		if result.Check == check {
			return result
		}
	}
	return Result{}
}

func (j *job) isTest(path string) bool { return matches(j.spec.TestFiles, path) }
func (j *job) isCode(path string) bool { return !j.isTest(path) }

// namesPackages says whether a file names packages, whether or not something reads it.
func (j *job) namesPackages(path string) bool {
	p, _, _ := j.languages.NamesPackages(path)
	return p != nil
}

func (r *Runner) open(ctx context.Context, change Change) (*job, error) {
	j := &job{sandboxes: r.Sandboxes, change: change, spec: change.Snapshot.Specification, languages: r.Languages}
	if j.languages == nil {
		j.languages = languages.All
	}
	var err error
	if j.before, err = change.Repository.tree(ctx, change.Base); err != nil {
		return nil, err
	}
	j.date, err = change.Repository.date(ctx, change.Base)
	return j, err
}

// place is a sandbox with some files.
type place struct {
	*environment.Environment
	job *job
	id  string
}

// in runs something in a new sandbox with these files, and removes it.
//
// Its id is always new. An earlier call that was given up can still work, and
// must not reach the sandbox of this one. Removing what it left stops it.
func (j *job) in(ctx context.Context, content files, commands int, pull bool, do func(place) error) (err error) {
	step := j.change.Step.String() + "-"
	left, err := j.sandboxes.List(ctx)
	if err != nil {
		return err
	}
	for _, info := range left {
		if strings.HasPrefix(info.ID, step) {
			if err := j.sandboxes.Remove(ctx, info.ID); err != nil {
				return err
			}
		}
	}
	id := step + strings.ToLower(rand.Text())[:12]
	reader, writer := io.Pipe()
	defer func() { _ = reader.Close() }()
	go func() { writer.CloseWithError(j.change.Repository.tar(ctx, writer, content, j.date)) }()
	lifetime := time.Duration(j.spec.TimeoutMinutes*(commands+2)) * time.Minute
	e, err := environment.Start(ctx, j.sandboxes, id, j.change.Snapshot, reader, lifetime, pull)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, e.Close(ctx)) }()
	return do(place{Environment: e, job: j, id: id})
}

// run a command. A sandbox that ended at a limit is the fault of the code in it.
func (p place) run(ctx context.Context, line string) (Command, error) {
	result, err := p.Run(ctx, line)
	return p.command(ctx, line, result, nil, err)
}

func (p place) test(ctx context.Context, tests environment.Tests) (Command, error) {
	result, outcomes, err := p.Test(ctx, tests)
	return p.command(ctx, tests.Run, result, outcomes, err)
}

// maxNames is the size of the names of tests that a command may report.
const maxNames = 1 << 20

func (p place) command(ctx context.Context, line string, result environment.Result, outcomes environment.Outcomes, err error) (Command, error) {
	command := Command{
		Run: line, ExitCode: result.ExitCode, Seconds: result.Duration.Seconds(),
		Output: redact.Text(result.Output, nil), Outcomes: outcomes, Unfinished: result.Unfinished,
	}
	size := 0
	for name := range outcomes {
		size += len(name)
	}
	if size > maxNames {
		command.Outcomes, command.Unfinished = nil, nil
		command.Output += "\nthe names of the tests are too long or too many"
		command.ExitCode = cmp.Or(command.ExitCode, 1)
	}
	if err == nil && command.ExitCode == 0 {
		return command, nil
	}
	// A command also fails when its sandbox ends, such as by another worker that
	// took over this step. That says nothing about the change.
	state, stateErr := p.job.sandboxes.State(ctx, p.id)
	switch {
	case stateErr != nil:
		return Command{}, errors.Join(err, stateErr)
	case state.Running:
		return command, err
	case !state.Reason.AtLimit():
		return Command{}, errors.Join(err, fmt.Errorf("the sandbox ended: %s", state.Reason))
	}
	command.ExitCode, command.Outcomes, command.Unfinished = noExit, nil, nil // more than allowed is a failure, and not a missing verdict
	command.Output += "\nthe sandbox ended: " + string(state.Reason)
	return command, nil
}

// all runs commands one after the other, and says which failed.
func (p place) all(ctx context.Context, lines []string) (commands []Command, problems []string, err error) {
	for _, line := range lines {
		command, err := p.run(ctx, line)
		if err != nil {
			return nil, nil, err
		}
		commands = append(commands, command)
		if command.ExitCode != 0 {
			problems = append(problems, failure(command))
		}
	}
	return commands, problems, nil
}

func failure(c Command) string {
	switch c.ExitCode {
	case noExit:
		return fmt.Sprintf("%s used more memory or processes than allowed.", c.Run)
	case 124, 137:
		return fmt.Sprintf("%s was ended, because it took too long or too much memory.", c.Run)
	}
	return fmt.Sprintf("%s ended with %d.", c.Run, c.ExitCode)
}

// record runs the checks of main once. It returns what is broken, if anything.
func (j *job) record(ctx context.Context, baseline *Baseline, round int) (broken string, err error) {
	err = j.in(ctx, j.before.files, len(j.spec.Build)+len(j.spec.Lint)+len(j.spec.Tests), false, func(p place) error {
		p.Set("TADA_ROUND", fmt.Sprint(round))
		commands, problems, err := p.all(ctx, j.spec.Build)
		if err != nil {
			return err
		}
		for _, command := range commands {
			if command.ExitCode != 0 {
				broken = strings.Join(problems, " ") + "\n" + command.Output
				return nil
			}
		}
		// Findings on main stop nothing. A change is not blamed for them.
		linting, _, err := p.all(ctx, j.spec.Lint)
		if err != nil {
			return err
		}
		for _, command := range linting {
			if command.ExitCode != 0 && !slices.Contains(baseline.LintFailed, command.Run) {
				baseline.LintFailed = append(baseline.LintFailed, command.Run)
			}
		}
		for i, tests := range j.spec.Tests {
			command, err := p.test(ctx, tests)
			if err != nil {
				return err
			}
			known := baseline.Commands[i].Tests
			passed := false
			if problem := compare(BaselineTests{}, command.Outcomes, command.ExitCode, nil, nil).Unexplained; problem != "" {
				broken = tests.Run + ": " + problem + "\n" + command.Output
				return nil
			}
			for name, outcome := range command.Outcomes {
				if known[name] == nil {
					known[name] = make([]environment.Outcome, j.spec.Rounds)
				}
				known[name][round] = outcome
				passed = passed || outcome == environment.Passed
			}
			if !passed {
				broken = "No test passes in " + tests.Run + "\n" + command.Output
				return nil
			}
		}
		return nil
	})
	return broken, err
}

// run does the gates in stages. After a stage with a failure, the next ones do
// not run: they are slow, and the change will be another one. After the last try
// there is no other one, so only a failure that nobody can approve ends them.
func (j *job) run(ctx context.Context) ([]Result, error) {
	for _, stage := range j.plan.stages {
		good := true
		var results []Result
		for _, c := range stage {
			found, err := c.run(j, ctx)
			if err != nil {
				return nil, err
			}
			// What is missing did not run, because something before it failed.
			good = good && len(found) == len(c.names) && !slices.ContainsFunc(found, func(r Result) bool { return !j.goesOn(r) })
			results = append(results, found...)
		}
		if j.results = append(j.results, results...); !good {
			break
		}
	}
	return j.results, nil
}

// goesOn says whether the gates after this one run.
func (j *job) goesOn(r Result) bool { return r.Outcome.Good() || j.change.Last && r.ForPerson }

// installing returns the commands that get changed dependencies.
func (j *job) installing() []string {
	if j.change.Pull && slices.ContainsFunc(changes(j.before.files, j.after.files), j.steers) {
		return j.spec.Install
	}
	return nil
}

// whole builds, lints and tests the commit, in the order of the readiness
// report.
func (j *job) whole(ctx context.Context) (results []Result, err error) {
	installing := j.installing()
	building := slices.Concat(installing, j.spec.Build)
	err = j.in(ctx, j.after.files, len(building)+len(j.spec.Lint)+len(j.spec.Tests), len(installing) > 0, func(p place) error {
		build := Result{NotChecked: []string{"Other systems and versions than those of the environment."}}
		commands, problems, err := p.all(ctx, building)
		if err != nil {
			return err
		}
		build.Commands = commands
		if err := j.judge(Build, &build, ran(commands), problems, "It builds."); err != nil {
			return err
		}

		lint := Result{NotChecked: []string{"Whether comments that switch off a linter are justified."}}
		if commands, problems, err = p.all(ctx, j.spec.Lint); err != nil {
			return err
		}
		lint.Commands = commands
		if err := j.judge(Lint, &lint, j.linted(commands), problems, "No linter finds something, apart from those that do on main."); err != nil {
			return err
		}
		if failed := j.baseline.LintFailed; len(failed) > 0 {
			lint.NotChecked = append(lint.NotChecked, "New findings of these linters. They find something on main already, and tada cannot tell old findings from new ones: "+list(failed)+".")
		}
		results = []Result{build, lint}
		if !j.goesOn(build) || !j.goesOn(lint) {
			return nil
		}

		tests := Result{NotChecked: []string{
			"Unstable tests: each ran once.",
			"Tests that lie about their own result. The tests as they are on main run again in another gate.",
		}}
		removed, gone, err := j.removedTests(ctx)
		if err != nil {
			return err
		}
		if problems, err = p.compare(ctx, &tests, gone, false); err != nil {
			return err
		}
		reported, known, skipped := 0, []string{}, []string{}
		for i, command := range tests.Commands {
			reported += len(command.Outcomes)
			known = append(known, tests.Comparison[i].Known...)
			for name, outcome := range command.Outcomes {
				if outcome == environment.Skipped {
					skipped = append(skipped, name)
				}
			}
		}
		for i, comparison := range tests.Comparison {
			if tests.Commands[i].ExitCode != 0 && len(comparison.Known)+len(comparison.Quarantined) > 0 {
				tests.NotChecked = append(tests.NotChecked, "Failures that no test reports: a command with tests ended with an error, which was put down to the known failures or those in quarantine.")
				break
			}
		}
		slices.Sort(skipped)
		if len(known) > 0 {
			tests.NotChecked = append(tests.NotChecked, fmt.Sprintf("What these %d tests cover, because they fail on main too: %s.", len(known), list(known)))
		}
		if len(skipped) > 0 {
			tests.NotChecked = append(tests.NotChecked, fmt.Sprintf("What these %d tests cover, because they are skipped: %s.", len(skipped), list(skipped)))
		}
		good := fmt.Sprintf("%d tests, no worse than on main.", reported)
		if names := namesOf(removed, func(rule.ChangedTest) bool { return true }); len(names) > 0 {
			good += fmt.Sprintf(" Removed, because the plan names a criterion for them (%d): %s.", len(names), list(names))
			tests.NotChecked = append(tests.NotChecked, fmt.Sprintf("What these %d removed tests of main showed, and whether the criterion asks for their removal: %s.", len(names), list(names)))
		}
		if err := j.judge(Tests, &tests, rule.Tests{Comparisons: tests.Comparison, Removed: removed}, problems, good); err != nil {
			return err
		}
		results = append(results, tests)
		return nil
	})
	return results, err
}

// ran is the typed result of commands, without their output.
func ran(commands []Command) rule.Commands {
	var all rule.Commands
	for _, c := range commands {
		all.Commands = append(all.Commands, rule.Command{Run: c.Run, ExitCode: c.ExitCode, Seconds: c.Seconds})
	}
	return all
}

// linted is ran for the linters, with what they do on main.
func (j *job) linted(commands []Command) rule.Commands {
	all := ran(commands)
	for i, c := range all.Commands {
		all.Commands[i].FailedOnMain = slices.Contains(j.baseline.LintFailed, c.Run)
	}
	return all
}

// compare runs the tests and compares each command with main. leftOut says which
// tests of main are not there; nil: none. onlyMain: the
// sandbox has no other tests than those of main, so a command without one does
// not run.
func (p place) compare(ctx context.Context, result *Result, leftOut func(string) bool, onlyMain bool) (problems []string, err error) {
	hung, wrong := false, false
	for i, tests := range p.job.spec.Tests {
		if gone := slices.Sorted(maps.Keys(p.job.baseline.Commands[i].Tests)); onlyMain && leftOut != nil && len(gone) > 0 && !slices.ContainsFunc(gone, func(name string) bool { return !leftOut(name) }) {
			// Many tools say that it is an error to have no test.
			result.Comparison = append(result.Comparison, Comparison{LeftOut: gone})
			continue
		}
		command, err := p.test(ctx, tests)
		if err != nil {
			return nil, err
		}
		comparison := compare(p.job.baseline.Commands[i], command.Outcomes, command.ExitCode, p.job.quarantine, leftOut)
		if timedOut(command, p.job.spec.TimeoutMinutes) {
			comparison.Unexplained = fmt.Sprintf("the tests reached their time limit of %d minutes and were ended", p.job.spec.TimeoutMinutes)
			hung, wrong = true, wrong || len(comparison.Skipped) > 0 || len(without(comparison.Failed, command.Unfinished)) > 0
		} else {
			wrong = wrong || len(problemsOf(comparison)) > 0
		}
		result.Commands = append(result.Commands, command)
		result.Comparison = append(result.Comparison, comparison)
		problems = append(problems, problemsOf(comparison)...)
	}
	result.TimedOut = hung && !wrong
	return problems, nil
}

// timedOut says whether a command was ended at its time limit. The exit code alone
// does not: a command can choose it, and a process without memory has it too.
func timedOut(c Command, minutes int) bool {
	return (c.ExitCode == 124 || c.ExitCode == 137) && c.Seconds >= float64(60*minutes)
}

// reproduction runs the tests of the change on the code of main, where a new one
// must fail. Passing afterwards is what the gate before found. A report that is
// always good is caught here too.
func (j *job) reproduction(ctx context.Context) (Result, error) {
	after := j.of(Tests)
	content := j.before.files.filter(j.isCode).with(j.after.files.filter(j.isTest), "")
	result := Result{NotChecked: []string{
		"Whether the new test shows the problem of the work item, and whether the fix is right in other cases. Passing tests do not show that: of twelve changes in the baseline, three were wrong although every test passed. Nobody has reviewed this change yet.",
	}}
	var also []string // new tests that say nothing about the bug
	var missing []string
	ended := false
	err := j.in(ctx, content, len(j.spec.Build)+len(j.spec.Tests), false, func(p place) error {
		// It may fail, because new tests can need new code.
		building, _, err := p.all(ctx, j.spec.Build)
		if err != nil {
			return err
		}
		result.Commands = building
		for i, tests := range j.spec.Tests {
			command, err := p.test(ctx, tests)
			if err != nil {
				return err
			}
			result.Commands = append(result.Commands, command)
			ended = ended || slices.Contains([]int{124, 137, noExit}, command.ExitCode)
			for _, name := range after.Comparison[i].New {
				if after.Commands[i].Outcomes[name] != environment.Passed {
					continue
				}
				switch command.Outcomes[name] {
				case environment.Failed:
					result.Reproduced = append(result.Reproduced, name)
				case environment.Passed:
					also = append(also, name)
				default:
					missing = append(missing, name)
				}
			}
		}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	var problems []string
	if len(result.Reproduced) == 0 {
		problems = append(problems, "A bug fix needs a new test, with a name of its own, that fails on the code before the change and passes after it.")
		switch {
		case len(also)+len(missing) == 0:
			problems = append(problems, "The change has no new test.")
		case len(also) > 0:
			problems = append(problems, "These new tests also pass on the old code: "+list(also)+".")
		}
		switch {
		case len(missing) == 0:
		case ended:
			problems = append(problems, "The tests did not come to an end on the old code, so these new tests have no result there: "+list(missing)+". If the bug is an endless loop or a crash, give the new test a short time limit of its own, or let it start the code in another process, so that the test fails and the others go on.")
		default:
			problems = append(problems, "These new tests do not run on the old code, perhaps because they or their neighbours need code that is new: "+list(missing)+". Write the test with what the old code has, and keep tests of new functions apart from it.")
		}
	}
	found := rule.Reproduction{Failed: result.Reproduced, Passed: also, NoResult: missing}
	err = j.judge(Reproduction, &result, found, problems, "Fail on the old code and pass now: "+list(result.Reproduced)+".")
	return result, err
}

// existing runs the tests as they are on main on the new code. So it does not
// matter what the change did to them. Two things differ from main: names that the
// product and its tests changed together, and the tests that a plan may change
// are not there.
func (j *job) existing(ctx context.Context) (Result, error) {
	result := Result{NotChecked: []string{"Behaviour that no test of main covers."}}
	tests, err := j.testsOfMain(ctx)
	if err != nil {
		return Result{}, err
	}
	content := j.after.files.filter(j.isCode).with(tests.files, "")
	installing := j.installing()
	preparing := slices.Concat(installing, j.spec.Build)
	err = j.in(ctx, content, len(preparing)+len(j.spec.Tests), len(installing) > 0, func(p place) error {
		// It may fail, when it needs files that belong to the tests. Then the
		// tests do, too.
		building, unbuilt, err := p.all(ctx, preparing)
		if err != nil {
			return err
		}
		if len(unbuilt) > 0 {
			result.NotChecked = append(result.NotChecked, "Whether the new code builds with the tests of main. It does not, but the tests ran: "+strings.Join(unbuilt, " "))
		}
		problems, err := p.compare(ctx, &result, tests.leftOut, true)
		if err != nil {
			return err
		}
		result.Commands = append(building, result.Commands...)
		if len(problems) > 0 {
			problems = append([]string{"The tests as they are on main do not pass with the new code. If a test was wrong, a person must change it."}, problems...)
		}
		found := rule.ExistingTests{Comparisons: result.Comparison, LeftOut: tests.out, Renames: tests.renames}
		good := "The tests as they are on main pass with the new code."
		if len(tests.renames) > 0 {
			good += fmt.Sprintf(" They got the new names of what the change renamed in the product (%d): %s.", len(tests.renames), renamesOf(tests.renames))
		}
		if names := namesOf(tests.out, func(rule.ChangedTest) bool { return true }); len(names) > 0 {
			good += fmt.Sprintf(" Left out, because they changed and the plan names a criterion for them (%d): %s.", len(names), list(names))
			result.NotChecked = append(result.NotChecked, fmt.Sprintf("What these %d tests of main showed, because the plan may change them: %s.", len(names), list(names)))
		}
		if slices.ContainsFunc(tests.out, func(t rule.ChangedTest) bool { return !t.Allowed || t.Criterion == 0 }) {
			result.TimedOut = false // the rule refuses that too
		}
		return j.judge(ExistingTests, &result, found, problems, good)
	})
	return result, err
}
