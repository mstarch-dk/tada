package main

import (
	"encoding/xml"
	"flag"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write the golden files in testdata/")

func testPhases() []Phase {
	return []Phase{
		{ID: "0", Name: "Zero", Weeks: 2, Milestone: "m-0"},
		{ID: "0.5", Name: "Half", Weeks: 2, Label: "phase-0.5"},
		{ID: "1", Name: "One", Weeks: 4, Milestone: "m-1", Active: true},
		{ID: "2", Name: "Two", Weeks: 2, Blocks: []string{"a", "b"}},
		{ID: "6", Name: "Ongoing", Weeks: 0},
	}
}

func TestProgress(t *testing.T) {
	tasks := []Task{
		{ID: "TASK-1", Status: "Done", Milestone: "m-0", ACCount: 4, ACDone: 2}, // Done counts all
		{ID: "TASK-2", Status: "Done", Milestone: "m-0"},                        // no criteria: one unit
		{ID: "TASK-3", Status: "In Progress", Labels: []string{"phase-0.5"}, ACCount: 4, ACDone: 1},
		{ID: "TASK-4", Status: "To Do", Milestone: "m-1", ACCount: 3, IsBlocked: true},
		{ID: "TASK-5", Status: "Done", Labels: []string{"other"}}, // no phase: counts to the active one
	}
	pr := progress(testPhases(), tasks)
	share := []float64{1, 0.25, 0.25, 0, 0}
	for i, want := range share {
		if got := pr.Phases[i].Share; math.Abs(got-want) > 1e-9 {
			t.Errorf("phase %s: share %v, want %v", pr.Phases[i].ID, got, want)
		}
	}
	// (2·1 + 2·0.25 + 4·0.25 + 2·0) / 10
	if want := 0.35; math.Abs(pr.Overall-want) > 1e-9 {
		t.Errorf("overall %v, want %v", pr.Overall, want)
	}
	if pr.TotalWeeks != 10 || pr.Tasks != 5 || pr.Done != 3 || pr.InProgress != 1 || pr.ToDo != 1 || pr.Blocked != 1 {
		t.Errorf("counts: %+v", pr)
	}
	if next := nextPhase(pr); next != 3 {
		t.Errorf("next phase %d, want 3", next)
	}
}

func TestEdgesDropImpliedOnes(t *testing.T) {
	tasks := []Task{
		{ID: "TASK-1"},
		{ID: "TASK-2", Dependencies: []string{"TASK-1"}},
		{ID: "TASK-3", Dependencies: []string{"TASK-1", "TASK-2", "TASK-9"}}, // 1 is implied; 9 is not drawn
		{ID: "TASK-4", Labels: []string{"epic"}, Dependencies: []string{"TASK-3"}},
		{ID: "TASK-5", Dependencies: []string{"TASK-3", "TASK-4"}},
	}
	kept, removed := edges(tasks)
	want := []Edge{{"TASK-1", "TASK-2"}, {"TASK-2", "TASK-3"}, {"TASK-3", "TASK-5"}}
	if removed != 1 || len(kept) != len(want) {
		t.Fatalf("kept %v, removed %d", kept, removed)
	}
	for i := range want {
		if kept[i] != want[i] {
			t.Errorf("edge %d: %v, want %v", i, kept[i], want[i])
		}
	}
}

// The real backlog: the reduction keeps what depends on what, every task is in
// the cluster of its phase, and the DOT is stable.
func TestRealBacklog(t *testing.T) {
	b := fixture(t)
	phases, err := readPhases("phases.yaml")
	if err != nil {
		t.Fatal(err)
	}
	kept, removed := edges(b.Tasks)
	if removed == 0 {
		t.Error("no implied edge removed")
	}
	if got, want := closure(kept), closure(allEdges(b.Tasks)); !equal(got, want) {
		t.Error("the reduction changed which task depends on which")
	}

	cols := columns(phases.Phases, b.Tasks)
	graph := dot(cols, kept)
	for _, task := range b.Tasks {
		if task.epic() {
			continue
		}
		i, ok := phaseOf(phases.Phases, task)
		key := "no_phase"
		if ok {
			key = "phase_" + strings.ReplaceAll(phases.Phases[i].ID, ".", "_")
		}
		cluster := graph[strings.Index(graph, "subgraph cluster_"+key+" {"):]
		cluster = cluster[:strings.Index(cluster, "\n  }\n")]
		if !strings.Contains(cluster, strconv.Quote(task.ID)+" [") {
			t.Errorf("%s is not in cluster %s", task.ID, key)
		}
	}
	if again := dot(columns(phases.Phases, b.Tasks), kept); again != graph {
		t.Error("the DOT differs between two runs")
	}
	golden(t, "testdata/backlog.dot", graph)
}

func TestCompose(t *testing.T) {
	b := fixture(t)
	phases, err := readPhases("phases.yaml")
	if err != nil {
		t.Fatal(err)
	}
	graph, err := os.ReadFile("testdata/graph.svg")
	if err != nil {
		t.Fatal(err)
	}
	pr := progress(phases.Phases, b.Tasks)
	page, err := compose(string(graph), pr, 3, Header{Date: "2026-12-21 12:00", Commit: "abc1234"})
	if err != nil {
		t.Fatal(err)
	}
	dec := xml.NewDecoder(strings.NewReader(page))
	for {
		if _, err := dec.Token(); err != nil {
			if err.Error() != "EOF" {
				t.Fatalf("not XML: %v", err)
			}
			break
		}
	}
	nested := regexp.MustCompile(`<svg x="([\d.]+)" y="([\d.]+)" width="([\d.]+)"`).FindStringSubmatch(page)
	panel := regexp.MustCompile(`<rect x="([\d.]+)" y="([\d.]+)" width="[\d.]+" height="[\d.]+" rx="14"`).FindStringSubmatch(page)
	if nested == nil || panel == nil {
		t.Fatal("graph or panel missing")
	}
	gx, gy, gw := num(nested[1]), num(nested[2]), num(nested[3])
	if gy < headerH || gx+gw > num(panel[1]) || num(panel[2]) < headerH {
		t.Errorf("graph at x %v y %v width %v overlaps the top band or the panel at %v", gx, gy, gw, panel[1:])
	}
	for _, want := range []string{"≈ 24 %", "Phase 2", "Verification, definitions &amp; intake", "Rough estimate", "52 of 70 tasks done"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
}

func TestComposeRefusesOtherOutput(t *testing.T) {
	if _, err := compose("no svg", Progress{}, 0, Header{}); err == nil {
		t.Error("no error for output that is not an SVG")
	}
}

func TestParseRefusesOtherSchema(t *testing.T) {
	old := []byte(`{"schemaVersion":1,"kind":"task-list","tasks":[]}`)
	ms := []byte(`{"schemaVersion":2,"kind":"milestone-list","milestones":[]}`)
	if _, err := parse(old, old, ms); err == nil || !strings.Contains(err.Error(), "schema 1") {
		t.Errorf("error %v, want one about schema 1", err)
	}
}

// Each phase in phases.yaml is a row of the roadmap in the plan, with the same
// name and weeks.
func TestPhasesMatchThePlan(t *testing.T) {
	phases, err := readPhases("phases.yaml")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := os.ReadFile("../../" + phases.Plan)
	if err != nil {
		t.Fatal(err)
	}
	row := regexp.MustCompile(`(?m)^\| \*\*(\d+(?:\.\d+)?)\.? ([^*]+)\*\* \(([^)]*)\)`)
	weeks := regexp.MustCompile(`(\d+) wks`)
	rows := row.FindAllStringSubmatch(string(plan), -1)
	if len(rows) != len(phases.Phases) {
		t.Fatalf("the plan has %d phases, phases.yaml %d", len(rows), len(phases.Phases))
	}
	for i, r := range rows {
		p := phases.Phases[i]
		w := 0.0
		if m := weeks.FindStringSubmatch(r[3]); m != nil {
			w = num(m[1])
		}
		if p.ID != r[1] || p.Name != r[2] || p.Weeks != w {
			t.Errorf("phases.yaml has %s %q %g weeks; the plan %s %q (%s)", p.ID, p.Name, p.Weeks, r[1], r[2], r[3])
		}
		if p.Milestone == "" && p.Label == "" && len(p.Blocks) == 0 {
			t.Errorf("phase %s has neither tasks nor building blocks", p.ID)
		}
	}
}

func fixture(t *testing.T) Backlog {
	t.Helper()
	tasks, err := os.ReadFile("testdata/tasks.json")
	if err != nil {
		t.Fatal(err)
	}
	ms, err := os.ReadFile("testdata/milestones.json")
	if err != nil {
		t.Fatal(err)
	}
	b, err := parse(tasks, []byte(`{"schemaVersion":2,"kind":"task-list","tasks":[]}`), ms)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func golden(t *testing.T, path, got string) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s differs; run go test ./dev/backlogmap -update and look at the diff", path)
	}
}

func allEdges(tasks []Task) []Edge {
	drawn := map[string]bool{}
	for _, t := range tasks {
		drawn[t.ID] = !t.epic()
	}
	var es []Edge
	for _, t := range tasks {
		for _, d := range t.Dependencies {
			if drawn[t.ID] && drawn[d] {
				es = append(es, Edge{d, t.ID})
			}
		}
	}
	return es
}

func closure(es []Edge) map[Edge]bool {
	next := map[string][]string{}
	for _, e := range es {
		next[e.From] = append(next[e.From], e.To)
	}
	out := map[Edge]bool{}
	for from := range next {
		stack := slices.Clone(next[from])
		for len(stack) > 0 {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if out[Edge{from, n}] {
				continue
			}
			out[Edge{from, n}] = true
			stack = append(stack, next[n]...)
		}
	}
	return out
}

func equal(a, b map[Edge]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func num(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}
