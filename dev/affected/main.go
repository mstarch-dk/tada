// Command affected runs the slow checks that a branch affects, and no others.
// `make check`, check-plan and e2e-full run it. The rules are in rules.go.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const usage = `usage: affected <command>, from the root of the repository

  plan       show which slow checks the branch needs or would profit from, and why
  run        run the required ones, and record those that pass
  full       run both complete end-to-end suites, and record that

WITH="name,..." runs those checks too, and WITH=all every recommended one.`

const fullRun = "full"

func main() {
	if err := command(strings.Join(os.Args[1:], " ")); err != nil {
		fmt.Fprintln(os.Stderr, "affected:", err)
		os.Exit(1)
	}
}

func command(name string) error {
	r := repository{"."}
	switch name {
	case "plan", "run":
		s, err := newSelector(r.dir)
		if err != nil {
			return err
		}
		steps, err := show(r, s)
		if err != nil {
			return err
		}
		chosen, err := due(steps, os.Getenv("WITH"))
		if err != nil {
			return err
		}
		if name == "run" {
			err = run(r, chosen)
		}
		recommend(steps, chosen)
		return errors.Join(err, remind(r, s))
	case "full":
		return full(r)
	}
	return errors.New(usage)
}

// show prints the plan and returns it.
func show(r repository, s selector) ([]step, error) {
	own, err := r.own()
	if err != nil {
		return nil, err
	}
	var failed error
	passed := func(name string) (commits []string) {
		runs, err := r.records(name, "HEAD")
		failed = errors.Join(failed, err)
		for _, run := range runs {
			commits = append(commits, run.commit)
		}
		return commits
	}
	steps, err := s.plan(own, passed, r.since)
	if err := errors.Join(err, failed); err != nil {
		return nil, err
	}
	fmt.Printf("%d files changed on this branch. The slow checks:\n", len(own.files))
	for _, one := range steps {
		switch {
		case one.level == unaffected:
			fmt.Printf("  skip  %-28s not affected\n", one.name)
		case one.passed != "":
			fmt.Printf("  skip  %-28s passed on %.7s, and nothing for it changed since\n", one.name, one.passed)
		case one.level == recommended:
			fmt.Printf("  MAYBE %-28s recommended because of %s\n", one.name, one.file)
		default:
			fmt.Printf("  RUN   %-28s because of %s\n", one.name, one.file)
			if one.also != "" {
				fmt.Printf("        %-28s by hand too, before the pull request: %s\n", "", one.also)
			}
		}
	}
	return steps, nil
}

// recommend names the recommended checks that do not run, and how to run them.
func recommend(steps, chosen []step) {
	var left []string
	for _, one := range steps {
		if one.level == recommended && one.passed == "" && !slices.ContainsFunc(chosen, func(c step) bool { return c.name == one.name }) {
			left = append(left, strings.ReplaceAll(one.name, " ", "-"))
		}
	}
	if len(left) == 0 {
		return
	}
	fmt.Printf("\nRECOMMENDED, not run: %s.\n"+
		"Decide from the meaning and risk of the change whether they are needed. To run them:\n"+
		"  make check WITH=%s\n"+
		"Say in the pull request which ran, which you skipped, and why.\n",
		strings.Join(left, ", "), strings.Join(left, ","))
}

// newSelector asks Go what the packages in the rules import.
func newSelector(dir string) (selector, error) {
	s := selector{checks: checks, imports: map[string][]string{}, reaches: map[string]map[string]bool{}}
	content, err := os.ReadFile(filepath.Join(dir, makefile))
	if err != nil {
		return s, err
	}
	graph := makeGraph(string(content))
	for _, c := range checks {
		s.reaches[c.name] = reach(graph, append([]string{c.run[0]}, c.makes...)...)
	}
	for _, c := range checks {
		if len(c.packages) == 0 {
			continue
		}
		// With the tag of the local stack, whose files are a part of it too.
		args := []string{"list", "-tags", "devauth", "-deps", "-f", "{{if .Module}}{{if .Module.Main}}{{.ImportPath}}{{end}}{{end}}"}
		for _, p := range c.packages {
			args = append(args, "./"+p)
		}
		cmd := exec.Command(goTool(), args...)
		cmd.Dir, cmd.Stderr = dir, os.Stderr
		out, err := cmd.Output()
		if err != nil {
			return s, fmt.Errorf("go list: %w", err)
		}
		for _, p := range strings.Fields(string(out)) {
			s.imports[c.name] = append(s.imports[c.name], strings.TrimPrefix(p, "tada/"))
		}
	}
	return s, nil
}

func goTool() string {
	if tool := os.Getenv("GO"); tool != "" {
		return tool
	}
	return "go"
}

// run runs every step, also after one failed, so that one round shows all.
func run(r repository, steps []step) error {
	commit, clean, err := r.clean()
	if err != nil {
		return err
	}
	if !clean {
		fmt.Println("The working tree has changes that are not committed, so nothing is recorded.")
	}
	var failed []string
	for _, one := range group(steps) {
		fmt.Printf("\n== %s: make %s\n", strings.Join(one.names, " and "), strings.Join(one.args, " "))
		start := time.Now()
		err := runMake(r.dir, one.args)
		fmt.Printf("== %s: %s after %s\n", strings.Join(one.names, " and "), result(err), time.Since(start).Round(time.Second))
		if err != nil {
			failed = append(failed, one.names...)
			continue
		}
		if err := recordIfSame(r, one.names, commit, clean); err != nil {
			return err
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("failed: %s", strings.Join(failed, ", "))
	}
	fmt.Printf("\nAll checks that this branch needs have passed on %.7s.\n", commit)
	return nil
}

// target is one call of make for one or more checks.
type target struct {
	names, args []string
}

// group runs the two parts of an end-to-end suite together, because starting
// the services takes longer than some tests. A part leaves the other one out
// with an argument, so without arguments both run.
func group(steps []step) (targets []target) {
	for _, one := range steps {
		i := slices.IndexFunc(targets, func(t target) bool { return t.args[0] == one.run[0] })
		if i < 0 {
			targets = append(targets, target{[]string{one.name}, one.run})
			continue
		}
		targets[i].names = append(targets[i].names, one.name)
		targets[i].args = targets[i].args[:1:1]
	}
	return targets
}

func result(err error) string {
	if err != nil {
		return "FAILED"
	}
	return "passed"
}

// recordIfSame records a run, unless the files changed before or during it.
func recordIfSame(r repository, names []string, commit string, wasClean bool) error {
	head, clean, err := r.clean()
	if err != nil || !wasClean {
		return err
	}
	if !clean || head != commit {
		fmt.Println("The files changed during the run, so it is not recorded.")
		return nil
	}
	for _, name := range names {
		if err := r.record(name, commit, time.Now()); err != nil {
			return err
		}
	}
	return nil
}

func runMake(dir string, args []string) error {
	cmd := exec.Command("make", append([]string{"--no-print-directory"}, args...)...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, os.Stdout, os.Stderr
	return cmd.Run()
}

func full(r repository) error {
	commit, clean, err := r.clean()
	if err != nil {
		return err
	}
	if !clean {
		return errors.New("commit your changes first: a full run counts for a commit")
	}
	if _, err := r.git("merge-base", "--is-ancestor", commit, mainBranch); err != nil {
		fmt.Printf("%.7s is not on %s, so this run does not end the reminder.\n", commit, mainBranch)
	}
	for _, suite := range []string{"dev-e2e", "kind-e2e"} {
		if err := runMake(r.dir, []string{suite}); err != nil {
			return fmt.Errorf("%s: %w", suite, err)
		}
	}
	names := []string{fullRun}
	for _, c := range checks {
		if c.e2e {
			names = append(names, c.name)
		}
	}
	return recordIfSame(r, names, commit, clean)
}

func remind(r repository, s selector) error {
	text, err := r.reminder(time.Now(), s)
	if text != "" {
		fmt.Println("\n" + text)
	}
	return err
}
