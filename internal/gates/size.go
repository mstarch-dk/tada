package gates

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"

	"tada/internal/gates/rule"
)

// lockFiles are written by package managers.
var lockFiles = []string{
	"go.sum", "go.work.sum", "package-lock.json", "npm-shrinkwrap.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb", "deno.lock",
	"uv.lock", "poetry.lock", "pdm.lock", "Pipfile.lock", "pylock.toml", "conda-lock.yml", "Cargo.lock", "Gemfile.lock", "composer.lock", "mix.lock",
	"pubspec.lock", "gradle.lockfile", "packages.lock.json", "Package.resolved",
}

// generated is how generators mark what they write, near the start of a file.
var generated = regexp.MustCompile(`(?im)^\W*(code generated\b.*do not edit|@generated\b|this file (is|was) (auto-?)?generated\b)`)

// changedLines counts the lines of a change as ADR-0006 does.
func (j *job) changedLines(ctx context.Context) (Result, error) {
	result := Result{NotChecked: []string{"Whether the change is small enough to be judged well. Only its lines are counted, and those of tests, lock files and generated code are not."}}
	var found rule.Lines
	var counted []string
	for _, name := range changes(j.before.files, j.after.files) {
		left := j.isTest(name) || slices.Contains(lockFiles, path.Base(name))
		if !left {
			var err error
			if left, err = j.isGenerated(ctx, name); err != nil {
				return Result{}, err
			}
		}
		if left {
			found.NotCounted = append(found.NotCounted, name)
		} else {
			counted = append(counted, name)
		}
	}
	var err error
	if found.Counted, err = j.change.Repository.lines(ctx, j.before.hash, j.after.hash, counted); err != nil {
		return Result{}, err
	}
	if len(found.NotCounted) > 0 {
		result.NotChecked = append(result.NotChecked, "The lines of these files, which do not count: "+list(found.NotCounted)+".")
	}
	// The rule has the limit, so nothing here knows whether these are too many.
	tooLarge := fmt.Sprintf("The change has %d added and removed lines, without tests, lock files and generated code. "+
		"That is more than a small feature may have. Do only what the item asks for. If that needs more lines, the item has to be split.", found.Counted)
	err = j.judge(ChangedLines, &result, found, nil, fmt.Sprintf("%d added and removed lines, without tests, lock files and generated code.", found.Counted))
	if !result.Outcome.Good() {
		result.Summary = tooLarge
	}
	return result, err
}

// isGenerated asks main. A mark that the change brings does not count, or an
// agent could put it on its own code.
func (j *job) isGenerated(ctx context.Context, name string) (bool, error) {
	old, there := j.before.files[name]
	if !there {
		return false, nil
	}
	text, ok, err := j.change.Repository.text(ctx, old)
	return ok && generated.MatchString(text[:min(len(text), 2000)]), err
}

// hunk is the start of a changed place in a patch. Every line of a file has a
// sign before it there, so no content looks like this.
var hunk = regexp.MustCompile(`(?m)^@@ -\d+(?:,(\d+))? \+\d+(?:,(\d+))? @@`)

// lines counts the added and removed lines of some files. It reads a patch and
// not the numbers that git has: for those, an attribute in the repository could
// turn a file into a binary one, which has no lines.
func (r Repository) lines(ctx context.Context, before, after string, names []string) (int, error) {
	total := 0
	for some := range slices.Chunk(names, 200) { // a command line has a limit
		out, err := r.git(ctx, slices.Concat([]string{
			"--literal-pathspecs", "diff-tree", "-r", "--patch", "--unified=0", "--text", "--no-renames", "--no-ext-diff", "--no-textconv", "--no-color", before, after, "--",
		}, some)...)
		if err != nil {
			return 0, err
		}
		for _, found := range hunk.FindAllSubmatch(out, -1) {
			for _, text := range found[1:] {
				n := 1 // git leaves it out
				if text != nil {
					if n, err = strconv.Atoi(string(text)); err != nil {
						return 0, err
					}
				}
				total += n
			}
		}
	}
	return total, nil
}

// onlyTests looks for changed files that belong to no test.
func (j *job) onlyTests(context.Context) (Result, error) {
	result := Result{NotChecked: []string{"Whether the new tests catch a fault. Nothing has changed the code to see whether they notice it."}}
	var found rule.OnlyTests
	for _, name := range changes(j.before.files, j.after.files) {
		if j.isTest(name) {
			found.Tests++
		} else {
			found.Others = append(found.Others, name)
		}
	}
	var problems []string
	if len(found.Others) > 0 {
		problems = append(problems, "An addition of tests may change nothing but tests. If the tests show a fault in the code, leave the code as it is and write down what you found. These files are no tests: "+list(found.Others)+".")
	}
	if found.Tests == 0 {
		problems = append(problems, "The change has no test.")
	}
	err := j.judge(OnlyTests, &result, found, problems, fmt.Sprintf("%d changed files, all of them tests.", found.Tests))
	return result, err
}
