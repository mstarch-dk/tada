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
}

// selector knows which checks a change affects.
type selector struct {
	checks []check
	// imports lists for each check the directories of its packages.
	imports map[string][]string
}

// reason returns the first file that affects the check, or "".
func (s selector) reason(c check, changed changes) string {
	for _, file := range changed.files {
		image := func(line string) bool { return strings.Contains(line, c.image) }
		if s.affects(c, file) || c.image != "" && slices.ContainsFunc(changed.images[file], image) {
			return file
		}
	}
	if c.e2e {
		if unknown := s.unknown(changed.files); unknown != "" {
			return unknown + ", which no rule in dev/affected/rules.go knows"
		}
	}
	return ""
}

func (s selector) affects(c check, file string) bool {
	if strings.HasSuffix(file, ".md") {
		return slices.Contains(c.paths, file)
	}
	if matches(c.paths, file) {
		// A unit test does not change a service.
		return !(c.e2e && strings.HasSuffix(file, "_test.go") && !strings.HasPrefix(file, "dev/e2e/"))
	}
	return strings.HasSuffix(file, ".go") && !strings.HasSuffix(file, "_test.go") &&
		slices.Contains(s.imports[c.name], path.Dir(file))
}

// unknown returns the first file that has no rule, or "".
func (s selector) unknown(files []string) string {
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") || matches(quick, file) ||
			slices.ContainsFunc(s.checks, func(c check) bool { return s.affects(c, file) }) {
			continue
		}
		return file
	}
	return ""
}

// step is a check with the answer whether it must run.
type step struct {
	check
	reason string // the file; empty when the branch does not affect the check
	passed string // the commit of an earlier run that still counts
}

// plan compares what the branch itself changed with what changed since each
// check passed. A merge of main alone never repeats a check: main's own
// changes were tested on their branch, and the branch's own in the earlier run.
func (s selector) plan(own changes, passed func(check string) []string, since func(commit string) (changes, error)) ([]step, error) {
	var steps []step
	for _, c := range s.checks {
		one := step{check: c, reason: s.reason(c, own)}
		if one.reason != "" {
			for _, commit := range passed(c.name) {
				later, err := since(commit)
				if err != nil {
					return nil, fmt.Errorf("compare with %s: %w", commit, err)
				}
				if s.reason(c, later) == "" {
					one.passed = commit
					break
				}
			}
		}
		steps = append(steps, one)
	}
	return steps, nil
}
