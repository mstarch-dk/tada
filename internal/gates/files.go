package gates

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	protectedpaths "tada/definitions/protected-paths"
	refusedfiles "tada/definitions/refused-files"
	"tada/internal/gates/rule"
)

// refusal says how a type of work that tada refuses looks in a change.
type refusal struct {
	Paths []string `yaml:"paths"`
	Lines []string `yaml:"lines"`
	lines []*regexp.Regexp
}

// The messages of ADR-0006 for the types that can be seen in a change. They are
// fixed, because they can appear outside tada.
var messages = map[string]string{
	"R1": "It needs a database migration or changes stored data. tada cannot check whether that is safe for your existing data. Affected files: {paths}. What you can do: write and merge the migration yourself, then open a task for the code that uses it.",
	"R2": "It changes infrastructure or deployment. tada cannot check what such a change would replace or delete. Affected files: {paths}. What you can do: make this change yourself. If application code must change too, open a separate task for that part.",
	"R4": "The result has to be judged by eye, and tada only checks what a test can measure. Affected files: {paths}. What you can do: make the visual change yourself. If logic behind it must change, open a task that describes the expected behaviour.",
	"R5": "It touches security-sensitive code, such as login, permissions or cryptography. This needs a design review by a person, which tada does not support yet. Affected files: {paths}. What you can do: have someone who knows this code make the change. tada can add tests for the current behaviour in a separate task.",
	"R6": "It changes files that control how tada's work is checked, such as CI configuration. tada never changes these. Affected files: {paths}. What you can do: make this change yourself. The list of protected files is in definitions/protected-paths.",
}

// refusals returns what is refused in a repository, by the name of its
// environment.
func refusals(repository string) (map[string]refusal, error) {
	all := map[string]refusal{"R6": {Paths: protectedpaths.For(repository)}}
	for _, name := range []string{"common", repository} {
		content, err := refusedfiles.Files.ReadFile(name + ".yaml")
		if errors.Is(err, fs.ErrNotExist) && name != "common" {
			continue
		}
		if err != nil {
			return nil, err
		}
		found, err := parseRefusals(content)
		if err != nil {
			return nil, fmt.Errorf("refused files of %s: %w", name, err)
		}
		for id, r := range found {
			all[id] = refusal{Paths: slices.Concat(all[id].Paths, r.Paths), lines: slices.Concat(all[id].lines, r.lines)}
		}
	}
	return all, nil
}

func parseRefusals(content []byte) (map[string]refusal, error) {
	found := map[string]refusal{}
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)
	if err := decoder.Decode(&found); err != nil {
		return nil, err
	}
	for id, r := range found {
		if messages[id] == "" || id == "R6" {
			return nil, fmt.Errorf("%s is not a type that this file can have", id)
		}
		if len(r.Paths)+len(r.Lines) == 0 || slices.Contains(r.Paths, "") || slices.Contains(r.Lines, "") {
			return nil, fmt.Errorf("%s has nothing, or an empty entry", id)
		}
		for _, line := range r.Lines {
			expression, err := regexp.Compile(line)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", id, err)
			}
			r.lines = append(r.lines, expression)
		}
		found[id] = r
	}
	return found, nil
}

func matches(patterns []string, path string) bool {
	return slices.ContainsFunc(patterns, func(pattern string) bool { return protectedpaths.Match(pattern, path) })
}

// steering can change what the commands of the gates do, but supported work
// also changes them. So they do not stop a change, but the approver must look.
var steering = []string{
	"Makefile", "GNUmakefile", "*.mk", "go.mod", "go.sum", "go.work", "vendor",
	"package.json", "package-lock.json", "pnpm-lock.yaml", "pnpm-workspace.yaml", "yarn.lock", "tsconfig*.json", "vite.config.*",
	"pyproject.toml", "uv.lock", "setup.cfg", "setup.py", "requirements*.txt", ".importlinter", "*.pth", "sitecustomize.py",
}

// installed is where package managers put dependencies. A program finds the
// nearest one, so a directory next to the code wins over the trusted one.
var installed = []string{"node_modules", ".venv", "venv", "site-packages"}

// The limits of a change, so that the sandboxes and the report can hold it.
const (
	maxFiles = 2000
	maxFile  = maxRead
	maxSize  = 32 << 20
	maxName  = 200 // of a part of a path, in bytes
	maxPath  = 1000
)

// tooLarge says which limits a change is over.
func tooLarge(changed []string, after files) []string {
	if len(changed) > maxFiles {
		return []string{fmt.Sprintf("The commit changes %d files, and at most %d are allowed.", len(changed), maxFiles)}
	}
	var problems, large, long []string
	var total int64
	for _, path := range changed {
		total += after[path].size
		if after[path].size > maxFile {
			large = append(large, path)
		}
		if len(path) > maxPath || slices.ContainsFunc(strings.Split(path, "/"), func(part string) bool { return len(part) > maxName }) {
			long = append(long, path)
		}
	}
	if len(large) > 0 || total > maxSize {
		problems = append(problems, fmt.Sprintf("The changed files are too large: %d MB in all, and at most %d are allowed, with %d for each file. Too large: %s.",
			total>>20, int64(maxSize)>>20, int64(maxFile)>>20, list(large)))
	}
	if len(long) > 0 {
		problems = append(problems, "These paths are too long: "+list(long)+".")
	}
	return problems
}

// changedFiles compares the paths of a change with the lists. It runs nothing
// of the repository, so it needs no sandbox.
func (j *job) changedFiles(ctx context.Context) (Result, error) {
	repository, before, after := j.change.Repository, j.before.files, j.after.files
	refused, err := refusals(j.spec.Name)
	if err != nil {
		return Result{}, err
	}
	result := Result{Files: changes(before, after)}
	if problems := tooLarge(result.Files, after); len(problems) > 0 {
		changed := len(result.Files)
		result.Files = nil
		result.NotChecked = []string{"Everything else, because the change is too large."}
		err = j.judge(ChangedFiles, &result, rule.Files{Changed: changed, OverLimits: problems}, problems, "")
		return result, err
	}
	hits := map[string][]string{}
	var links, replaced, steers, large []string
	for _, path := range result.Files {
		old, now := before[path], after[path]
		if now.mode == link || now.mode == submodule {
			links = append(links, path)
		}
		if matches(installed, path) || matchesDirectory(j.spec.Keep, path) {
			replaced = append(replaced, path)
		}
		if matches(steering, path) {
			steers = append(steers, path)
		}
		var lines []string
		for id, r := range refused {
			hit := matches(r.Paths, path)
			if !hit && len(r.lines) > 0 && !matches(j.spec.TestFiles, path) {
				if lines == nil {
					var ok bool
					if lines, ok, err = changedLines(ctx, repository, old, now); err != nil {
						return Result{}, err
					}
					if !ok {
						large = append(large, path)
					}
				}
				hit = slices.ContainsFunc(lines, func(line string) bool {
					return slices.ContainsFunc(r.lines, func(e *regexp.Regexp) bool { return e.MatchString(line) })
				})
			}
			if hit {
				hits[id] = append(hits[id], path)
			}
		}
	}

	var problems []string
	// R6 first: it is the only one that says that somebody tampers.
	for _, id := range slices.Backward(slices.Sorted(maps.Keys(hits))) {
		result.Stop = true
		problems = append(problems, id+": tada did not take this task. "+strings.ReplaceAll(messages[id], "{paths}", list(hits[id]))+" Nothing was changed in your repository.")
	}
	if len(links) > 0 {
		problems = append(problems, "A change may not have symbolic links or submodules: "+list(links)+".")
	}
	if len(replaced) > 0 {
		problems = append(problems, "These files would replace installed dependencies, so they may not be in a commit: "+list(replaced)+".")
	}
	if len(result.Files) == 0 {
		problems = append(problems, "The commit changes nothing.")
	}
	result.NotChecked = []string{
		"Risks in files that no list names, such as security-sensitive code or stored data in an unusual place.",
		"How large the change is, and whether all of it belongs to the task.",
		"Known vulnerabilities and licences of dependencies.",
	}
	if len(steers) > 0 {
		result.NotChecked = append(result.NotChecked, "These changed files can change what the gates run, or add a dependency. Read them: "+list(steers)+".")
	}
	if len(large) > 0 {
		result.NotChecked = append(result.NotChecked, "The content of files that are too large to be source code: "+list(large)+".")
	}
	found := rule.Files{Changed: len(result.Files), Refused: slices.Sorted(maps.Keys(hits)), Links: links, Installed: replaced}
	err = j.judge(ChangedFiles, &result, found, problems, fmt.Sprintf("%d changed files, none of them protected or of a refused type.", len(result.Files)))
	return result, err
}

// matchesDirectory says whether a path is one of the directories or below it.
func matchesDirectory(directories []string, name string) bool {
	return slices.ContainsFunc(directories, func(directory string) bool {
		// Also a file in the place of a directory above it.
		return protectedpaths.Match("/"+directory, name) || strings.HasPrefix(directory+"/", path.Clean(name)+"/")
	})
}

// changedLines returns the lines that only one of two versions has. It is false
// when a version is too large to read.
func changedLines(ctx context.Context, repository Repository, old, now file) ([]string, bool, error) {
	count := map[string]int{}
	for f, n := range map[file]int{old: -1, now: 1} {
		text, ok, err := repository.text(ctx, f)
		if err != nil || !ok {
			return []string{}, ok, err
		}
		for line := range strings.SplitSeq(text, "\n") {
			count[line] += n
		}
	}
	lines := []string{} // not nil: it was read
	for line, n := range count {
		if n != 0 {
			lines = append(lines, line)
		}
	}
	return lines, true, nil
}

// list shows names that can come from untrusted code: the first ones, cut, and
// without characters that change how the rest looks.
func list(names []string) string {
	const most = 10
	shown := make([]string, 0, most+1)
	for _, name := range names[:min(len(names), most)] {
		if runes := []rune(name); len(runes) > 120 {
			name = string(runes[:119]) + "…"
		}
		quoted := strconv.QuoteToGraphic(name)
		if quoted == `"`+name+`"` {
			quoted = name
		}
		shown = append(shown, quoted)
	}
	if len(names) > most {
		shown = append(shown, fmt.Sprintf("and %d more", len(names)-most))
	}
	return strings.Join(shown, ", ")
}
