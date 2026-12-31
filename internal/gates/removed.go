package gates

import (
	"context"
	"slices"

	"tada/internal/gates/integrity"
	"tada/internal/gates/rule"
)

// removedTests returns the tests of main that the change removed and that its
// plan may remove, by AllowedTests. gone says whether a name in a report can only
// be one of them. Every doubt means that it can be another test, which then has
// to report. Nil: there is none.
func (j *job) removedTests(ctx context.Context) (removed []rule.ChangedTest, gone func(name string) bool, err error) {
	allowed, _ := AllowedTests(j.change.Work)
	if len(allowed) == 0 {
		return nil, nil, nil
	}
	c, err := j.compareTests(ctx)
	if err != nil {
		return nil, nil, err
	}
	found := integrity.Removed(j.languages, c.before, c.after, j.isTest)
	there := found.There
	for _, t := range found.Gone {
		if entry := changedTest(t, allowed); entry.Allowed {
			removed = append(removed, entry)
		} else {
			there = append(there, t)
		}
	}
	if len(removed) == 0 {
		return nil, nil, nil
	}
	// Nobody knows which tests are in a file that cannot be read.
	for _, file := range slices.Concat(found.Unreadable, c.large, c.Unread) {
		for _, t := range removed {
			there = append(there, integrity.Change{File: file, Name: t.Name})
		}
	}
	was, err := j.forNames(ctx, j.before.files)
	if err != nil {
		return nil, nil, err
	}
	is, err := j.forNames(ctx, j.after.files)
	if err != nil {
		return nil, nil, err
	}
	out, in := map[string]bool{}, map[string]bool{}
	for _, t := range removed {
		for _, name := range j.languages.Reported(t.File, t.Name, was) {
			out[name] = true
		}
	}
	for _, t := range there {
		for _, name := range slices.Concat(j.languages.Reported(t.File, t.Name, was), j.languages.Reported(t.File, t.Name, is)) {
			in[name] = true
		}
	}
	return removed, func(name string) bool { return j.has(out, name) && !j.has(in, name) }, nil
}
