package main

import (
	"bufio"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Most suites start with a target of the Makefile, so a change to it counts
// only for the targets that it changes: a check needs to run when its target
// reaches a changed one through prerequisites or a call of make. A changed line
// outside every target, such as a variable, only recommends the checks that
// name the Makefile in broad. Comments, empty lines and .PHONY change nothing.
const makefile = "Makefile"

// makeVariables stands for the changed lines outside every target.
const makeVariables = "the variables"

var targetLine = regexp.MustCompile(`^([a-zA-Z0-9_.-]+(?:[ \t]+[a-zA-Z0-9_.-]+)*)[ \t]*:([^=]|$)`)

var word = regexp.MustCompile(`[a-zA-Z0-9_.-]+`)

// makeLines returns for each line of a Makefile, the first at index 0, the
// targets that it belongs to, makeVariables, or nothing for a line that
// changes nothing.
func makeLines(content string) [][]string {
	var owners [][]string
	var current, logical []string
	continued := false
	for line := range strings.Lines(content) {
		line = strings.TrimRight(line, "\r\n")
		trimmed := strings.TrimSpace(line)
		var owner []string
		switch {
		case continued:
			owner = logical
		case strings.HasPrefix(line, "\t"): // a recipe
			owner = current
			if owner == nil {
				owner = []string{makeVariables}
			}
		case trimmed == "" || strings.HasPrefix(trimmed, "#"):
		case strings.HasPrefix(line, ".PHONY"):
			current = nil
		default:
			if match := targetLine.FindStringSubmatch(line); match != nil {
				current = strings.Fields(match[1])
			} else {
				current = []string{makeVariables}
			}
			owner = current
		}
		continued, logical = strings.HasSuffix(line, `\`), owner
		owners = append(owners, owner)
	}
	return owners
}

// makeGraph returns for each target the targets that its prerequisites and its
// recipe name.
func makeGraph(content string) map[string][]string {
	lines := makeLines(content)
	targets := map[string]bool{}
	for _, owner := range lines {
		for _, name := range owner {
			targets[name] = true
		}
	}
	graph := map[string][]string{}
	i := 0
	for line := range strings.Lines(content) {
		owner := lines[i]
		i++
		if len(owner) == 0 || owner[0] == makeVariables {
			continue
		}
		if match := targetLine.FindStringSubmatchIndex(line); match != nil {
			line = line[match[3]:] // the prerequisites
		}
		line, _, _ = strings.Cut(line, "## ")
		for _, name := range word.FindAllString(line, -1) {
			if targets[name] && !slices.Contains(owner, name) {
				for _, target := range owner {
					graph[target] = append(graph[target], name)
				}
			}
		}
	}
	return graph
}

// reach returns the targets that one of the start targets reaches, with them.
func reach(graph map[string][]string, start ...string) map[string]bool {
	found := map[string]bool{}
	for len(start) > 0 {
		name := start[len(start)-1]
		start = start[:len(start)-1]
		if !found[name] {
			found[name] = true
			start = append(start, graph[name]...)
		}
	}
	return found
}

var hunk = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// makeTargets returns the targets that a diff of the Makefile with
// --unified=0 changes, and makeVariables when a line outside them changed.
// before and after are the Makefile on both sides.
func makeTargets(diff, before, after string) []string {
	old, new := makeLines(before), makeLines(after)
	var found []string
	add := func(lines [][]string, start, count string) {
		first, _ := strconv.Atoi(start)
		n := 1
		if count != "" {
			n, _ = strconv.Atoi(count)
		}
		for i := first - 1; i < first-1+n && i >= 0 && i < len(lines); i++ {
			found = append(found, lines[i]...)
		}
	}
	inside := false
	lines := bufio.NewScanner(strings.NewReader(diff))
	lines.Buffer(nil, 64<<20)
	for lines.Scan() {
		line := lines.Text()
		if rest, ok := strings.CutPrefix(line, "diff --git a/"); ok {
			name, _, _ := strings.Cut(rest, " b/")
			inside = name == makefile
		} else if match := hunk.FindStringSubmatch(line); inside && match != nil {
			add(old, match[1], match[2])
			add(new, match[3], match[4])
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}
