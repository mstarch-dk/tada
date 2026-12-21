package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"

	"gopkg.in/yaml.v3"
)

// schema is the version of the JSON output of the backlog CLI that this tool
// reads (Backlog.md 2).
const schema = 2

// Task is one task from `backlog task list --json`.
type Task struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Status       string   `json:"status"`
	Archived     bool     `json:"archived"`
	Labels       []string `json:"labels"`
	Milestone    string   `json:"milestone"`
	Parent       string   `json:"parentTaskId"`
	ACDone       int      `json:"acceptanceCriteriaCompleted"`
	ACCount      int      `json:"acceptanceCriteriaCount"`
	Dependencies []string `json:"dependencies"`
	IsBlocked    bool     `json:"isBlocked"`
}

// Milestone is one milestone from `backlog milestone list --json`.
type Milestone struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Total       int    `json:"total"`
	DoneCount   int    `json:"doneCount"`
	IsCompleted bool   `json:"isCompleted"`
}

// Phase is one phase of the plan, from phases.yaml.
type Phase struct {
	ID        string   `yaml:"id"`
	Name      string   `yaml:"name"`
	Weeks     float64  `yaml:"weeks"`
	Milestone string   `yaml:"milestone"`
	Label     string   `yaml:"label"`
	Active    bool     `yaml:"active"`
	Blocks    []string `yaml:"blocks"`
	Gate      string   `yaml:"gate"`
}

// Phases is phases.yaml.
type Phases struct {
	Plan   string  `yaml:"plan"`
	Phases []Phase `yaml:"phases"`
}

// Backlog is everything the map shows.
type Backlog struct {
	Tasks      []Task
	Milestones []Milestone
}

func (t Task) done() bool       { return t.Status == "Done" }
func (t Task) inProgress() bool { return t.Status == "In Progress" }
func (t Task) epic() bool       { return slices.Contains(t.Labels, "epic") }

func readPhases(path string) (Phases, error) {
	var p Phases
	data, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	if err := yaml.Unmarshal(data, &p); err != nil {
		return p, fmt.Errorf("%s: %w", path, err)
	}
	return p, nil
}

// load asks the backlog CLI. It only reads.
func load(cli string) (Backlog, error) {
	var b Backlog
	open, err := run(cli, "task", "list", "--json")
	if err != nil {
		return b, err
	}
	completed, err := run(cli, "task", "list", "--completed", "--json")
	if err != nil {
		return b, err
	}
	milestones, err := run(cli, "milestone", "list", "--show-completed", "--json")
	if err != nil {
		return b, err
	}
	return parse(open, completed, milestones)
}

func run(cli string, args ...string) ([]byte, error) {
	cmd := exec.Command(cli, args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s %v: %w", cli, args, err)
	}
	return out, nil
}

// parse reads the JSON of the task list, of the completed tasks (Backlog.md 2
// moves cleaned-up tasks there) and of the milestones.
func parse(open, completed, milestones []byte) (Backlog, error) {
	var b Backlog
	seen := map[string]bool{}
	for _, data := range [][]byte{open, completed} {
		var list struct {
			SchemaVersion int    `json:"schemaVersion"`
			Kind          string `json:"kind"`
			Tasks         []Task `json:"tasks"`
		}
		if err := decode(data, "task-list", &list.SchemaVersion, &list.Kind, &list); err != nil {
			return b, err
		}
		for _, t := range list.Tasks {
			if t.Archived || seen[t.ID] {
				continue
			}
			seen[t.ID] = true
			b.Tasks = append(b.Tasks, t)
		}
	}
	var ms struct {
		SchemaVersion int         `json:"schemaVersion"`
		Kind          string      `json:"kind"`
		Milestones    []Milestone `json:"milestones"`
	}
	if err := decode(milestones, "milestone-list", &ms.SchemaVersion, &ms.Kind, &ms); err != nil {
		return b, err
	}
	b.Milestones = ms.Milestones
	return b, nil
}

func decode(data []byte, kind string, version *int, gotKind *string, v any) error {
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", kind, err)
	}
	if *version != schema || *gotKind != kind {
		return fmt.Errorf("the backlog CLI printed %q in schema %d; this tool reads %q in schema %d (Backlog.md 2)", *gotKind, *version, kind, schema)
	}
	return nil
}
