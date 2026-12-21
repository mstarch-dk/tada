package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The palette of the posters in docs/architecture/.
const (
	ink        = "#1f2a3a"
	muted      = "#52617a"
	line       = "#c3ccd8"
	doneFill   = "#e2f4ea"
	doneLine   = "#3f9a68"
	activeFill = "#fff3d6"
	activeLine = "#d19a1d"
	todoFill   = "#e3edfb"
	todoLine   = "#4a7fc1"
	alert      = "#cf6a45"
	panelFill  = "#f6f8fb"
	font       = "Helvetica"
)

// Edge is a dependency: To depends on From.
type Edge struct{ From, To string }

// Column is a cluster of the graph: a phase, or the tasks without one.
type Column struct {
	Key   string // the cluster's name in DOT
	Title string
	Note  string // epic and counts
	Tasks []Task
}

// columns sorts the tasks into one column per phase that has tasks, in the
// order of the plan, and a last one for tasks without a phase. Epics become
// the note of their column, not a box.
func columns(phases []Phase, tasks []Task) []Column {
	cols := make([]Column, len(phases)+1)
	for i, p := range phases {
		cols[i] = Column{Key: "phase_" + strings.ReplaceAll(p.ID, ".", "_"), Title: "Phase " + p.ID + " · " + p.Name}
		if p.Milestone != "" {
			cols[i].Title += " (" + p.Milestone + ")"
		}
	}
	cols[len(phases)] = Column{Key: "no_phase", Title: "No milestone"}
	epics := map[int][]Task{}
	for _, t := range tasks {
		i, ok := phaseOf(phases, t)
		if !ok {
			i = len(phases)
		}
		if t.epic() {
			epics[i] = append(epics[i], t)
			continue
		}
		cols[i].Tasks = append(cols[i].Tasks, t)
	}
	var out []Column
	for i, c := range cols {
		if len(c.Tasks) == 0 && len(epics[i]) == 0 {
			continue
		}
		done := 0
		for _, t := range c.Tasks {
			if t.done() {
				done++
			}
		}
		c.Note = fmt.Sprintf("%d of %d tasks done", done, len(c.Tasks))
		for _, e := range epics[i] {
			c.Note = fmt.Sprintf("epic %s %s, AC %d/%d · %s", short(e.ID), strings.ToLower(e.Status), e.ACDone, e.ACCount, c.Note)
		}
		out = append(out, c)
	}
	return out
}

// edges are the dependencies between drawn tasks, without those that another
// path already implies (transitive reduction). removed counts the dropped ones.
func edges(tasks []Task) (kept []Edge, removed int) {
	byID := map[string]Task{}
	for _, t := range tasks {
		if !t.epic() {
			byID[t.ID] = t
		}
	}
	deps := map[string][]string{}
	for _, t := range byID {
		for _, d := range t.Dependencies {
			if _, ok := byID[d]; ok && d != t.ID && !slices.Contains(deps[t.ID], d) {
				deps[t.ID] = append(deps[t.ID], d)
			}
		}
		slices.Sort(deps[t.ID])
	}
	// reach[a][b]: a depends on b, directly or not.
	reach := map[string]map[string]bool{}
	var walk func(id string) map[string]bool
	walk = func(id string) map[string]bool {
		if r, ok := reach[id]; ok {
			return r
		}
		r := map[string]bool{}
		reach[id] = r // a cycle ends here; backlog doctor reports cycles
		for _, d := range deps[id] {
			r[d] = true
			for x := range walk(d) {
				r[x] = true
			}
		}
		return r
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, compareIDs)
	for _, id := range ids {
		for _, d := range deps[id] {
			implied := false
			for _, other := range deps[id] {
				if other != d && walk(other)[d] {
					implied = true
					break
				}
			}
			if implied {
				removed++
				continue
			}
			kept = append(kept, Edge{From: d, To: id})
		}
	}
	return kept, removed
}

// dot writes the graph for Graphviz: left to right, one cluster per column.
func dot(cols []Column, es []Edge) string {
	var b strings.Builder
	byID := map[string]Task{}
	for _, c := range cols {
		for _, t := range c.Tasks {
			byID[t.ID] = t
		}
	}
	fmt.Fprintf(&b, "digraph backlog {\n")
	fmt.Fprintf(&b, "  graph [rankdir=LR, newrank=true, splines=spline, concentrate=true, nodesep=0.08, ranksep=0.32, pad=0.1, bgcolor=transparent, fontname=%q, fontcolor=%q];\n", font, ink)
	fmt.Fprintf(&b, "  node [shape=box, style=\"rounded,filled\", fontname=%q, fontsize=10, fontcolor=%q, height=0.24, margin=\"0.06,0.02\", penwidth=1];\n", font, ink)
	fmt.Fprintf(&b, "  edge [arrowsize=0.45, penwidth=0.7, color=%q];\n", line)
	for _, c := range cols {
		fmt.Fprintf(&b, "  subgraph cluster_%s {\n", c.Key)
		fmt.Fprintf(&b, "    label=<<b>%s</b><br align=\"left\"/><font color=\"%s\">%s</font><br align=\"left\"/>>; labeljust=l; fontsize=13;\n", html(c.Title), muted, html(c.Note))
		fmt.Fprintf(&b, "    style=\"rounded,filled\"; fillcolor=%q; color=%q; margin=10;\n", panelFill, line)
		tasks := slices.Clone(c.Tasks)
		slices.SortFunc(tasks, func(a, b Task) int { return compareIDs(a.ID, b.ID) })
		for _, t := range tasks {
			fmt.Fprintf(&b, "    %q [%s];\n", t.ID, nodeAttrs(t))
		}
		fmt.Fprintf(&b, "  }\n")
	}
	for _, e := range es {
		from, to := byID[e.From], byID[e.To]
		attrs := ""
		switch {
		case from.done() && to.done():
		case !from.done() && to.IsBlocked:
			attrs = fmt.Sprintf(" [color=%q, penwidth=1.3]", alert)
		default:
			attrs = fmt.Sprintf(" [color=%q, penwidth=0.9]", muted)
		}
		fmt.Fprintf(&b, "  %q -> %q%s;\n", e.From, e.To, attrs)
	}
	fmt.Fprintf(&b, "}\n")
	return b.String()
}

func nodeAttrs(t Task) string {
	fill, stroke, style := todoFill, todoLine, "rounded,filled"
	switch {
	case t.done():
		fill, stroke = doneFill, doneLine
	case t.inProgress():
		fill, stroke = activeFill, activeLine
	case t.IsBlocked:
		style = "rounded,filled,dashed"
	}
	var label string
	if t.done() {
		label = html(short(t.ID) + " · " + truncate(t.Title, 28))
	} else {
		lines := wrap(t.Title, 28, 3)
		for i := range lines {
			lines[i] = html(lines[i])
		}
		state := t.Status
		if t.IsBlocked {
			state += ", blocked"
		}
		label = fmt.Sprintf("<b>%s</b><br/>%s<br/><font color=\"%s\">%s · AC %d/%d</font>",
			short(t.ID), strings.Join(lines, "<br/>"), muted, state, t.ACDone, t.ACCount)
	}
	return fmt.Sprintf("label=<%s>, fillcolor=%q, color=%q, style=%q, tooltip=%q, id=%q",
		label, fill, stroke, style, t.ID+": "+t.Title+" ("+t.Status+")", t.ID)
}

// short drops the prefix of a task id.
func short(id string) string { return strings.TrimPrefix(id, "TASK-") }

// compareIDs orders TASK-1.2 before TASK-1.10 and TASK-2.
func compareIDs(a, b string) int {
	pa := strings.Split(short(a), ".")
	pb := strings.Split(short(b), ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, _ := strconv.Atoi(pa[i]) // not a number: 0
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x - y
		}
	}
	return len(pa) - len(pb)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimRight(string(r[:n-1]), " ,:;") + "…"
}

// wrap breaks text into at most max lines of about width characters.
func wrap(s string, width, max int) []string {
	var lines []string
	cur := ""
	for _, w := range strings.Fields(s) {
		if cur != "" && len([]rune(cur))+1+len([]rune(w)) > width {
			lines = append(lines, cur)
			cur = w
			continue
		}
		if cur != "" {
			cur += " "
		}
		cur += w
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	if len(lines) > max {
		lines = lines[:max]
		lines[max-1] = strings.TrimRight(lines[max-1], " ,:;") + " …"
	}
	return lines
}

// html escapes text for an HTML-like label of Graphviz, and for SVG.
func html(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}
