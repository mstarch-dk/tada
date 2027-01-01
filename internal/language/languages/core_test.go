package languages

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	protectedpaths "tada/definitions/protected-paths"
	"tada/internal/language"
)

// core is where no language may be named, seen from the root of the repository.
var core = []string{"internal", "cmd", "definitions"}

// providers are not part of it.
const providers = "internal/language"

// exceptions name a tool that tada itself uses or talks about, and not what it
// knows about a product. Each is a file and the word.
var exceptions = map[string]string{
	"internal/backlogimport/read.go":           "npm",    // how a person installs Backlog.md
	"internal/executor/openhands/openhands.go": "python", // the runtime of the agent
}

// part is one word of an identifier such as readGoMod or HTTPServer.
var part = regexp.MustCompile(`[A-Z]+[a-z]*|[a-z]+`)

// word is what can be the name of a tool or a file in a text.
var word = regexp.MustCompile(`[\w.@+-]*\w`)

// forbidden returns the words that the core may not have, in lower case. Those in
// whole count only as a whole text: "go" is also a word of English.
func forbidden() (words, whole map[string]bool) {
	words, whole = map[string]bool{}, map[string]bool{}
	for _, p := range All {
		whole[strings.ToLower(p.Name)] = true
		for _, name := range p.Words {
			words[strings.ToLower(name)] = true
		}
		if p.Report != nil {
			whole[p.Report.Format] = true
		}
		files := slices.Concat(p.Steering, p.Installed, p.Written, p.Protected, p.Hosts, p.Unread.Names, p.Unread.Fixes)
		if p.Packages != nil {
			whole[p.Packages.System] = true
			for name := range p.Packages.Files {
				files = append(files, name)
			}
		}
		for _, name := range files {
			if !strings.Contains(name, "*") {
				words[strings.ToLower(strings.TrimPrefix(name, "/"))] = true
			}
		}
	}
	return words, whole
}

// named returns the forbidden words in a file of the core.
func named(content any, name string) ([]string, error) {
	words, whole := forbidden()
	file, err := parser.ParseFile(token.NewFileSet(), name, content, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var found []string
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ImportSpec:
			return false
		case *ast.Ident:
			for _, one := range part.FindAllString(n.Name, -1) {
				if one = strings.ToLower(one); words[one] {
					found = append(found, one)
				}
			}
		case *ast.BasicLit:
			text, err := strconv.Unquote(n.Value)
			if n.Kind != token.STRING || err != nil {
				return true
			}
			if text = strings.ToLower(text); whole[text] {
				found = append(found, text)
			}
			for _, one := range word.FindAllString(text, -1) {
				if words[one] {
					found = append(found, one)
					continue
				}
				for piece := range strings.SplitSeq(one, "_") { // a variable
					if words[piece] {
						found = append(found, piece)
					}
				}
			}
		}
		return true
	})
	return found, nil
}

// TestCore: the core names no language, no package manager and none of their
// files (ADR-0053). What it needs to know belongs to a provider.
func TestCore(t *testing.T) {
	root := "../../.."
	for _, directory := range core {
		require.NoError(t, filepath.WalkDir(filepath.Join(root, directory), func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			relative, err := filepath.Rel(root, name)
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if relative == providers {
					return fs.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				return nil
			}
			content, err := os.ReadFile(name)
			if err != nil {
				return err
			}
			words, err := named(content, name)
			for _, word := range words {
				if exceptions[relative] != word {
					t.Errorf("%s names %q. The core names no language: put it into a provider in internal/language", relative, word)
				}
			}
			return err
		}))
	}
}

// TestPages: no page names a language either. What they say about one comes from the
// providers, through the server.
func TestPages(t *testing.T) {
	imports := regexp.MustCompile(`(?m)^import .*$`)
	words, _ := forbidden()
	for _, p := range All {
		words[strings.ToLower(p.Name)] = true
	}
	delete(words, "go")   // also a word of English, and the function that opens a page
	delete(words, "node") // also a part of a page
	pages, err := filepath.Glob("../../../web/src/*.ts*")
	require.NoError(t, err)
	require.NotEmpty(t, pages)
	for _, name := range pages {
		if strings.Contains(name, ".test.") {
			continue
		}
		content, err := os.ReadFile(name)
		require.NoError(t, err)
		for _, one := range word.FindAllString(strings.ToLower(imports.ReplaceAllString(string(content), "")), -1) {
			if words[one] {
				t.Errorf("%s names %q. The words about a language come from the list of capabilities", filepath.Base(name), one)
			}
		}
	}
}

// TestNamed: what the test above finds, and what it leaves alone.
func TestNamed(t *testing.T) {
	for code, want := range map[string]string{
		`var x = "go.mod"`: "go.mod", `var x = "web/package.json"`: "package.json", `var x = "npm_config_cache"`: "npm", `var x = "GOPROXY"`: "goproxy",
		`var x = "go"`: "go", `var x = "npm install"`: "npm", `func readPython() {}`: "python", `var pypiName = 1`: "pypi",
		`var x = strings.HasSuffix(y, ".py")`: ".py", `var x = "Cargo.toml"`: "cargo.toml", `var x = "crates.io"`: "crates.io", `var x = "Rust"`: "rust",
		`var x = "The runs go on."`: "", `func goesOn() {}`: "", `var node yaml.Node`: "", `var x = "Makefile"`: "", `var x = "pipeline"`: "",
	} {
		found, err := named("package x\n"+code, "x.go")
		require.NoError(t, err, code)
		if want == "" {
			require.Empty(t, found, code)
		} else {
			require.Contains(t, found, want, code)
		}
	}
}

// TestProtected: the rules on the git hosts are made from the list of protected
// paths, so what a provider names has to be there.
func TestProtected(t *testing.T) {
	list := protectedpaths.For("any product")
	for _, p := range All {
		for _, name := range p.Protected {
			require.Contains(t, list, name, "%s: add it to definitions/protected-paths/common.txt", p.Name)
		}
	}
}

// TestProviders has what the core relies on.
func TestProviders(t *testing.T) {
	names, systems, formats := map[string]bool{}, map[string]bool{}, map[string]bool{"junit": true}
	for _, p := range All {
		require.False(t, names[p.Name], p.Name)
		names[p.Name] = true
		require.NotEmpty(t, p.Words, p.Name)
		require.True(t, p.Packages != nil || len(p.Unread.Names) > 0, "%s: nobody notices its packages", p.Name)
		for _, pattern := range slices.Concat(p.Unread.Names, p.Unread.Fixes) {
			require.Equal(t, strings.ToLower(pattern), pattern, "%s: these patterns are in lower case", p.Name)
			_, err := path.Match(pattern, "x")
			require.NoError(t, err, pattern)
		}
		if p.Report != nil {
			require.False(t, formats[p.Report.Format], p.Report.Format)
			formats[p.Report.Format] = true
			require.Regexp(t, `^\.[a-z]+$`, p.Report.Ending, p.Name)
			require.NotNil(t, p.Report.Read, p.Name)
		}
		if p.Packages != nil {
			require.False(t, systems[p.Packages.System], p.Packages.System)
			systems[p.Packages.System] = true
			require.NotEmpty(t, p.Packages.Title, p.Name)
			require.NotNil(t, p.Packages.Names, p.Name)
			require.Empty(t, p.Unread, "%s: files that it cannot read belong to Files, without Read", p.Name)
		}
		if p.Tests != nil {
			require.NotNil(t, p.Tests.Source, p.Name)
			require.NotNil(t, p.Tests.Reported, p.Name)
			require.NotZero(t, p.Tests.Case, p.Name)
		}
		if p.Sandbox != nil {
			with, without := p.Sandbox(language.Place{Home: "/h", Mirror: true}), p.Sandbox(language.Place{Home: "/h"})
			require.NotEqual(t, with, without, "%s: its tools have to know that there is no network", p.Name)
			require.Equal(t, with.Files, without.Files, "%s: Prepare does not know which case it is", p.Name)
			for name := range with.Files {
				require.True(t, strings.HasPrefix(name, "/h/"), name)
			}
		}
	}
}

// TestCapabilities: each provider advertises the same abilities, each with a level
// that has words, and Of finds it by the ending of a file.
func TestCapabilities(t *testing.T) {
	abilities := []language.Ability{language.TestResults, language.TestChanges, language.NewPackages, language.Offline}
	for _, p := range slices.Concat(All, language.Set{{Name: "Quill"}}) {
		var got []language.Ability
		for _, c := range p.Capabilities() {
			got = append(got, c.Ability)
			require.NotEmpty(t, c.Title, c.Ability)
			require.NotEmpty(t, c.Means, "%s: %s %s", p.Name, c.Ability, c.Level)
			best := c.Level == language.Full || c.Level == language.ByTest
			require.Equal(t, best, c.Work == "", "%s: %s %s: say what a lower level means for the work", p.Name, c.Ability, c.Level)
			require.Equal(t, c.Level, p.Level(c.Ability))
		}
		require.Equal(t, abilities, got, p.Name)
	}
	for _, p := range All {
		require.True(t, slices.ContainsFunc(p.Words, func(w string) bool { return strings.HasPrefix(w, ".") && All.Of("a"+w) == p }), "%s: Words need the endings of its files", p.Name)
	}
	nothing := &language.Provider{Name: "Quill"}
	require.Equal(t, language.ByFile, nothing.Level(language.TestChanges))
	require.Equal(t, language.None, nothing.Level(language.NewPackages))
	require.Nil(t, All.Of("tests/order.tmpl"))
	require.Nil(t, All.Of("Makefile"))
}
