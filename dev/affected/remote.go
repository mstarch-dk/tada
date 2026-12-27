package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
)

// onGitHub are the targets that pass on a standard runner of GitHub, measured
// in TASK-53. kind-e2e is not one of them: its sandboxes need more than the 4
// CPUs there. Keep it equal to .github/workflows/e2e.yml.
var onGitHub = []string{"dev-e2e", "promotion-test", "agentrun-test", "bugfix-test", "gates-test", "pilot-test", "environment-test"}

const workflow = "e2e.yml"

// github runs the command gh.
type github struct {
	run   func(args ...string) (string, error)
	pause time.Duration // between two looks at a run
	limit time.Duration // for a whole run, with the wait for a runner
}

func newGitHub(dir string) github {
	return github{pause: 30 * time.Second, limit: 3 * time.Hour, run: func(args ...string) (string, error) {
		cmd := exec.Command("gh", args...)
		cmd.Dir = dir
		out, err := cmd.Output()
		if failed, ok := errors.AsType[*exec.ExitError](err); ok {
			err = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(failed.Stderr)))
		}
		return string(out), err
	}}
}

// remoteRun is what gh says about a run of the workflow. A job has the name of
// its suite.
type remoteRun struct {
	Status  string `json:"status"`
	HeadSha string `json:"headSha"`
	Jobs    []struct {
		Name       string `json:"name"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
	} `json:"jobs"`
}

var runAddress = regexp.MustCompile(`https://\S+/actions/runs/([0-9]+)`)

// remote runs on GitHub those of the steps that fit there, and records the ones
// that passed. GitHub tests the pushed commit and not the working tree, so
// changes during the run do no harm: the record is for that commit.
func remote(r repository, g github, steps []step) error {
	var targets []target
	var suites, local []string
	for _, one := range group(steps) {
		if slices.Contains(onGitHub, one.args[0]) {
			targets = append(targets, one)
			suites = append(suites, one.args[0])
		} else {
			local = append(local, one.names...)
		}
	}
	if len(local) > 0 {
		defer fmt.Printf("\nOnly on this machine, with make check: %s.\n", strings.Join(local, ", "))
	}
	if len(targets) == 0 {
		fmt.Println("\nNothing to run on GitHub.")
		return nil
	}
	commit, branch, err := pushed(r)
	if err != nil {
		return err
	}
	out, err := g.run("workflow", "run", workflow, "--ref", branch, "--field", "suites="+strings.Join(suites, " "))
	if err != nil {
		return fmt.Errorf("start the run on GitHub: %w", err)
	}
	address := runAddress.FindStringSubmatch(out)
	if address == nil {
		return fmt.Errorf("gh did not say which run it started, so nothing is recorded; a newer gh does. It said: %s", strings.TrimSpace(out))
	}
	fmt.Printf("\n%s on GitHub, for %.7s: %s\n", strings.Join(suites, ", "), commit, address[0])
	return g.follow(r, address[1], commit, targets)
}

// pushed returns HEAD and its branch, if GitHub has exactly this commit there.
func pushed(r repository) (commit, branch string, err error) {
	commit, clean, err := r.clean()
	if err != nil {
		return "", "", err
	}
	if !clean {
		return "", "", errors.New("commit and push your changes first: GitHub tests only what is pushed")
	}
	if branch, err = r.git("symbolic-ref", "--short", "HEAD"); err != nil {
		return "", "", errors.New("check out a branch first: GitHub tests the branch")
	}
	there, err := r.git("ls-remote", "origin", "refs/heads/"+branch)
	if err != nil {
		return "", "", err
	}
	if sha, _, _ := strings.Cut(there, "\t"); sha != commit {
		return "", "", fmt.Errorf("push first: %s on GitHub is not at %.7s", branch, commit)
	}
	return commit, branch, nil
}

// follow waits for the end of a run and records each suite as it passes. Only
// "success" counts: a cancelled, skipped or missing job does not.
func (g github) follow(r repository, id, commit string, targets []target) error {
	start := time.Now()
	left := slices.Clone(targets)
	var failed []string
	for misses := 0; ; {
		run, err := g.look(id)
		if err != nil {
			if misses++; misses == 10 {
				return fmt.Errorf("look at the run: %w", err)
			}
			time.Sleep(g.pause)
			continue
		}
		misses = 0
		if run.HeadSha != commit {
			return fmt.Errorf("GitHub tests %.7s and not %.7s, so nothing is recorded: the branch was pushed again", run.HeadSha, commit)
		}
		var waiting []target
		for _, one := range left {
			conclusion := ""
			for _, job := range run.Jobs {
				if job.Name == one.args[0] && job.Status == "completed" {
					conclusion = job.Conclusion
				}
			}
			switch {
			case conclusion == "success":
				for _, name := range one.names {
					if err := r.record(name, commit, time.Now()); err != nil {
						return err
					}
				}
				fmt.Printf("== %s: passed on GitHub, after %s\n", one.args[0], time.Since(start).Round(time.Second))
			case conclusion != "" || run.Status == "completed":
				if conclusion == "" {
					conclusion = "did not run"
				}
				failed = append(failed, one.args[0])
				fmt.Printf("== %s: FAILED on GitHub (%s)\n", one.args[0], conclusion)
			default:
				waiting = append(waiting, one)
			}
		}
		if left = waiting; len(left) == 0 {
			break
		}
		if time.Since(start) > g.limit {
			return fmt.Errorf("the run did not end in %s; what passed so far is recorded", g.limit)
		}
		time.Sleep(g.pause)
	}
	if len(failed) > 0 {
		return fmt.Errorf("failed on GitHub: %s. The log: gh run view %s --log-failed", strings.Join(failed, ", "), id)
	}
	return nil
}

func (g github) look(id string) (run remoteRun, err error) {
	out, err := g.run("run", "view", id, "--json", "status,headSha,jobs")
	if err != nil {
		return run, err
	}
	return run, json.Unmarshal([]byte(out), &run)
}
