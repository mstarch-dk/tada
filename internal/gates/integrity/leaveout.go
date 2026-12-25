package integrity

import (
	"bytes"
	"maps"
	"slices"
)

// Left is what stays of the tests from before a change without some of them.
type Left struct {
	// Files are those that differ from before. Nil: the file is gone.
	Files map[string][]byte
	// Out are the tests that are not there any more, and In all others.
	Out, In []Change
}

// LeaveOut takes the tests out that the change alters and that allowed names. It
// leaves every other test, also one that allowed names and that did not change. A
// file with data of tests becomes the one of the change. The arguments are those
// of Compare.
func LeaveOut(before, after map[string][]byte, isTest func(string) bool, allowed func(Change) bool) Left {
	left := Left{Files: map[string][]byte{}}
	for _, l := range languages {
		found := compareLanguage(l, before, after, isTest, &Result{})
		out := map[*unit]bool{}
		files := map[string]bool{}
		all := true
		for u, change := range found.tests {
			if allowed(change) {
				out[u], files[u.file] = true, true
			} else {
				all = false
			}
		}
		if len(out) > 0 && all {
			// Nothing that stays uses these, and they can need what the product does
			// not have any more.
			for u := range found.helpers {
				out[u], files[u.file] = true, true
			}
		}
		units := map[string][]*unit{}
		for _, u := range found.units {
			units[u.file] = append(units[u.file], u)
			if !u.test {
				continue
			}
			if out[u] {
				left.Out = append(left.Out, found.tests[u])
			} else {
				left.In = append(left.In, Change{File: u.file, Name: u.name})
			}
		}
		for name := range files {
			if content := l.without(before[name], units[name], out); !bytes.Equal(content, before[name]) {
				left.Files[name] = content
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(before)) {
		now, there := after[name]
		if there && bytes.Equal(before[name], now) || !Concerns(name, isTest) || readerOf(name, isTest) != nil || settingOf(name) != nil || !data.MatchString(name) {
			continue
		}
		change := Change{File: name, How: Changed}
		if !there {
			change.How = Deleted
		}
		if allowed(change) {
			left.Files[name] = now
			left.Out = append(left.Out, change)
		}
	}
	slices.SortFunc(left.Out, byName)
	slices.SortFunc(left.In, byName)
	return left
}
