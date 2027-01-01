package present_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/language/languages"
	"tada/internal/language/present"
)

func TestCount(t *testing.T) {
	found := present.Count(languages.All, []string{
		"api/A.cs", "api/B.cs", "api/Api.csproj", "web/app.ts", "web/App.vue", "web/b.ts", "web/package.json",
		"web/node_modules/x/index.js", "web/node_modules/y/a.py", // installed
		"rust/Cargo.toml", // only a file that names packages
		"a.zig", "b.zig", "README.md", "Makefile", ".gitignore", "evil.\u202exe", "x.<b>", "tada.1",
	})
	require.Equal(t, 16, found.All)
	require.Equal(t, []present.Language{
		{Name: "Node", Files: 4, Endings: []string{".ts", ".vue"}},
		{Name: ".NET", Files: 3, Endings: []string{".cs", ".csproj"}},
		{Name: "Rust", Files: 1},
	}, found.Languages)
	require.Equal(t, []present.Ending{{Ending: ".zig", Files: 2}, {Ending: ".md", Files: 1}}, found.Others)
	require.Empty(t, present.Count(languages.All, nil))
}

// TestOnlyForPeople: whoever decides about a change asks all providers, and never
// which languages were found (ADR-0053). Each file here shows something to a person.
func TestOnlyForPeople(t *testing.T) {
	shows := map[string]bool{
		"internal/promotion/languages.go":      true, // counts them
		"internal/repositories/languages.go":   true, // for the page and the command
		"internal/environment/languages.go":    true, // for the readiness report
		"internal/environment/readiness.go":    true, // keeps the numbers for it
		"internal/language/present/present.go": true,
	}
	root := "../../.."
	for _, directory := range []string{"internal", "cmd"} {
		require.NoError(t, filepath.WalkDir(filepath.Join(root, directory), func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				return err
			}
			content, err := os.ReadFile(name)
			if err != nil {
				return err
			}
			relative, err := filepath.Rel(root, name)
			if strings.Contains(string(content), `"tada/internal/language/present"`) && !shows[filepath.ToSlash(relative)] {
				t.Errorf("%s uses the languages that were found. They are only for people to read", relative)
			}
			return err
		}))
	}
}
