package gates

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"tada/internal/gates/integrity"
	"tada/internal/gates/rule"
	"tada/internal/language"
)

// testIntegrity compares the tests of main with those of the change. It reads
// files and runs nothing, so it needs no sandbox.
func (j *job) testIntegrity(ctx context.Context) (Result, error) {
	result := Result{NotChecked: []string{
		"Whether a new test or a new assertion proves anything, and helpers for tests that are outside of the test files.",
	}}
	compared, err := j.compareTests(ctx)
	if err != nil {
		return Result{}, err
	}
	allowed, why := AllowedTests(j.change.Work)
	found := compared.found(allowed)
	var good []string
	problems := differences(found)
	if len(problems) > 0 {
		problems = append([]string{"The change alters tests that exist. Leave them and what they use as they are, and write new tests with names of their own next to them."}, problems...)
		if why == "" {
			why = "The plan does not name these."
		}
		problems = append(problems, "An existing test may only change if an acceptance criterion asks for it, and the plan names the test with that criterion in changed_tests. "+why,
			renameRule)
	}
	if len(found.Unreadable) > 0 {
		problems = append(problems, "tada cannot read these test files, so nothing that they had may change, and the plan cannot allow it. Put new tests into a new file: "+list(found.Unreadable)+".")
	}
	if names := namesOf(found.Changed, func(t rule.ChangedTest) bool { return t.Allowed }); len(names) > 0 {
		good = append(good, fmt.Sprintf("%s(%d): %s%s", changedByPlan, len(names), list(names), notChecked))
	}
	if len(found.Renames) > 0 {
		good = append(good, fmt.Sprintf("%s(%d): %s%s", renamedInTests, len(found.Renames), renamesOf(found.Renames), nothingElse))
	}
	good = append(good, "No other test of main is gone, skipped or loosened, as far as tada can tell tests apart.")
	compared.unread(&result)
	found.Levels = j.levels()
	found.Unread = j.forPerson(compared.Unread)
	if err = j.judge(TestIntegrity, &result, found, problems, strings.Join(good, " ")); err != nil || len(found.Unread) == 0 {
		return result, err
	}
	// Not up to the rule, as for the quarantine: a person has to look, and the agent
	// could repair nothing (ADR-0045).
	unread := unreadText(found.Unread)
	if result.Outcome == Failed {
		result.NotChecked = append(result.NotChecked, unread)
		return result, nil
	}
	result.Outcome = Warned
	result.Summary += " " + unread
	return result, nil
}

const (
	unreadTests = "These test files of main changed, and tada cannot tell the tests in them apart, so a person has to look at them "
	nobodyKnows = ". Nobody has checked whether a test is weaker or gone."
)

func unreadText(files []rule.UnreadFile) string {
	var names, notRun []string
	for _, f := range files {
		names = append(names, f.File)
		if f.How == integrity.Deleted {
			names[len(names)-1] += " (deleted)"
		}
		if f.NotRun {
			notRun = append(notRun, f.File)
		}
	}
	text := fmt.Sprintf("%s(%d): %s%s", unreadTests, len(names), list(names), nobodyKnows)
	if len(notRun) > 0 {
		text += " The environment does not name these as tests, so existing_tests does not run them as they were: " + list(notRun) + "."
	}
	return text
}

// UnreadTests returns the names of the test files that only a person can judge,
// from the summary of a result of test_integrity that warned, or nothing.
func UnreadTests(summary string) string {
	_, names, _ := strings.Cut(summary, unreadTests)
	names, _, _ = strings.Cut(names, nobodyKnows)
	return names
}

// levels of the languages whose test files changed.
func (j *job) levels() (all []rule.LanguageLevel) {
	for _, name := range changes(j.before.files, j.after.files) {
		if !integrity.Concerns(j.languages, name, j.isTest) {
			continue
		}
		if p := j.languages.Of(name); p != nil {
			level := rule.LanguageLevel{Language: p.Name, Level: string(p.Level(language.TestChanges))}
			if !slices.Contains(all, level) {
				all = append(all, level)
			}
		}
	}
	return all
}

// unchangedTests is stricter: the tests of main have to be as they were. They may
// only have the new names of the product.
func (j *job) unchangedTests(ctx context.Context) (Result, error) {
	result := Result{NotChecked: []string{"Behaviour that no test of main covers, and helpers for tests that are outside of the test files."}}
	compared, err := j.compareTests(ctx)
	if err != nil {
		return Result{}, err
	}
	found := compared.found(nil)
	problems := differences(found)
	if len(found.Extended) > 0 {
		problems = append(problems, fmt.Sprintf("These tests have more than on main (%d): %s.", len(found.Extended), list(found.Extended)))
	}
	// The rule knows only these, also in older definitions.
	found.Unreadable = slices.Concat(found.Unreadable, compared.Unread)
	if files := slices.Concat(found.Unreadable, found.OnlyAdded); len(files) > 0 {
		problems = append(problems, "tada cannot tell the tests in these files apart, so they have to be as they are on main: "+list(files)+".")
	}
	if len(problems) > 0 {
		problems = append([]string{"A refactoring changes no test that exists, because only tests as they were show that the behaviour is the same. Leave them as they are, and write new tests with names of their own next to them."}, problems...)
		problems = append(problems, renameRule)
	}
	good := "The tests of main are as they were."
	if len(found.Renames) > 0 {
		good = fmt.Sprintf("%s(%d): %s%s %s", renamedInTests, len(found.Renames), renamesOf(found.Renames), nothingElse, good)
	}
	compared.unread(&result)
	err = j.judge(UnchangedTests, &result, found, problems, good)
	return result, err
}

// renameRule tells the agent what a pure rename is.
const renameRule = "If you renamed something of the product: the tests may use its new name without an entry in the plan. " +
	"Then nothing else in them may differ, the old name has to be gone in the product, and the new one may not be in main."

// compared is what a change did to the tests of main.
type compared struct {
	integrity.Result
	// before are the tests of main, with the new names of the product, and after
	// those of the change.
	before, after map[string][]byte
	large         []string // that changed and cannot be read
	renames       []rule.Rename
	// renamed are the files of main that got a new name.
	renamed map[string]bool
}

// maxProduct is how much of a product tada reads to look for new names, in bytes.
const maxProduct = 200 << 20

// compareTests reads both versions once for all gates of a change.
func (j *job) compareTests(ctx context.Context) (*compared, error) {
	if j.tests != nil {
		return j.tests, nil
	}
	c := &compared{renamed: map[string]bool{}}
	var err error
	if c.before, c.after, c.large, err = j.testsOf(ctx); err != nil {
		return nil, err
	}
	c.Result = integrity.Compare(j.languages, c.before, c.after, j.isTest)
	if len(c.Changed)+len(c.Unreadable) > 0 {
		was, is, err := j.product(ctx)
		if err != nil {
			return nil, err
		}
		made, renames := integrity.Renamed(j.languages, c.before, c.after, was, is, j.isTest)
		// Without this, a wrong guess could only make it worse.
		if again := integrity.Compare(j.languages, made, c.after, j.isTest); len(renames) > 0 && len(again.Changed)+len(again.Unreadable) < len(c.Changed)+len(c.Unreadable) {
			for name := range made {
				c.renamed[name] = string(made[name]) != string(c.before[name])
			}
			c.before, c.Result = made, again
			for _, r := range renames {
				c.renames = append(c.renames, rule.Rename{Old: r.Old, New: r.New, File: r.File})
			}
		}
	}
	// One of main that is too large says as little as any other in such a language. A
	// new one has no name of main, and stays in large.
	c.large = slices.DeleteFunc(c.large, func(name string) bool {
		_, old := j.before.files[name]
		if old = old && integrity.ByFile(j.languages, name); old {
			c.Unread = append(c.Unread, name)
		}
		return old
	})
	slices.Sort(c.Unread)
	j.tests = c
	return c, nil
}

// product reads the code of both versions, or nothing if none changed or it is
// too large to look for names in all of it.
func (j *job) product(ctx context.Context) (was, is map[string][]byte, err error) {
	wanted := func(name string) bool { return integrity.ProductFile(j.languages, name, j.isTest) }
	if !slices.ContainsFunc(changes(j.before.files, j.after.files), wanted) {
		return nil, nil, nil
	}
	before, after := j.before.files.filter(wanted), j.after.files.filter(wanted)
	var total int64
	for _, some := range []files{before, after} {
		for _, f := range some {
			if total += f.size; f.size > maxRead || f.mode == link || f.mode == submodule {
				return nil, nil, nil
			}
		}
	}
	if total > maxProduct {
		return nil, nil, nil
	}
	contents := map[string][]byte{}
	if err := j.change.Repository.contents(ctx, contents, before, after); err != nil {
		return nil, nil, err
	}
	was, is = map[string][]byte{}, map[string][]byte{}
	for name, f := range before {
		was[name] = contents[f.object]
	}
	for name, f := range after {
		is[name] = contents[f.object]
	}
	return was, is, nil
}

// found is the typed result, with the entries of a plan that allow a change.
func (c *compared) found(allowed []AllowedTest) rule.TestIntegrity {
	found := rule.TestIntegrity{Unreadable: slices.Concat(c.large, c.Unreadable), OnlyAdded: c.OnlyAdded, Renames: c.renames}
	for _, t := range c.Changed {
		found.Changed = append(found.Changed, changedTest(t, allowed))
	}
	for _, t := range c.Extended {
		found.Extended = append(found.Extended, rule.ChangedTest{File: t.File, Name: t.Name}.ID())
	}
	return found
}

// forPerson are the files that only a person can judge.
func (j *job) forPerson(names []string) (files []rule.UnreadFile) {
	for _, name := range names {
		f := rule.UnreadFile{File: name, How: integrity.Changed, Language: j.languages.Of(name).Name, NotRun: !j.isTest(name)}
		if _, there := j.after.files[name]; !there {
			f.How = integrity.Deleted
		}
		files = append(files, f)
	}
	return files
}

func changedTest(c integrity.Change, allowed []AllowedTest) rule.ChangedTest {
	t := rule.ChangedTest{File: c.File, Name: c.Name, How: c.How, Cause: c.Cause}
	if entry, ok := allows(allowed, c.File, c.Name); ok {
		t.Allowed, t.Criterion, t.Reason = true, entry.Criterion, entry.Reason
	}
	return t
}

// unread tells the person who approves what nobody read.
func (c *compared) unread(result *Result) {
	if len(c.OnlyAdded) > 0 {
		result.NotChecked = append(result.NotChecked, "What the new lines in these test files do, because tada does not read their language. Nothing that was there is gone: "+list(c.OnlyAdded)+".")
	}
	if len(c.Ignored) > 0 {
		result.NotChecked = append(result.NotChecked, "Whether the tests in these files use something that changed, because tada cannot read them: "+list(c.Ignored)+".")
	}
}

// differences says how tests changed that no plan allows to.
func differences(found rule.TestIntegrity) (problems []string) {
	for _, how := range []struct{ how, text string }{
		{integrity.Deleted, "Deleted"}, {integrity.Skipped, "Skipped"},
		{integrity.Changed, "Changed, and not only with new assertions or new rows of a table"},
	} {
		if names := namesOf(found.Changed, func(t rule.ChangedTest) bool { return !t.Allowed && t.How == how.how && t.Cause == "" }); len(names) > 0 {
			problems = append(problems, fmt.Sprintf("%s (%d): %s.", how.text, len(names), list(names)))
		}
	}
	causes := map[string][]string{}
	for _, t := range found.Changed {
		if !t.Allowed && t.Cause != "" {
			causes[t.Cause] = append(causes[t.Cause], t.ID())
		}
	}
	for _, cause := range slices.Sorted(maps.Keys(causes)) {
		problems = append(problems, fmt.Sprintf("You changed %s, and these tests use it (%d): %s.", cause, len(causes[cause]), list(causes[cause])))
	}
	return problems
}

const (
	changedByPlan = "Existing tests that changed because the plan names a criterion for them "
	notChecked    = ". Nobody has checked that the criterion asks for it."

	renamedInTests = "Names that changed in the product, and with it in the tests "
	nothingElse    = ". Nothing else that these tests had differs."
)

// ChangedTests returns the names of the changed tests from the summary of a
// result of test_integrity that is good, or nothing. They are names of main.
func ChangedTests(summary string) string {
	names, ok := strings.CutPrefix(summary, changedByPlan)
	if !ok {
		return ""
	}
	names, _, _ = strings.Cut(names, notChecked)
	return names
}

// Renames returns the names that changed in the product and in its tests, such as
// Price → Cost, from the summary of a result that is good, or nothing. The new
// ones are from the change. Each is one word.
func Renames(summary string) string {
	if ChangedTests(summary) != "" {
		_, summary, _ = strings.Cut(summary, notChecked+" ")
	}
	names, ok := strings.CutPrefix(summary, renamedInTests)
	if !ok {
		return ""
	}
	names, _, _ = strings.Cut(names, nothingElse)
	return names
}

func renamesOf(renames []rule.Rename) string {
	names := make([]string, len(renames))
	for i, r := range renames {
		names[i] = r.String()
	}
	return list(names)
}

func namesOf(tests []rule.ChangedTest, which func(rule.ChangedTest) bool) []string {
	var names []string
	for _, t := range tests {
		if which(t) {
			names = append(names, t.ID())
		}
	}
	return names
}

// testsOf reads the test files of both versions, or nothing if none changed.
// large are those of them that changed and are too large to read.
func (j *job) testsOf(ctx context.Context) (before, after map[string][]byte, large []string, err error) {
	changed := map[string]bool{}
	for _, name := range changes(j.before.files, j.after.files) {
		if integrity.Concerns(j.languages, name, j.isTest) {
			changed[name] = true
		}
	}
	before, after = map[string][]byte{}, map[string][]byte{}
	if len(changed) == 0 {
		return before, after, nil, nil
	}
	wanted := func(name string) bool { return changed[name] || integrity.Reads(j.languages, name, j.isTest) }
	contents := map[string][]byte{} // by object
	if err := j.change.Repository.contents(ctx, contents, j.before.files.filter(wanted), j.after.files.filter(wanted)); err != nil {
		return nil, nil, nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(changed)) {
		for _, version := range []files{j.before.files, j.after.files} {
			if f, there := version[name]; there && contents[f.object] == nil {
				large = append(large, name)
				break
			}
		}
	}
	for _, side := range []struct {
		from files
		to   map[string][]byte
	}{{j.before.files, before}, {j.after.files, after}} {
		for name, f := range side.from {
			if content := contents[f.object]; content != nil && wanted(name) && !slices.Contains(large, name) {
				side.to[name] = content
			}
		}
	}
	return before, after, large, nil
}

// contents reads the files at once. One that is too large, or is no file, is
// left out.
func (r Repository) contents(ctx context.Context, into map[string][]byte, all ...files) error {
	var objects []string
	for _, some := range all {
		for _, f := range some {
			if f.mode != submodule && f.mode != link && f.size <= maxRead {
				objects = append(objects, f.object)
			}
		}
	}
	slices.Sort(objects)
	objects = slices.Compact(objects)
	if len(objects) == 0 {
		return nil
	}
	return r.read(ctx, objects, func(i int, _ int64, content io.Reader) error {
		data, err := io.ReadAll(content)
		into[objects[i]] = append([]byte{}, data...) // not nil, also if it is empty
		return err
	})
}
