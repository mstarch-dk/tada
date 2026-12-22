package main

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// changes are the files that differ between two states of the repository.
type changes struct {
	files []string
	// images are the changed lines with the digest of an image, by file.
	images map[string][]string
	// targets of the Makefile that changed, with makeVariables for the lines
	// outside them.
	targets []string
}

// only keeps what is also in other: a file, an image line in it, a target.
func (c changes) only(other changes) changes {
	kept := changes{images: map[string][]string{}}
	for _, file := range c.files {
		if slices.Contains(other.files, file) {
			kept.files = append(kept.files, file)
			kept.images[file] = c.images[file]
		}
	}
	for _, target := range c.targets {
		if slices.Contains(other.targets, target) {
			kept.targets = append(kept.targets, target)
		}
	}
	return kept
}

// level says how much a change needs a check.
type level int

const (
	unaffected  level = iota
	recommended       // Claude decides from the meaning and risk of the change
	required          // make check runs it
)

// cause is the first file that needs a check, at the highest level.
type cause struct {
	file  string
	level level
}

// selector knows which checks a change affects.
type selector struct {
	checks []check
	// imports lists for each check the directories of its packages.
	imports map[string][]string
	// reaches has for each check the targets of the Makefile that it uses.
	reaches map[string]map[string]bool
}

// reason returns what affects the check most, or the level unaffected.
func (s selector) reason(c check, changed changes) cause {
	var found cause
	note := func(file string, l level) {
		if c.byHand {
			l = min(l, recommended)
		}
		if l > found.level {
			found = cause{file, l}
		}
	}
	for _, file := range changed.files {
		image := func(line string) bool { return strings.Contains(line, c.image) }
		if c.image != "" && slices.ContainsFunc(changed.images[file], image) {
			note(file, required)
		}
		if file == makefile {
			for _, target := range changed.targets {
				if target == makeVariables && slices.Contains(c.broad, makefile) {
					note(makefile+" ("+target+")", recommended)
				} else if s.reaches[c.name][target] {
					note(makefile+" (target "+target+")", required)
				}
			}
			continue
		}
		note(file, s.kind(c, file))
	}
	if c.e2e && found.level < required {
		if unknown := s.unknown(changed.files); unknown != "" {
			note(unknown+", which no rule in dev/affected/rules.go knows", required)
		}
	}
	return found
}

// kind says what a file other than the Makefile means for a check.
func (s selector) kind(c check, file string) level {
	if strings.HasSuffix(file, ".md") {
		if slices.Contains(c.paths, file) {
			return required
		}
		return unaffected
	}
	// A unit test does not change a service.
	unit := c.e2e && strings.HasSuffix(file, "_test.go") && !strings.HasPrefix(file, "dev/e2e/")
	switch {
	case matches(c.paths, file):
		if !unit {
			return required
		}
	case matches(c.broad, file):
		if unit {
			return unaffected
		}
		if matches(pinned, file) {
			return required
		}
		return recommended
	}
	if strings.HasSuffix(file, ".go") && !strings.HasSuffix(file, "_test.go") &&
		slices.Contains(s.imports[c.name], path.Dir(file)) {
		return required
	}
	return unaffected
}

// unknown returns the first file that has no rule, or "".
func (s selector) unknown(files []string) string {
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") || file == makefile || matches(quick, file) ||
			slices.ContainsFunc(s.checks, func(c check) bool { return s.kind(c, file) != unaffected }) {
			continue
		}
		return file
	}
	return ""
}

// step is a check with the answer whether it must run.
type step struct {
	check
	cause         // from the branch; level unaffected when it does not affect the check
	passed string // the commit of an earlier run that still counts
}

// plan compares what the branch itself changed with what changed since each
// check passed. A merge of main alone never repeats a check: main's own
// changes were tested on their branch, and the branch's own in the earlier run.
// When only broad files changed since a run, the check is recommended again.
func (s selector) plan(own changes, passed func(check string) []string, since func(commit string) (changes, error)) ([]step, error) {
	var steps []step
	for _, c := range s.checks {
		one := step{check: c, cause: s.reason(c, own)}
		if one.level != unaffected {
			for _, commit := range passed(c.name) {
				later, err := since(commit)
				if err != nil {
					return nil, fmt.Errorf("compare with %s: %w", commit, err)
				}
				now := s.reason(c, later)
				if now.level == unaffected {
					one.passed = commit
					break
				}
				if now.level < one.level {
					one.cause = cause{fmt.Sprintf("%s, since it passed on %.7s", now.file, commit), now.level}
				}
			}
		}
		steps = append(steps, one)
	}
	return steps, nil
}

// due returns the steps that run: the required ones, and those that with
// names, from WITH, whatever the rules say. "all" adds every recommended one.
func due(steps []step, with string) ([]step, error) {
	names := strings.FieldsFunc(with, func(r rune) bool { return r == ',' || r == ' ' })
	for _, name := range names {
		if name != "all" && !slices.ContainsFunc(steps, func(one step) bool { return one.named(name) }) {
			return nil, fmt.Errorf("WITH: no check is called %s", name)
		}
	}
	var chosen []step
	for _, one := range steps {
		asked := slices.ContainsFunc(names, one.named) || slices.Contains(names, "all") && one.level == recommended
		if one.passed == "" && (one.level == required || asked) {
			chosen = append(chosen, one)
		}
	}
	return chosen, nil
}

// named compares with a name in which a space may be a hyphen.
func (c check) named(name string) bool {
	return c.name == name || strings.ReplaceAll(c.name, " ", "-") == name
}
