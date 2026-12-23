package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const commit = "0123456789abcdef0123456789abcdef01234567"

// built makes the site of the real documentation once, without the diagrams.
func built(t *testing.T) map[string]string {
	t.Helper()
	files, remarks, err := build(root, commit, pages(t))
	require.NoError(t, err)
	require.Empty(t, remarks, "write it without HTML: GitHub leaves out most of it too")
	site := map[string]string{}
	for name, data := range files {
		site[name] = string(data)
	}
	return site
}

func TestSite(t *testing.T) {
	site := built(t)

	t.Run("the pages are where a reader expects them", func(t *testing.T) {
		for _, name := range []string{"index.html", "guide/index.html", "admin/index.html", "developers.html", "adr/index.html", "repo/index.html", "runbooks/stop-runs.html"} {
			require.Contains(t, site, name)
		}
	})

	t.Run("every link and picture leads somewhere", func(t *testing.T) {
		names := map[string]map[string]bool{}
		for name, html := range site {
			names[name] = map[string]bool{}
			for _, id := range regexp.MustCompile(` id="([^"]+)"`).FindAllStringSubmatch(html, -1) {
				names[name][id[1]] = true
			}
		}
		for name, html := range site {
			if !strings.HasSuffix(name, ".html") {
				continue
			}
			for _, found := range regexp.MustCompile(` (?:href|src)="([^"]*)"`).FindAllStringSubmatch(html, -1) {
				if regexp.MustCompile(`^(https?|mailto):`).MatchString(found[1]) {
					continue
				}
				file, fragment, _ := strings.Cut(found[1], "#")
				to := name
				if file != "" {
					to = strings.TrimPrefix(filepath.ToSlash(filepath.Join("/", filepath.Dir(name), file)), "/")
				}
				if strings.HasPrefix(to, "diagrams/") {
					continue // drawn later
				}
				if _, ok := site[to]; !ok {
					t.Errorf("%s: %s leads nowhere", name, found[1])
				} else if fragment != "" && !names[to][fragment] {
					t.Errorf("%s: %s has no such place", name, found[1])
				}
			}
		}
	})

	t.Run("no page asks another host", func(t *testing.T) {
		loads := regexp.MustCompile(`(?:<(?:img|script|iframe|source)[^>]* src|<link[^>]* href)="(?:https?:)?//`)
		for name, html := range site {
			assert.NotRegexp(t, loads, html, name)
			if strings.HasSuffix(name, ".html") {
				assert.Contains(t, html, `content="default-src 'none';`, name)
			}
		}
		assert.NotRegexp(t, `url\(|@import`, site["style.css"])
	})

	t.Run("a page has its place in the reading order", func(t *testing.T) {
		stop := site["runbooks/stop-runs.html"]
		assert.Contains(t, stop, `<a href="../admin/index.html" aria-current="true">Administrators</a>`)
		assert.Regexp(t, `<a href="stop-runs.html" aria-current="page">`, stop)
		assert.Contains(t, stop, `rel="prev"`)
		assert.Contains(t, stop, `rel="next"`)
	})

	t.Run("a file that is not in the site is on GitHub, at the commit", func(t *testing.T) {
		assert.Contains(t, site["dev-setup.html"], repository+"/blob/"+commit+"/")
	})
}

// small builds a site whose guide has this text.
func small(t *testing.T, guide string) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	source := map[string]string{}
	for _, p := range parts {
		source[p.contents] = "# " + p.name + "\n"
	}
	source["docs/guide/README.md"] = guide
	source["docs/guide/a.md"] = "# The first\n"
	for file, md := range source {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, file)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, file), []byte(md), 0o644))
	}
	files, remarks, err := build(dir, commit, source)
	require.NoError(t, err)
	return string(files["guide/index.html"]), remarks
}

func TestHTMLInAPageStaysOut(t *testing.T) {
	html, remarks := small(t, "# G\n\nA <img src=x onerror=alert(1)> b<br/>c <a id=\"here\"></a>\n\n<script>alert(2)</script>\n\n<!-- a note -->\n\n[x](javascript:alert(3))\n")
	assert.NotContains(t, html, "alert(1)")
	assert.NotContains(t, html, "alert(2)")
	assert.NotContains(t, html, "alert(3)")
	assert.Contains(t, html, `b<br/>c <a id="here"></a>`)
	assert.Len(t, remarks, 2, "it names what it left out, but not the comment")
}

func TestLabelsOfTheNavigation(t *testing.T) {
	html, _ := small(t, "# G\n\nSee [not this](a.md).\n\n## Look\n\n| What | Go to |\n| --- | --- |\n| It is slow | [Here](a.md) |\n| It is broken | [One](a.md), [two](a.md#x) |\n\n- [As it is](a.md)\n")
	nav := html[strings.Index(html, `id="contents"`):]
	for _, label := range []string{"<h2>Look</h2>", ">It is slow</a>", ">It is broken: One</a>", ">It is broken: two</a>", ">As it is</a>"} {
		assert.Contains(t, nav, label)
	}
	assert.NotContains(t, nav, "not this")
}

func TestDiagramsKeepTheirNameInAList(t *testing.T) {
	require.Equal(t, diagramName("flowchart LR\n  A --> B\n"), diagramName("   flowchart LR\n     A --> B\n"))
	require.NotEqual(t, diagramName("flowchart LR\n  A --> B\n"), diagramName("flowchart LR\n  A --> C\n"))
}

func TestOtherDirectoriesAreNotEmptied(t *testing.T) {
	dir := t.TempDir()
	mine := filepath.Join(dir, "mine.txt")
	require.NoError(t, os.WriteFile(mine, nil, 0o644))
	require.Error(t, write(dir, map[string][]byte{"index.html": nil}))
	require.FileExists(t, mine)

	out := filepath.Join(dir, "site")
	require.NoError(t, write(out, map[string][]byte{"old.html": nil}))
	require.NoError(t, write(out, map[string][]byte{"index.html": nil}))
	require.NoFileExists(t, filepath.Join(out, "old.html"))
}
