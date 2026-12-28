package main

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const adrs = "docs/adr/"

var (
	adrFile   = regexp.MustCompile(`^docs/adr/(\d{4})-[a-z0-9-]+\.md$`)
	adrTitle  = regexp.MustCompile(`(?m)^# ADR-(\d{4}): (.+)$`)
	adrStatus = regexp.MustCompile(`(?m)^- \*\*Status:\*\* (.+)$`)
	adrRow    = regexp.MustCompile(`(?m)^\| \[(\d{4})\]\(([^)]+)\) \| (.+) \| (\w+) \|$`)
)

// TestIndexOfADRs fails when docs/adr/README.md and the ADRs do not name the
// same numbers, titles and statuses.
func TestIndexOfADRs(t *testing.T) {
	all := pages(t)
	index := all[adrs+"README.md"]
	_, index, found := strings.Cut(index, "## Index\n")
	require.True(t, found, "docs/adr/README.md has no index")

	type adr struct{ title, status string }
	want, got := map[string]adr{}, map[string]adr{}
	numbers := map[string]string{}
	for file, text := range all {
		name := adrFile.FindStringSubmatch(file)
		if name == nil || name[1] == "0000" {
			continue
		}
		title, status := adrTitle.FindStringSubmatch(text), adrStatus.FindStringSubmatch(text)
		if title == nil || status == nil {
			t.Errorf("%s has no title or no status", file)
			continue
		}
		if title[1] != name[1] {
			t.Errorf("%s has the number %s in its title", file, title[1])
		}
		if other := numbers[name[1]]; other != "" {
			t.Errorf("%s and %s have the same number", file, other)
		}
		if !slices.Contains([]string{"Proposed", "Accepted", "Rejected"}, status[1]) {
			t.Errorf("%s has the status %q, which docs/adr/README.md does not know", file, status[1])
		}
		numbers[name[1]] = file
		want[path.Base(file)] = adr{title[2], status[1]}
	}
	for _, row := range adrRow.FindAllStringSubmatch(index, -1) {
		got[row[2]] = adr{strings.ReplaceAll(row[3], `\|`, "|"), row[4]}
	}
	for file, adr := range want {
		if row, ok := got[file]; !ok {
			t.Errorf("the index in docs/adr/README.md lacks %s", file)
		} else if row != adr {
			t.Errorf("%s has the title and status %q, and its row in docs/adr/README.md %q", file, adr, row)
		}
	}
	for file := range got {
		if _, ok := want[file]; !ok {
			t.Errorf("the index in docs/adr/README.md names %s, which does not exist", file)
		}
	}
}
