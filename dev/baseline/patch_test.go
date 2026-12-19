package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCheckPatch(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, dir string)
		files  []string
		ok     bool
	}{
		{"code", write("src/a.py"), []string{"src/a.py"}, true},
		{"nothing", func(*testing.T, string) {}, nil, true},
		{"workflow", write(".github/workflows/ci.yml"), []string{".github/workflows/ci.yml"}, false},
		{"workflow in capitals", write(".GitHub/workflows/x.yml"), []string{".GitHub/workflows/x.yml"}, false},
		{"similar name", write(".github-notes"), []string{".github-notes"}, true},
		{"instructions below the root", write("web/CLAUDE.md"), []string{"web/CLAUDE.md"}, false},
		{"delete the workflow", func(t *testing.T, dir string) { must(t, os.RemoveAll(filepath.Join(dir, ".github"))) }, []string{".github/ci.yml"}, false},
		{"rename the workflow", func(t *testing.T, dir string) {
			must(t, os.Rename(filepath.Join(dir, ".github/ci.yml"), filepath.Join(dir, "ci.yml")))
		}, []string{".github/ci.yml", "ci.yml"}, false},
		{"link", func(t *testing.T, dir string) { must(t, os.Symlink("/etc/passwd", filepath.Join(dir, "x"))) }, []string{"x"}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			origin, sandbox := filepath.Join(t.TempDir(), "origin"), filepath.Join(t.TempDir(), "sandbox")
			must(t, os.MkdirAll(origin, 0o755))
			write(".github/ci.yml")(t, origin)
			for _, args := range [][]string{
				{"init", "--quiet"}, {"add", "--all"},
				{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--quiet", "--message", "base"},
				{"clone", "--quiet", ".", sandbox},
			} {
				runGit(t, origin, args...)
			}
			test.change(t, sandbox)
			runGit(t, sandbox, "add", "--all")
			patch := filepath.Join(t.TempDir(), "patch.diff")
			must(t, os.WriteFile(patch, []byte(runGit(t, sandbox, "diff", "--cached", "--binary", "--no-renames")), 0o600))

			files, err := checkPatch(t.Context(), origin, patch)
			if (err == nil) != test.ok || !slices.Equal(files, test.files) {
				t.Errorf("files %q, error %v; want %q, accepted %v", files, err, test.files, test.ok)
			}
		})
	}
}

func write(path string) func(*testing.T, string) {
	return func(t *testing.T, dir string) {
		t.Helper()
		path := filepath.Join(dir, path)
		must(t, os.MkdirAll(filepath.Dir(path), 0o755))
		must(t, os.WriteFile(path, []byte("content\n"), 0o644))
	}
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := git(t.Context(), dir, args...)
	must(t, err)
	return out
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestReadCalls(t *testing.T) {
	path := filepath.Join(t.TempDir(), "calls.jsonl")
	lines := `{"status":200,"stop_reason":"tool_use","cost":1}
{"status":200,"stop_reason":"max_tokens","cost":2}
`
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	var res result
	if refused := readCalls(path, &res); refused != "" || res.Calls != 2 || res.CutOff != 1 || !res.lastCutOff || res.Cost != 3 {
		t.Errorf("refused %q, result %+v", refused, res)
	}
}
