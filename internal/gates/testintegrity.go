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
)

// testIntegrity compares the tests of main with those of the change. It reads
// files and runs nothing, so it needs no sandbox.
func (j *job) testIntegrity(ctx context.Context) (Result, error) {
	result := Result{NotChecked: []string{
		"Whether a new test or a new assertion proves anything, and helpers for tests that are outside of the test files.",
	}}
	before, after, large, err := j.testsOf(ctx)
	if err != nil {
		return Result{}, err
	}
	compared := integrity.Compare(before, after, j.isTest)
	allowed, why := AllowedTests(j.change.Work)
	found := rule.TestIntegrity{Unreadable: slices.Concat(large, compared.Unreadable), OnlyAdded: compared.OnlyAdded}
	for _, c := range compared.Changed {
		t := rule.ChangedTest{File: c.File, Name: c.Name, How: c.How, Cause: c.Cause}
		if entry, ok := allows(allowed, c.File, c.Name); ok {
			t.Allowed, t.Criterion, t.Reason = true, entry.Criterion, entry.Reason
		}
		found.Changed = append(found.Changed, t)
	}

	var problems, good []string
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
	if len(problems) > 0 {
		problems = append([]string{"The change alters tests that exist. Leave them and what they use as they are, and write new tests with names of their own next to them."}, problems...)
		if why == "" {
			why = "The plan does not name these."
		}
		problems = append(problems, "An existing test may only change if an acceptance criterion asks for it, and the plan names the test with that criterion in changed_tests. "+why)
	}
	if len(found.Unreadable) > 0 {
		problems = append(problems, "tada cannot tell the tests in these files apart, so nothing that they had may change, and the plan cannot allow it. Put new tests into a new file: "+list(found.Unreadable)+".")
	}
	if names := namesOf(found.Changed, func(t rule.ChangedTest) bool { return t.Allowed }); len(names) > 0 {
		good = append(good, fmt.Sprintf("%s(%d): %s%s", changedByPlan, len(names), list(names), notChecked))
	}
	good = append(good, "No other test of main is gone, skipped or loosened.")
	if len(found.OnlyAdded) > 0 {
		result.NotChecked = append(result.NotChecked, "What the new lines in these test files do, because tada does not read their language. Nothing that was there is gone: "+list(found.OnlyAdded)+".")
	}
	if len(compared.Ignored) > 0 {
		result.NotChecked = append(result.NotChecked, "Whether the tests in these files use something that changed, because tada cannot read them: "+list(compared.Ignored)+".")
	}
	err = j.judge(TestIntegrity, &result, found, problems, strings.Join(good, " "))
	return result, err
}

const (
	changedByPlan = "Existing tests that changed because the plan names a criterion for them "
	notChecked    = ". Nobody has checked that the criterion asks for it."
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
		if integrity.Concerns(name, j.isTest) {
			changed[name] = true
		}
	}
	before, after = map[string][]byte{}, map[string][]byte{}
	if len(changed) == 0 {
		return before, after, nil, nil
	}
	wanted := func(name string) bool { return changed[name] || integrity.Reads(name, j.isTest) }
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
