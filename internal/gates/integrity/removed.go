package integrity

import (
	"maps"
	"slices"
	"strings"

	"tada/internal/language"
	"tada/internal/language/code"
)

// Without says what a change took away from the tests.
type Without struct {
	// Gone are the tests from before that are in no test file any more, also not
	// under another name or as a part of something else.
	Gone []Change
	// There are all other tests of both versions.
	There []Change
	// Unreadable are test files of either version that nothing here can read, so
	// that any test can be in them.
	Unreadable []string
}

// Removed looks for the tests that a change took away. It is stricter than
// Compare, for which a test with a new name is deleted, too. In doubt a test
// counts as there. The arguments are those of Compare.
func Removed(all language.Set, before, after map[string][]byte, isTest func(string) bool) Without {
	var found Without
	broken := map[string]bool{}
	for _, l := range all.Readers() {
		parse := func(files map[string][]byte) *code.Side {
			var units []*code.Unit
			for _, name := range slices.Sorted(maps.Keys(files)) {
				if readerOf(all, name, isTest) != l {
					continue
				}
				made, err := l.Read(name, files[name])
				if err != nil {
					broken[name] = true
					continue
				}
				units = append(units, made...)
			}
			return code.NewSide(units)
		}
		old, now := parse(before), parse(after)
		var added []*code.Unit // that are new or differ
		for _, u := range now.Units {
			if u.Test {
				found.There = append(found.There, Change{File: u.File, Name: u.Name})
			}
			if !slices.ContainsFunc(old.ByKey[u.Key], func(was *code.Unit) bool { return (&comparison{}).equal(was.Text, u.Text) }) {
				added = append(added, u)
			}
		}
		for _, u := range old.Units {
			if !u.Test {
				continue
			}
			change := Change{File: u.File, Name: u.Name, How: Deleted}
			if len(now.ByKey[u.Key]) == 0 && !slices.ContainsFunc(added, func(other *code.Unit) bool { return holds(other, u, old.ByKey[other.Key]) }) {
				found.Gone = append(found.Gone, change)
			} else {
				change.How = ""
				found.There = append(found.There, change)
			}
		}
	}
	found.Unreadable = slices.Sorted(maps.Keys(broken))
	slices.SortFunc(found.Gone, byName)
	slices.SortFunc(found.There, byName)
	return found
}

// holds says whether a unit has all that a test did, and did not have it before.
func holds(u, test *code.Unit, before []*code.Unit) bool {
	c := &comparison{known: test.Words}
	in := func(u *code.Unit) bool { return c.within(u.Text, test, u.Name) }
	return in(u) && !slices.ContainsFunc(before, in) || c.steps > maxSteps
}

// within looks for the body of a test in a statement and in all that is in it. A
// test without a body is compared as a whole, apart from its name.
func (c *comparison) within(s code.Statement, test *code.Unit, name string) bool {
	body := test.Text.Blocks
	if len(body) == 0 || len(body[len(body)-1]) == 0 {
		whole, was := s, test.Text
		whole.Tokens, was.Tokens = unnamed(s.Tokens, name), unnamed(was.Tokens, test.Name)
		return c.equal(was, whole)
	}
	for _, block := range s.Blocks {
		if c.extends(body[len(body)-1], block, true) {
			return true
		}
		for _, inner := range block {
			if c.within(inner, test, "") {
				return true
			}
		}
	}
	return false
}

// unnamed returns the tokens without the name of the unit.
func unnamed(tokens []string, name string) []string {
	if at := strings.LastIndexAny(name, ":."); at >= 0 {
		name = name[at+1:]
	}
	return slices.DeleteFunc(slices.Clone(tokens), func(token string) bool { return token == name })
}
