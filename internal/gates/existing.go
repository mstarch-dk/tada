package gates

import (
	"context"
	"path"
	"strings"

	"golang.org/x/mod/modfile"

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
	left := integrity.LeaveOut(c.before, c.after, j.isTest, func(t integrity.Change) bool {
		_, ok := allows(allowed, t.File, t.Name)
		return ok
	})
	if len(left.Out) == 0 {
		return all, nil
	}
	for name, content := range left.Files {
		put(name, content)
	}
	modules := map[string][]byte{} // by object
	isModule := func(name string) bool { return path.Base(name) == "go.mod" }
	mods := j.before.files.filter(isModule)
	if err := j.change.Repository.contents(ctx, modules, mods); err != nil {
		return mainTests{}, err
	}
	module := func(directory string) string {
		return modfile.ModulePath(modules[mods[path.Join(directory, "go.mod")].object])
	}
	names := func(tests []integrity.Change) map[string]bool {
		found := map[string]bool{}
		for _, t := range tests {
			for _, name := range reported(t.File, t.Name, module) {
				found[name] = true
			}
		}
		return found
	}
	out, in := names(left.Out), names(left.In)
	all.leftOut = func(name string) bool { return has(out, name) && !has(in, name) }
	for _, t := range left.Out {
		all.out = append(all.out, changedTest(t, allowed))
	}
	return all, nil
}

// has says whether a name in a report is one of the tests, or a part of one: a
// subtest of Go, or a test of pytest with its parameters.
func has(tests map[string]bool, name string) bool {
	if tests[name] {
		return true
	}
	for i, r := range name {
		if (r == '/' || r == '[') && tests[name[:i]] {
			return true
		}
	}
	return false
}

// reported returns the names that a test can have in the results of a command.
// module returns the path of the Go module of a directory, or nothing.
func reported(file, name string, module func(directory string) string) []string {
	if name == "" { // data
		return nil
	}
	if strings.HasSuffix(file, ".go") {
		for root := path.Dir(file); ; root = path.Dir(root) {
			if of := module(root); of != "" {
				inside := strings.TrimPrefix(path.Dir(file), root+"/")
				if inside == root {
					inside = ""
				}
				return []string{path.Join(of, inside) + "." + name}
			}
			if root == "." || root == "/" {
				return nil
			}
		}
	}
	// pytest names the module from the directory where it begins, which can be one
	// below that of the repository.
	parts := strings.Split(strings.TrimSuffix(file, path.Ext(file)), "/")
	test := strings.ReplaceAll(name, "::", ".")
	var all []string
	for i := range parts {
		all = append(all, strings.Join(parts[i:], ".")+"."+test)
	}
	return all
}
