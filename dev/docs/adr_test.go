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
	// A note in italics, or one that begins with a date: "*Note 2026-12-24, ...*".
	adrNote    = regexp.MustCompile(`(?i)\bnotes? 20\d\d-\d\d-\d\d|\*(added|decided|changed|built|answered) (on )?20\d\d-\d\d-\d\d`)
	adrNumber  = regexp.MustCompile(`\bADR-(\d{4})\b`)
	adrRetired = regexp.MustCompile(`(?m)^\| (\d{4}) \|`)
	adrRow     = regexp.MustCompile(`(?m)^\| \[(\d{4})\]\(([^)]+)\) \| (.+) \| (\w+) \|$`)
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

// TestADRsHaveNoDatedNotes fails when somebody adds a note to an ADR instead of
// rewriting its text.
func TestADRsHaveNoDatedNotes(t *testing.T) {
	for file, text := range pages(t) {
		if !adrFile.MatchString(file) {
			continue
		}
		for i, line := range strings.Split(text, "\n") {
			if note := adrNote.FindString(line); note != "" {
				t.Errorf("%s:%d has the dated note %q. Rewrite the text instead, and name the date in the line Changed", file, i+1, note)
			}
		}
	}
}

// TestNumbersOfADRs fails when a page names an ADR that does not exist and is
// not in the table of retired numbers, or when a retired number is used again.
func TestNumbersOfADRs(t *testing.T) {
	all := pages(t)
	_, table, found := strings.Cut(all[adrs+"README.md"], "## Retired numbers\n")
	require.True(t, found, "docs/adr/README.md has no retired numbers")
	table, _, _ = strings.Cut(table, "\n## ")

	known := map[string]bool{}
	for file := range all {
		if name := adrFile.FindStringSubmatch(file); name != nil {
			known[name[1]] = true
		}
	}
	for _, row := range adrRetired.FindAllStringSubmatch(table, -1) {
		if known[row[1]] {
			t.Errorf("ADR-%s exists, and docs/adr/README.md calls its number retired", row[1])
		}
		known[row[1]] = true
	}
	for file, text := range all {
		for _, number := range adrNumber.FindAllStringSubmatch(text, -1) {
			if !known[number[1]] {
				t.Errorf("%s names ADR-%s, which does not exist", file, number[1])
			}
		}
	}
}
