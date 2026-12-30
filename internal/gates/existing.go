package gates

import (
	"context"

	"tada/internal/gates/integrity"
	"tada/internal/gates/rule"
)

// mainTests are what existing_tests runs.
type mainTests struct {
	files files
	out   []rule.ChangedTest
	// leftOut says whether a name in a report can only be one of those that are
	// out. Nil: none is.
	leftOut func(name string) bool
	renames []rule.Rename
}

// testsOfMain makes the tests of main ready for the new code. By AllowedTests, a
// plan can take tests away, and only those that it names and that did change.
func (j *job) testsOfMain(ctx context.Context) (mainTests, error) {
	c, err := j.compareTests(ctx)
	if err != nil {
		return mainTests{}, err
	}
	all := mainTests{files: j.before.files.filter(j.isTest), renames: c.renames}
	put := func(name string, content []byte) {
		if _, there := all.files[name]; !there { // such as the settings of a project: they come with the code
			return
		}
		if content == nil {
			delete(all.files, name)
			return
		}
		text := string(content)
		all.files[name] = file{mode: all.files[name].mode, size: int64(len(text)), made: &text}
	}
	for name, renamed := range c.renamed {
		if renamed {
			put(name, c.before[name])
		}
	}
	allowed, _ := AllowedTests(j.change.Work)
	if len(allowed) == 0 {
		return all, nil
	}
	left := integrity.LeaveOut(j.languages, c.before, c.after, j.isTest, func(t integrity.Change) bool {
		_, ok := allows(allowed, t.File, t.Name)
		return ok
	})
	if len(left.Out) == 0 {
		return all, nil
	}
	for name, content := range left.Files {
		put(name, content)
	}
	read, err := j.forNames(ctx, j.before.files)
	if err != nil {
		return mainTests{}, err
	}
	names := func(tests []integrity.Change) map[string]bool {
		found := map[string]bool{}
		for _, t := range tests {
			for _, name := range j.languages.Reported(t.File, t.Name, read) {
				found[name] = true
			}
		}
		return found
	}
	out, in := names(left.Out), names(left.In)
	all.leftOut = func(name string) bool { return j.has(out, name) && !j.has(in, name) }
	for _, t := range left.Out {
		all.out = append(all.out, changedTest(t, allowed))
	}
	return all, nil
}

// forNames returns what reads the files that decide how a test is named in the
// results. It returns nothing for other files.
func (j *job) forNames(ctx context.Context, all files) (func(file string) []byte, error) {
	contents := map[string][]byte{} // by object
	found := all.filter(j.languages.NeededForNames)
	if err := j.change.Repository.contents(ctx, contents, found); err != nil {
		return nil, err
	}
	return func(file string) []byte { return contents[found[file].object] }, nil
}

// has says whether a name in a report is one of the tests, or a case of one.
func (j *job) has(tests map[string]bool, name string) bool {
	if tests[name] {
		return true
	}
	for i, r := range name {
		if j.languages.BeginsCase(r) && tests[name[:i]] {
			return true
		}
	}
	return false
}
