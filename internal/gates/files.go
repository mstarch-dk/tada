package gates

import (
	"context"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	protectedpaths "tada/definitions/protected-paths"
	refusedfiles "tada/definitions/refused-files"
	"tada/internal/changelimits"
	"tada/internal/gates/rule"
)

// refusals returns what is refused in a repository, by the name of its
// environment.
func refusals(repository string) (map[string]refusedfiles.Kind, error) {
	all, err := refusedfiles.For(repository)
	if err != nil {
		return nil, err
	}
	all["R6"] = refusedfiles.Kind{Paths: protectedpaths.For(repository)}
	return all, nil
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

	// MSBuild: each of them can run a command during a build, and MSBuild loads
	// some by their name alone. A solution says which projects are built and tested.
	"*.*proj", "*.*proj.user", "*.props", "*.targets", "*.tasks", "*.projitems", "*.sln", "*.slnx", "*.slnf",
	// Settings of .NET with names that other projects use for something else, such
	// as translations in global.json. So they are not on the list of protected paths,
	// except for global.json in the root.
	"global.json", "testconfig.json", "runtimeconfig.template.json",
}

// installed is where package managers put dependencies. A program finds the
// nearest one, so a directory next to the code wins over the trusted one. A
// restore of .NET leaves files in obj that say where the packages are, and MSBuild
// loads them by itself.
var installed = []string{"node_modules", ".venv", "venv", "site-packages", "project.assets.json", "*.nuget.g.props", "*.nuget.g.targets"}

// sizes of the changed files as they are now.
func sizes(changed []string, after files) map[string]int64 {
	found := make(map[string]int64, len(changed))
	for _, path := range changed {
		found[path] = after[path].size
	}
	return found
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
	if problems := changelimits.Problems(sizes(result.Files, after)); len(problems) > 0 {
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
			if !hit && len(r.Expressions) > 0 && !matches(j.spec.TestFiles, path) {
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
					return slices.ContainsFunc(r.Expressions, func(e *regexp.Regexp) bool { return e.MatchString(line) })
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
		problems = append(problems, id+": "+refusedfiles.Message(id, list(hits[id])))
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
	}
	if len(steers) > 0 {
		result.NotChecked = append(result.NotChecked, "These changed files can change what the gates run. Read them: "+list(steers)+".")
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

// list shows names that can come from untrusted code.
func list(names []string) string { return changelimits.List(names) }
