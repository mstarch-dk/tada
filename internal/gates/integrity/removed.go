package integrity

import (
	"maps"
	"slices"
	"strings"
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
func Removed(before, after map[string][]byte, isTest func(string) bool) Without {
	var found Without
	broken := map[string]bool{}
	for _, l := range languages {
		parse := func(files map[string][]byte) *side {
			var units []*unit
			for _, name := range slices.Sorted(maps.Keys(files)) {
				if readerOf(name, isTest) != l {
					continue
				}
				made, err := l.read(name, files[name])
				if err != nil {
					broken[name] = true
					continue
				}
				units = append(units, made...)
			}
			return newSide(units)
		}
		old, now := parse(before), parse(after)
		var added []*unit // that are new or differ
		for _, u := range now.units {
			if u.test {
				found.There = append(found.There, Change{File: u.file, Name: u.name})
			}
			if !slices.ContainsFunc(old.byKey[u.key], func(was *unit) bool { return (&comparison{}).equal(was.text, u.text) }) {
				added = append(added, u)
			}
		}
		for _, u := range old.units {
			if !u.test {
				continue
			}
			change := Change{File: u.file, Name: u.name, How: Deleted}
			if len(now.byKey[u.key]) == 0 && !slices.ContainsFunc(added, func(other *unit) bool { return holds(other, u, old.byKey[other.key]) }) {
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
func holds(u, test *unit, before []*unit) bool {
	c := &comparison{known: test.words}
	in := func(u *unit) bool { return c.within(u.text, test, u.name) }
	return in(u) && !slices.ContainsFunc(before, in) || c.steps > maxSteps
}

// within looks for the body of a test in a statement and in all that is in it. A
// test without a body is compared as a whole, apart from its name.
func (c *comparison) within(s statement, test *unit, name string) bool {
	body := test.text.blocks
	if len(body) == 0 || len(body[len(body)-1]) == 0 {
		whole, was := s, test.text
		whole.tokens, was.tokens = unnamed(s.tokens, name), unnamed(was.tokens, test.name)
		return c.equal(was, whole)
	}
	for _, block := range s.blocks {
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
