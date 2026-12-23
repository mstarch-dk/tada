package main

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const root = "../.."

// notInContents are pages that need no way from the hub, with the reason.
var notInContents = map[string]string{
	"docs/research/baseline-tasks/": "the texts that the agents of the baseline got",
}

// pages returns the documentation: the path of each file, and its text.
func pages(t *testing.T) map[string]string {
	t.Helper()
	all, err := readPages(root)
	require.NoError(t, err)
	return all
}

var (
	codeSpan    = regexp.MustCompile("`+[^`\n]*`+")
	linkTarget  = regexp.MustCompile(`\]\(<?([^)\s>]+)>?(?:\s+"[^"]*")?\)`)
	headingLine = regexp.MustCompile(`^#{1,6}\s+(.*?)\s*#*$`)
	namedAnchor = regexp.MustCompile(`<a (?:id|name)="([^"]+)"`)
)

// prose returns the lines of a page that are not in a block of code.
func prose(text string) []string {
	var lines []string
	fence := ""
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		trimmed := strings.TrimSpace(line)
		switch {
		case fence != "":
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
		case strings.HasPrefix(trimmed, "```"), strings.HasPrefix(trimmed, "~~~"):
			fence = trimmed[:3]
		default:
			lines = append(lines, line)
		}
	}
	return lines
}

// links returns the addresses in a page that do not lead to another host.
func links(text string) []string {
	var found []string
	for _, line := range prose(text) {
		for _, match := range linkTarget.FindAllStringSubmatch(codeSpan.ReplaceAllString(line, "code"), -1) {
			if u, err := url.Parse(match[1]); err != nil || u.Scheme == "" {
				found = append(found, match[1])
			}
		}
	}
	return found
}

// anchors returns the names that GitHub gives to the headings of a page.
func anchors(text string) map[string]bool {
	names, seen := map[string]bool{}, map[string]int{}
	for _, line := range prose(text) {
		for _, match := range namedAnchor.FindAllStringSubmatch(line, -1) {
			names[match[1]] = true
		}
		match := headingLine.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		name := anchor(match[1])
		if n := seen[name]; n > 0 {
			names[fmt.Sprintf("%s-%d", name, n)] = true
		} else {
			names[name] = true
		}
		seen[name]++
	}
	return names
}

// TestLinks fails for a link to a file or a heading that does not exist. After
// a heading has changed, correct the links to it.
func TestLinks(t *testing.T) {
	all := pages(t)
	names := map[string]map[string]bool{}
	for file, text := range all {
		names[file] = anchors(text)
	}
	for from, text := range all {
		for _, link := range links(text) {
			file, fragment, err := target(root, from, link)
			if err != nil {
				t.Errorf("%s: the link %s leads nowhere: %v", from, link, err)
			} else if known, ok := names[file]; ok && fragment != "" && !known[fragment] {
				t.Errorf("%s: the link %s leads to no heading of %s", from, link, file)
			}
		}
	}
}

// TestEveryPageCanBeFound fails for a page in docs/, or a README.md elsewhere,
// that no way of links from docs/README.md leads to. Put a link into the
// contents page of its readers.
func TestEveryPageCanBeFound(t *testing.T) {
	all := pages(t)
	found, next := map[string]bool{hub: true}, []string{hub}
	for len(next) > 0 {
		from := next[0]
		next = next[1:]
		for _, link := range links(all[from]) {
			file, _, err := target(root, from, link)
			if _, isPage := all[file]; err == nil && isPage && !found[file] {
				found[file] = true
				next = append(next, file)
			}
		}
	}
	used := map[string]bool{}
	for file := range all {
		if found[file] || !strings.HasPrefix(file, "docs/") && path.Base(file) != "README.md" {
			continue
		}
		if name := exception(file); name != "" {
			used[name] = true
			continue
		}
		t.Errorf("no way of links leads from %s to %s", hub, file)
	}
	for name := range notInContents {
		if !used[name] {
			t.Errorf("%s can be found, or is gone: remove it from notInContents", name)
		}
	}
}

func exception(file string) string {
	for name := range notInContents {
		if file == name || strings.HasSuffix(name, "/") && strings.HasPrefix(file, name) {
			return name
		}
	}
	return ""
}

// TestRunbooksAreInContents fails for a runbook that the contents page for
// administrators does not name: in a hurry nobody follows links through others.
func TestRunbooksAreInContents(t *testing.T) {
	const contents = "docs/admin/README.md"
	all := pages(t)
	var linked []string
	for _, link := range links(all[contents]) {
		file, _, err := target(root, contents, link)
		require.NoError(t, err)
		linked = append(linked, file)
	}
	for file := range all {
		if strings.HasPrefix(file, "docs/runbooks/") && !slices.Contains(linked, file) {
			t.Errorf("%s has no link to %s", contents, file)
		}
	}
}

// TestAlertsAreExplained fails for an alert of the pilot without a section in
// the guide, and for a mail that names a place which does not exist.
func TestAlertsAreExplained(t *testing.T) {
	const guide = "docs/admin/alerts.md"
	rules, err := os.ReadFile(filepath.Join(root, "deploy/pilot/platform/config/alerts.yaml"))
	require.NoError(t, err)
	all := pages(t)

	alerts := regexp.MustCompile(`- alert: (\w+)`).FindAllSubmatch(rules, -1)
	require.NotEmpty(t, alerts)
	for _, alert := range alerts {
		if !anchors(all[guide])[anchor(string(alert[1]))] {
			t.Errorf("%s has no section for the alert %s", guide, alert[1])
		}
	}
	for _, named := range regexp.MustCompile(`(docs/[\w/-]+\.md)(?:#([\w-]+))?`).FindAllStringSubmatch(string(rules), -1) {
		file, fragment := named[1], named[2]
		if text, exists := all[file]; !exists || fragment != "" && !anchors(text)[fragment] {
			t.Errorf("the mail of an alert names %s, which does not exist", named[0])
		}
	}
}

func TestAnchorsAreThoseOfGitHub(t *testing.T) {
	require.Equal(t, map[string]bool{
		"tadas-own-services-in-the-cluster": true,
		"a-b--c":                            true,
		"run-make-check":                    true,
		"1-accounts-and-keys":               true,
		"times":                             true,
		"times-1":                           true,
		"see-the-plan":                      true,
	}, anchors("# tada's own services in the cluster\n## A: b & c\n## Run `make check`\n### 1. Accounts and keys\n"+
		"## Times\n```bash\n# not a heading\n```\n## Times\n## See [the plan](plan.md#x)\n"))
}

func TestLinksLeaveOutCodeAndOtherHosts(t *testing.T) {
	require.Equal(t, []string{"a.md#b", "picture.svg", "big.svg"}, links(
		"[a](a.md#b) and `[code](no.md)` and [web](https://example.com)\n[![p](picture.svg)](big.svg)\n```\n[x](no.md)\n```\n"))
}
