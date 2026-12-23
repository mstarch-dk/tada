// Package backlogimport brings a backlog of Backlog.md into the one of tada
// (ADR-0038). Read gets a project through the JSON of Backlog.md, Map says how
// tada would store it and what has no place there, and Write stores it.
package backlogimport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
)

// Version is that of the JSON of Backlog.md which this package knows. It was
// written with Backlog.md 2.0.5.
const Version = 2

// Run starts Backlog.md with arguments and returns what it prints.
type Run func(ctx context.Context, args ...string) ([]byte, error)

// Command runs the installed Backlog.md in a directory. Every command that Read
// uses only reads.
func Command(dir string) Run {
	return func(ctx context.Context, args ...string) ([]byte, error) {
		command := exec.CommandContext(ctx, "backlog", args...)
		command.Dir = dir
		var problem bytes.Buffer
		command.Stderr = &problem
		out, err := command.Output()
		if errors.Is(err, exec.ErrNotFound) {
			return nil, errors.New("the command backlog is not installed: npm install --global backlog.md@2.0.5")
		}
		if err != nil {
			return nil, fmt.Errorf("backlog %s: %w: %s", strings.Join(args, " "), err, bytes.TrimSpace(append(problem.Bytes(), out...)))
		}
		return out, nil
	}
}

// Project is everything that Backlog.md tells about one.
type Project struct {
	Tasks              []Task
	Drafts             []Summary // Backlog.md has no JSON with their texts
	Milestones         []Milestone
	ArchivedMilestones []ArchivedMilestone
	Decisions          []Decision
	Documents          []Document
	DoneDefaults       string // as Backlog.md prints them
	OtherBranches      bool   // tasks of other branches and worktrees are mixed in
}

// Summary is a task or draft in a list.
type Summary struct {
	ID                          string   `json:"id"`
	Title                       string   `json:"title"`
	Status                      string   `json:"status"`
	Archived                    bool     `json:"archived"`
	Type                        *string  `json:"type"`
	Priority                    *string  `json:"priority"`
	Assignees                   []string `json:"assignees"`
	Reporter                    *string  `json:"reporter"`
	Labels                      []string `json:"labels"`
	Milestone                   *string  `json:"milestone"`
	ParentTaskID                *string  `json:"parentTaskId"`
	AcceptanceCriteriaCompleted int      `json:"acceptanceCriteriaCompleted"`
	AcceptanceCriteriaCount     int      `json:"acceptanceCriteriaCount"`
	Dependencies                []string `json:"dependencies"`
	References                  []string `json:"references"`
	ModifiedFiles               []string `json:"modifiedFiles"`
	Ordinal                     *float64 `json:"ordinal"`
	CreatedAt                   *string  `json:"createdAt"`
	UpdatedAt                   *string  `json:"updatedAt"`
	DueDate                     *string  `json:"dueDate"`
}

// Listed is what a list of tasks adds, all of it calculated.
type Listed struct {
	Summary
	IsReady           bool `json:"isReady"`
	IsBlocked         bool `json:"isBlocked"`
	NeedsFeedback     bool `json:"needsFeedback"`
	OpenQuestionCount int  `json:"openQuestionCount"`
}

// Task is one task with its texts.
type Task struct {
	Listed
	Path                *string          `json:"path"` // missing: the task is that of another branch
	Description         *string          `json:"description"`
	DependencyGraph     Graph            `json:"dependencyGraph"`   // calculated
	Readiness           Readiness        `json:"readiness"`         // calculated
	ResolvedDecisions   []LinkedDecision `json:"resolvedDecisions"` // calculated
	DecisionNotices     []DecisionNotice `json:"decisionNotices"`   // calculated
	Subtasks            []Named          `json:"subtasks"`          // calculated
	Documentation       []string         `json:"documentation"`
	Decisions           []string         `json:"decisions"`
	AcceptanceCriteria  []Check          `json:"acceptanceCriteria"`
	DefinitionOfDone    []Check          `json:"definitionOfDone"`
	ImplementationPlan  *string          `json:"implementationPlan"`
	ImplementationNotes *string          `json:"implementationNotes"`
	Comments            []Remark         `json:"comments"`
	Questions           []Question       `json:"questions"`
	FinalSummary        *string          `json:"finalSummary"`
	WorkflowHistory     []Step           `json:"workflowHistory"`
}

// Named is a task that another one names.
type Named struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Check is an entry of a checklist.
type Check struct {
	Index   int32  `json:"index"`
	Text    string `json:"text"`
	Checked bool   `json:"checked"`
}

// Said is a text of somebody.
type Said struct {
	Body      string  `json:"body"`
	CreatedAt string  `json:"createdAt"`
	Author    *string `json:"author"`
}

// Remark is a comment.
type Remark struct {
	Index int32 `json:"index"`
	Said
}

// Question is one with its answer, if it has one.
type Question struct {
	Remark
	Answer     *Said  `json:"answer"`
	DecisionID string `json:"decisionId,omitempty"` // it became this decision of the project
}

// Step is an entry of the history: a new status, changed ticks, or both.
type Step struct {
	At        string  `json:"at"`
	From      *string `json:"from"`
	Status    *string `json:"status"`
	Checked   Ticks   `json:"checked"`
	Unchecked Ticks   `json:"unchecked"`
}

// Ticks are numbers of criteria.
type Ticks struct {
	Acceptance []int32 `json:"ac"`
	Done       []int32 `json:"dod"`
}

// Graph, Readiness and what follows are calculated by Backlog.md. They are
// here so that an unknown field in them stops the import too.
type Graph struct {
	Root  string `json:"root"`
	Nodes []struct {
		ID              string  `json:"id"`
		Title           *string `json:"title"`
		Status          *string `json:"status"`
		State           string  `json:"state"`
		Completed       bool    `json:"completed"`
		DependencyDepth *int    `json:"dependencyDepth"`
		DependentDepth  *int    `json:"dependentDepth"`
	} `json:"nodes"`
	Edges []struct {
		From string `json:"from"`
		To   string `json:"to"`
	} `json:"edges"`
}

// Readiness says what holds a task back.
type Readiness struct {
	IsReady              bool     `json:"isReady"`
	IsBlocked            bool     `json:"isBlocked"`
	BlockingDependencies []string `json:"blockingDependencies"`
	MissingDependencies  []string `json:"missingDependencies"`
}

// LinkedDecision is a decision that a task names.
type LinkedDecision struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Archived bool   `json:"archived,omitempty"`
}

// DecisionNotice says that a linked decision is not in force.
type DecisionNotice struct {
	DecisionID           string `json:"decisionId"`
	Title                string `json:"title,omitempty"`
	Status               string `json:"status"`
	SupersededBy         string `json:"supersededBy,omitempty"`
	ActiveSuccessorID    string `json:"activeSuccessorId,omitempty"`
	ActiveSuccessorTitle string `json:"activeSuccessorTitle,omitempty"`
}

// ArchivedMilestone is a milestone that is not used any more.
type ArchivedMilestone struct {
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	DueDate *string `json:"dueDate"`
}

// Milestone is one in use, with calculated numbers.
type Milestone struct {
	ArchivedMilestone
	Total       int     `json:"total"`
	DoneCount   int     `json:"doneCount"`
	Progress    float64 `json:"progress"`
	IsCompleted bool    `json:"isCompleted"`
}

// Decision is a record of the project.
type Decision struct {
	ID           string  `json:"id"`
	Title        string  `json:"title"`
	Status       string  `json:"status"`
	Date         *string `json:"date"`
	SupersededBy *string `json:"supersededBy"`
	Archived     bool    `json:"archived,omitempty"`
}

// Document is a record of the project too.
type Document struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Path      string   `json:"path"`
	Labels    []string `json:"labels"`
	CreatedAt *string  `json:"createdAt"`
	UpdatedAt *string  `json:"updatedAt"`
	Archived  bool     `json:"archived,omitempty"`
}

type envelope struct {
	SchemaVersion int    `json:"schemaVersion"`
	Kind          string `json:"kind"`
}

// Read gets everything about a project. An unknown version or field of the JSON
// stops it, because something would be lost without a word.
func Read(ctx context.Context, run Run) (Project, error) {
	var p Project
	var ids []string
	for _, list := range [][]string{{}, {"--completed"}, {"--archived"}} {
		var page struct {
			envelope
			Tasks []Listed `json:"tasks"`
		}
		if err := ask(ctx, run, "task-list", &page, slices.Concat([]string{"task", "list"}, list)...); err != nil {
			return p, err
		}
		for _, t := range page.Tasks {
			if !slices.Contains(ids, t.ID) {
				ids = append(ids, t.ID)
			}
		}
	}
	for _, list := range [][]string{{}, {"--archived"}} {
		var page struct {
			envelope
			Drafts []Summary `json:"drafts"`
		}
		if err := ask(ctx, run, "draft-list", &page, slices.Concat([]string{"draft", "list"}, list)...); err != nil {
			return p, err
		}
		p.Drafts = append(p.Drafts, page.Drafts...)
	}
	var milestones struct {
		envelope
		Milestones []Milestone `json:"milestones"`
	}
	var archived struct {
		envelope
		Milestones []ArchivedMilestone `json:"milestones"`
	}
	if err := errors.Join(
		ask(ctx, run, "milestone-list", &milestones, "milestone", "list", "--show-completed"),
		ask(ctx, run, "milestone-list", &archived, "milestone", "list", "--archived"),
	); err != nil {
		return p, err
	}
	p.Milestones, p.ArchivedMilestones = milestones.Milestones, archived.Milestones
	for _, list := range [][]string{{}, {"--archived"}} {
		var decisions struct {
			envelope
			Decisions []Decision `json:"decisions"`
		}
		var documents struct {
			envelope
			Documents []Document `json:"documents"`
		}
		if err := errors.Join(
			ask(ctx, run, "decision-list", &decisions, slices.Concat([]string{"decision", "list"}, list)...),
			ask(ctx, run, "document-list", &documents, slices.Concat([]string{"doc", "list"}, list)...),
		); err != nil {
			return p, err
		}
		p.Decisions = append(p.Decisions, decisions.Decisions...)
		p.Documents = append(p.Documents, documents.Documents...)
	}

	// These two have no JSON.
	defaults, err := run(ctx, "config", "get", "definitionOfDone")
	if err != nil {
		return p, err
	}
	p.DoneDefaults = string(bytes.TrimSpace(defaults))
	branches, err := run(ctx, "config", "get", "checkActiveBranches")
	if err != nil {
		return p, err
	}
	switch answer := string(bytes.TrimSpace(branches)); answer {
	case "true", "false":
		p.OtherBranches = answer == "true"
	default:
		return p, fmt.Errorf("backlog config get checkActiveBranches: %q is neither true nor false", answer)
	}

	p.Tasks, err = views(ctx, run, ids)
	return p, err
}

// views gets the tasks, several at once: each one starts Backlog.md again.
func views(ctx context.Context, run Run, ids []string) ([]Task, error) {
	tasks, problems := make([]Task, len(ids)), make([]error, len(ids))
	places := make(chan struct{}, 8)
	var all sync.WaitGroup
	for i, id := range ids {
		all.Go(func() {
			places <- struct{}{}
			defer func() { <-places }()
			var view struct {
				envelope
				Task Task `json:"task"`
			}
			problems[i] = ask(ctx, run, "task-view", &view, "task", "view", id)
			if problems[i] == nil && view.Task.ID != id {
				problems[i] = fmt.Errorf("backlog task view %s gave the task %q", id, view.Task.ID)
			}
			tasks[i] = view.Task
		})
	}
	all.Wait()
	for _, err := range problems {
		if err != nil { // one is enough: the others are mostly the same
			return nil, err
		}
	}
	return tasks, nil
}

func ask(ctx context.Context, run Run, kind string, to any, args ...string) error {
	out, err := run(ctx, append(args, "--json")...)
	if err != nil {
		return err
	}
	if err := decode(out, kind, to); err != nil {
		return fmt.Errorf("the JSON of backlog %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

// decode reads JSON that has exactly the fields of to.
func decode(out []byte, kind string, to any) error {
	if !utf8.Valid(out) {
		return errors.New("it is not valid UTF-8")
	}
	var head envelope
	if err := json.Unmarshal(out, &head); err != nil {
		return err
	}
	if head.SchemaVersion != Version {
		return fmt.Errorf("it has version %d, and this import knows only version %d, that of Backlog.md 2.0.5", head.SchemaVersion, Version)
	}
	if head.Kind != kind {
		return fmt.Errorf("it is a %q, and not a %q", head.Kind, kind)
	}
	if err := json.Unmarshal(out, to); err != nil {
		return err
	}
	// Written again, it must be the same. So a field that is new, missing or
	// spelled in another way shows.
	again, err := json.Marshal(to)
	if err != nil {
		return err
	}
	var given, known any
	if err := errors.Join(json.Unmarshal(out, &given), json.Unmarshal(again, &known)); err != nil {
		return err
	}
	return compare(given, known, "")
}

// compare names the first difference.
func compare(given, known any, at string) error {
	switch g := given.(type) {
	case map[string]any:
		k, ok := known.(map[string]any)
		if !ok {
			break
		}
		for _, name := range slices.Sorted(maps.Keys(g)) {
			if _, ok := k[name]; !ok {
				return fmt.Errorf("the field %s is unknown to this import", at+name)
			}
			if err := compare(g[name], k[name], at+name+"."); err != nil {
				return err
			}
		}
		for _, name := range slices.Sorted(maps.Keys(k)) {
			if _, ok := g[name]; !ok {
				return fmt.Errorf("the field %s is missing", at+name)
			}
		}
		return nil
	case []any:
		k, ok := known.([]any)
		if !ok || len(g) != len(k) {
			break
		}
		for i := range g {
			if err := compare(g[i], k[i], fmt.Sprintf("%s%d.", at, i)); err != nil {
				return err
			}
		}
		return nil
	default:
		if reflect.DeepEqual(given, known) {
			return nil
		}
	}
	return fmt.Errorf("the field %s has a value that this import does not understand", strings.TrimSuffix(at, "."))
}
