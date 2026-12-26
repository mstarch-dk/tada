package agentrunner

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"tada/internal/executor"
)

// maxPatch is what the worker and the storage hold. Above it, the largest files
// stay behind.
const maxPatch = 20 << 20

type workspace struct{ repo, state, home string }

// prepared is remembered, so that a second call changes nothing.
type prepared struct {
	Base     string // the commit that a patch is made against
	Versions map[string]string
}

var commitHash = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// prepare makes the workspace, once.
func prepare(w workspace, source executor.Source, version string) (map[string]string, error) {
	// A worker that was cut off can call again while the first call still runs.
	held, err := lock(w.state, "prepare.lock", syscall.LOCK_EX)
	if err != nil {
		return nil, err
	}
	defer func() { _ = held.Close() }()
	if done, err := w.prepared(); err == nil {
		return done.Versions, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	if source.Copy == w.repo {
		// Already in place. Only what an earlier call has left of git must go.
		if source.Repository != "" {
			if err := os.RemoveAll(filepath.Join(w.repo, ".git")); err != nil {
				return nil, err
			}
		}
	} else if err := empty(w.repo); err != nil {
		return nil, err
	} else if source.Copy != "" {
		if err := w.run(nil, "cp", "-a", "--no-preserve=ownership", "--", source.Copy+"/.", w.repo); err != nil {
			return nil, err
		}
	}
	if source.Repository != "" {
		if err := w.checkout(source); err != nil {
			return nil, err
		}
	}
	// For commits of the agent.
	config := "[user]\n\tname = tada agent\n\temail = agent@tada.invalid\n[init]\n\tdefaultBranch = main\n[advice]\n\tdetachedHead = false\n"
	if err := os.WriteFile(filepath.Join(w.home, ".gitconfig"), []byte(config), 0o600); err != nil {
		return nil, err
	}
	if err := w.replaceContext(source.Context); err != nil {
		return nil, fmt.Errorf("context files: %w", err)
	}
	done := prepared{Versions: map[string]string{"agent-runner": version}}
	if done.Base, err = w.git(nil, "rev-parse", "--verify", "HEAD^{commit}"); err != nil {
		return nil, err
	}
	git, err := w.git(nil, "version")
	if err != nil {
		return nil, err
	}
	done.Versions["git"] = strings.TrimPrefix(git, "git version ")
	data, err := json.Marshal(done)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(w.state, "prepared.json")
	if err := os.WriteFile(file+".new", data, 0o600); err != nil {
		return nil, err
	}
	return done.Versions, os.Rename(file+".new", file)
}

func (w workspace) prepared() (prepared, error) {
	var done prepared
	data, err := os.ReadFile(filepath.Join(w.state, "prepared.json"))
	if err == nil {
		err = json.Unmarshal(data, &done)
	}
	return done, err
}

func empty(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

// checkout gets the commit. Files that git ignores stay, because they are what
// the image has installed.
func (w workspace) checkout(source executor.Source) error {
	address, err := url.Parse(source.Repository)
	if err != nil || (address.Scheme != "http" && address.Scheme != "https") || address.User != nil {
		return errors.New("the repository must be an http address without a password")
	}
	if !commitHash.MatchString(source.Commit) {
		return fmt.Errorf("%q is not a commit", source.Commit)
	}
	// Settings and hooks of the copy do not count.
	for _, name := range []string{"hooks", "config", "info"} {
		if err := os.RemoveAll(filepath.Join(w.repo, ".git", name)); err != nil {
			return err
		}
	}
	if _, err := w.git(nil, "init", "--quiet"); err != nil {
		return err
	}
	// The token is neither an argument nor stored.
	var env []string
	if source.Token != "" {
		basic := base64.StdEncoding.EncodeToString([]byte(source.User + ":" + source.Token))
		env = []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic " + basic}
	}
	if _, err := w.git(env, "fetch", "--quiet", "--no-tags", "--no-recurse-submodules", "--", source.Repository, source.Commit); err != nil {
		return err
	}
	branch := source.Branch
	if branch == "" {
		branch = "work"
	}
	if _, err := w.git(nil, "check-ref-format", "--branch", branch); err != nil {
		return err
	}
	if _, err := w.git(nil, "checkout", "--quiet", "--force", "-B", branch, source.Commit); err != nil {
		return err
	}
	_, err = w.git(nil, "clean", "--quiet", "-ffd")
	return err
}

// Files with which a repository instructs or configures agents. They are from
// several agents, so that a repository has no influence on the next one either.
var (
	contextFiles = []string{
		"AGENTS.md", "AGENTS.override.md", "CLAUDE.md", "CLAUDE.local.md", "GEMINI.md", ".mcp.json", ".cursorrules",
		".windsurfrules", ".clinerules", "copilot-instructions.md",
	}
	contextDirs = []string{".claude", ".openhands", ".openhands_instructions", ".agents", ".codex", ".gemini", ".cursor", ".opencode"}
)

// IsContext says whether a file instructs or configures an agent. It ignores
// upper and lower case only at the top, because a file such as docs/agents.md is
// normal documentation.
func IsContext(file string) bool {
	parts := strings.Split(file, "/")
	for _, part := range parts {
		if slices.Contains(contextDirs, strings.ToLower(part)) {
			return true
		}
	}
	name := parts[len(parts)-1]
	return slices.ContainsFunc(contextFiles, func(known string) bool {
		return name == known || len(parts) == 1 && strings.EqualFold(name, known)
	})
}

// replaceContext makes the context files equal to the given ones. A difference
// becomes a commit, so that it is not part of the agent's patch.
func (w workspace) replaceContext(want map[string]string) error {
	for file := range want {
		if !IsContext(file) || !filepath.IsLocal(file) || path.Clean(file) != file {
			return fmt.Errorf("%q is not a context file", file)
		}
	}
	var found []string
	err := filepath.WalkDir(w.repo, func(full string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		file, err := filepath.Rel(w.repo, full)
		switch {
		case err != nil:
			return err
		case file == ".git":
			return filepath.SkipDir
		case file == "." || !IsContext(file):
			return nil
		}
		found = append(found, file)
		if entry.IsDir() {
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, file := range found {
		if err := os.RemoveAll(filepath.Join(w.repo, file)); err != nil {
			return err
		}
	}
	root, err := os.OpenRoot(w.repo) // does not follow links out of it
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	for _, file := range slices.Sorted(maps.Keys(want)) {
		if err := root.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := root.WriteFile(file, []byte(want[file]), 0o644); err != nil {
			return err
		}
	}
	// Only these paths, so that nothing else of the checkout gets in.
	changed := append(found, slices.Collect(maps.Keys(want))...)
	if len(changed) == 0 {
		return nil
	}
	for _, file := range changed {
		// --force, because the repository can ignore them.
		if _, err := w.git(nil, "add", "--force", "--all", "--", file); err != nil && !strings.Contains(err.Error(), "did not match any files") {
			return err
		}
	}
	if _, err := w.git(nil, "diff", "--cached", "--quiet", "HEAD"); err == nil {
		return nil
	}
	date, err := w.git(nil, "show", "--no-patch", "--format=%cI", "HEAD")
	if err != nil {
		return err
	}
	// With the date of its parent, so that the same run gives the same hash.
	_, err = w.git([]string{"GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date},
		"commit", "--quiet", "--no-verify", "--message", "Context files for agents as on main of the product")
	return err
}

// patch returns what differs from the prepared workspace, committed or not. It
// leaves the index of the agent alone. If that is more than limit bytes, the
// largest files are left out and named, so that the rest of the work stays.
func patch(w workspace, limit int) (executor.Patch, error) {
	done, err := w.prepared()
	if err != nil {
		return executor.Patch{}, err
	}
	index, err := os.CreateTemp(w.state, "index-")
	if err != nil {
		return executor.Patch{}, err
	}
	_ = index.Close()
	defer func() { _ = os.Remove(index.Name()) }()
	env := []string{"GIT_INDEX_FILE=" + index.Name()}
	if _, err := w.git(env, "read-tree", done.Base); err != nil {
		return executor.Patch{}, err
	}
	if _, err := w.git(env, "add", "--all"); err != nil {
		return executor.Patch{}, err
	}
	diff := func() ([]byte, bool, error) {
		out := limited{left: limit}
		err := w.command(env, nil, &out, "git", w.gitArgs("diff", "--cached", "--binary", "--no-ext-diff", "--no-textconv", "--no-renames", "--no-color",
			"--src-prefix=a/", "--dst-prefix=b/", done.Base)...)
		return out.kept.Bytes(), out.left >= 0, err
	}
	all, fits, err := diff()
	if err != nil || fits {
		return executor.Patch{Patch: all}, err
	}
	changed, err := w.changed(env, done.Base)
	if err != nil {
		return executor.Patch{}, err
	}
	var total int64
	for _, c := range changed {
		total += c.size
	}
	// A patch can be larger than the contents in it, so not each round is enough.
	var out executor.Patch
	for target := int64(limit) / 2; !fits; target /= 2 {
		if len(changed) == 0 {
			return executor.Patch{}, fmt.Errorf("the change has more than %d MB", limit>>20)
		}
		var back bytes.Buffer
		for first := true; len(changed) > 0 && (first || total > target); first = false {
			c := changed[0]
			changed, total = changed[1:], total-c.size
			out.LeftOut = append(out.LeftOut, executor.LeftOut{Path: c.path, Bytes: c.now})
			fmt.Fprintf(&back, "%s %s\t%s\x00", c.mode, c.object, c.path)
		}
		if err := w.command(env, &back, nil, "git", w.gitArgs("update-index", "-z", "--index-info")...); err != nil {
			return executor.Patch{}, err
		}
		if out.Patch, fits, err = diff(); err != nil {
			return executor.Patch{}, err
		}
	}
	return out, nil
}

// changedFile of the index against a commit, as it was.
type changedFile struct {
	path, mode, object string
	size, now          int64 // of both versions, and of the new one
}

// changed returns what differs, the largest first.
func (w workspace) changed(env []string, base string) ([]changedFile, error) {
	var raw, sizes bytes.Buffer
	if err := w.command(env, nil, &raw, "git", w.gitArgs("diff", "--cached", "--raw", "-z", "--no-abbrev", "--no-renames", "--no-ext-diff", base)...); err != nil {
		return nil, err
	}
	var files []changedFile
	var objects strings.Builder
	fields := strings.Split(strings.TrimSuffix(raw.String(), "\x00"), "\x00")
	for entry := range slices.Chunk(fields, 2) {
		about := strings.Fields(strings.TrimPrefix(entry[0], ":"))
		if len(entry) != 2 || len(about) != 5 {
			return nil, fmt.Errorf("git diff: unexpected entry %q", entry[0])
		}
		files = append(files, changedFile{path: entry[1], mode: about[0], object: about[2]})
		fmt.Fprintf(&objects, "%s\n%s\n", about[2], about[3])
	}
	if err := w.command(env, strings.NewReader(objects.String()), &sizes, "git", w.gitArgs("cat-file", "--batch-check=%(objectsize)")...); err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(sizes.String()), "\n")
	if len(lines) != 2*len(files) {
		return nil, errors.New("git cat-file: unexpected answer")
	}
	for i := range files {
		// The object of a file that does not exist is missing, and has no size.
		old, _ := strconv.ParseInt(lines[2*i], 10, 64)
		now, _ := strconv.ParseInt(lines[2*i+1], 10, 64)
		files[i].size, files[i].now = old+now, now
	}
	slices.SortStableFunc(files, func(a, b changedFile) int { return cmp.Compare(b.size, a.size) })
	return files, nil
}

// limited keeps the start of what is written. left is below zero if something
// is missing.
type limited struct {
	kept bytes.Buffer
	left int
}

func (l *limited) Write(data []byte) (int, error) {
	if l.left >= 0 {
		l.kept.Write(data[:min(len(data), l.left)])
		l.left -= len(data)
	}
	return len(data), nil
}

func (w workspace) gitArgs(args ...string) []string {
	return append([]string{"-C", w.repo, "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false"}, args...)
}

func (w workspace) git(env []string, args ...string) (string, error) {
	var out bytes.Buffer
	err := w.command(env, nil, &out, "git", w.gitArgs(args...)...)
	return strings.TrimSpace(out.String()), err
}

func (w workspace) run(env []string, name string, args ...string) error {
	return w.command(env, nil, nil, name, args...)
}

func (w workspace) command(env []string, in io.Reader, out io.Writer, name string, args ...string) error {
	cmd := exec.Command(name, args...) //nolint:noctx // whoever started this program ends the sandbox
	cmd.Env = append([]string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + w.home, "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "GIT_LFS_SKIP_SMUDGE=1",
	}, env...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdin, cmd.Stdout = in, out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w: %.1000s", name, args[min(len(args)-1, 6)], err, strings.TrimSpace(stderr.String()))
	}
	return nil
}
