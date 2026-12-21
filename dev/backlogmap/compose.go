package main

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Layout of the page, in SVG units. The graph from Graphviz is scaled into
// the area between the top band and the legend, the next phase sits right.
const (
	minPageW    = 2400.0
	margin      = 32.0
	headerH     = 196.0
	panelW      = 500.0
	legendH     = 64.0
	gap         = 24.0
	graphScale  = 1.3 // points of Graphviz to SVG units
	minGraphH   = 600.0
	panelBlockH = 54.0
)

// Header is what the top band says besides the numbers.
type Header struct {
	Date, Commit, Plan string
}

var (
	svgOpen = regexp.MustCompile(`(?s)<svg\b[^>]*>`)
	viewBox = regexp.MustCompile(`viewBox="([-\d.]+) ([-\d.]+) ([\d.]+) ([\d.]+)"`)
)

// compose puts the SVG of the graph from Graphviz into the page, with the top
// band, the panel of the next phase and the legend.
func compose(graph string, pr Progress, removed int, h Header) (string, error) {
	open := svgOpen.FindStringIndex(graph)
	end := strings.LastIndex(graph, "</svg>")
	if open == nil || end < open[1] {
		return "", fmt.Errorf("the output of dot is not an SVG")
	}
	m := viewBox.FindStringSubmatch(graph[open[0]:open[1]])
	if m == nil {
		return "", fmt.Errorf("the SVG of dot has no viewBox")
	}
	gw, _ := strconv.ParseFloat(m[3], 64)
	gh, _ := strconv.ParseFloat(m[4], 64)
	if gw <= 0 || gh <= 0 {
		return "", fmt.Errorf("the SVG of dot is empty")
	}
	w, hgt := gw*graphScale, gh*graphScale
	pageWidth := math.Max(minPageW, 2*margin+w+gap+panelW)
	next := nextPhase(pr)
	panelH := 0.0
	if next >= 0 {
		panelH = 150 + float64(len(pr.Phases[next].Blocks))*panelBlockH + 150
	}
	bodyH := math.Max(math.Max(hgt, minGraphH), panelH)
	pageH := headerH + bodyH + legendH + 2*margin

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 %.0f %.0f" width="%.0f" height="%.0f" role="img" aria-labelledby="title desc">`+"\n", pageWidth, pageH, pageWidth, pageH)
	fmt.Fprintf(&b, "<title id=\"title\">The backlog of tada: about %d%% of plan v3 done</title>\n", percent(pr.Overall))
	fmt.Fprintf(&b, "<desc id=\"desc\">%d tasks: %d done, %d in progress, %d to do, by phase, with their dependencies. On the right the next phase of the plan.</desc>\n", pr.Tasks, pr.Done, pr.InProgress, pr.ToDo)
	fmt.Fprintf(&b, `<style>.ui text{font-family:"Segoe UI",Helvetica,Arial,sans-serif;fill:%s;font-size:15px}.ui .t{font-size:34px;font-weight:700}.ui .s{fill:%s}.ui .big{font-size:64px;font-weight:700}.ui .b{font-weight:700}.ui .m{text-anchor:middle}.ui .e{text-anchor:end}.ui .sm{font-size:13px}</style>`+"\n", ink, muted)
	fmt.Fprintf(&b, `<rect width="100%%" height="100%%" fill="#fbfcfe"/>`+"\n")

	b.WriteString(`<g class="ui">` + "\n")
	header(&b, pr, h, pageWidth)
	b.WriteString("</g>\n")

	y := margin + headerH
	fmt.Fprintf(&b, `<svg x="%.1f" y="%.1f" width="%.1f" height="%.1f" viewBox="%s %s %s %s">`+"\n", margin, y, w, hgt, m[1], m[2], m[3], m[4])
	b.WriteString(strings.Replace(graph[open[1]:end], `<polygon fill="white" stroke="none"`, `<polygon fill="none" stroke="none"`, 1))
	b.WriteString("</svg>\n")

	b.WriteString(`<g class="ui">` + "\n")
	if next >= 0 {
		panel(&b, pr.Phases[next], pageWidth-margin-panelW, y, panelH)
	}
	legend(&b, margin, y+bodyH+16, removed)
	b.WriteString("</g>\n")
	b.WriteString("</svg>\n")
	return b.String(), nil
}

func header(b *strings.Builder, pr Progress, h Header, pageWidth float64) {
	x, y := margin, margin
	fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="t">The backlog of tada</text>`+"\n", x, y+34)
	fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="s">%s · commit %s · drawn by make backlog-map</text>`+"\n", x, y+62, h.Date, html(h.Commit))
	fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="big">≈ %d %%</text>`+"\n", x, y+142, percent(pr.Overall))
	fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="s">of the work in plan v3 (phases 0–5)</text>`+"\n", x, y+168)

	// One segment per phase, as wide as its planned weeks, filled as far as done.
	bx, bw, by := x+330, pageWidth-2*margin-330-panelW-gap, y+96
	fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="b">Done per phase, each as wide as its planned weeks</text>`+"\n", bx, by-14)
	cx := bx
	for _, pp := range pr.Phases {
		if pp.Weeks <= 0 {
			continue
		}
		sw := bw * pp.Weeks / pr.TotalWeeks
		fmt.Fprintf(b, `<rect x="%.1f" y="%.0f" width="%.1f" height="30" fill="#fff" stroke="%s"/>`+"\n", cx, by, sw-3, line)
		if pp.Share > 0 {
			fmt.Fprintf(b, `<rect x="%.1f" y="%.0f" width="%.1f" height="30" fill="%s"/>`+"\n", cx, by, (sw-3)*pp.Share, doneLine)
		}
		label := fmt.Sprintf("%s · %d%%", pp.ID, percent(pp.Share))
		if pp.Tasks == 0 {
			label = pp.ID + " · not in the backlog"
		}
		fmt.Fprintf(b, `<text x="%.1f" y="%.0f" class="sm">%s</text>`+"\n", cx+4, by+50, html(label))
		fmt.Fprintf(b, `<text x="%.1f" y="%.0f" class="sm s">%s</text>`+"\n", cx+4, by+68, html(truncate(fmt.Sprintf("%g wk, %s", pp.Weeks, pp.Name), int(sw/7.5))))
		cx += sw
	}
	fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="sm s">Rough estimate, about ±10 points: each phase counts with the weeks plan v3 planned for it (%g in all; phase 6 is ongoing and left out), and inside a phase by acceptance criteria checked. Phases not in the backlog count 0 %%. Phase 1 has grown beyond its plan.</text>`+"\n", bx, by+94, pr.TotalWeeks)

	// Plain counts, to compare with the estimate.
	rx := pageWidth - margin
	fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="e b">%d of %d tasks done</text>`+"\n", rx, y+34, pr.Done, pr.Tasks)
	fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="e s">%d in progress · %d to do · %d blocked</text>`+"\n", rx, y+60, pr.InProgress, pr.ToDo, pr.Blocked)
	fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="e s sm">by count, without the work that is not in the backlog yet</text>`+"\n", rx, y+82)
}

func panel(b *strings.Builder, p PhaseProgress, x, y, h float64) {
	fmt.Fprintf(b, `<rect x="%.0f" y="%.0f" width="%.0f" height="%.0f" rx="14" fill="#fff" stroke="%s" stroke-width="2" stroke-dasharray="8 6"/>`+"\n", x, y, panelW, h, todoLine)
	tx := x + 22
	fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="s b">NEXT IN THE PLAN</text>`+"\n", tx, y+34)
	fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="b" style="font-size:24px">Phase %s</text>`+"\n", tx, y+66, p.ID)
	fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="b" style="font-size:19px">%s</text>`+"\n", tx, y+92, html(p.Name))
	fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="s">about %g weeks planned · no tasks in the backlog yet</text>`+"\n", tx, y+118, p.Weeks)
	by := y + 140
	for _, block := range p.Blocks {
		fmt.Fprintf(b, `<rect x="%.0f" y="%.0f" width="%.0f" height="%.0f" rx="8" fill="%s" stroke="%s" stroke-dasharray="6 4"/>`+"\n", tx, by, panelW-44, panelBlockH-10, todoFill, todoLine)
		for i, l := range wrap(block, 58, 2) {
			fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="sm">%s</text>`+"\n", tx+12, by+19+float64(i)*17, html(l))
		}
		by += panelBlockH
	}
	if p.Gate != "" {
		fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="b">Gate after phase %s</text>`+"\n", tx, by+26, p.ID)
		for i, l := range wrap(p.Gate, 60, 4) {
			fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="sm">%s</text>`+"\n", tx, by+48+float64(i)*18, html(l))
		}
	}
	fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="sm s">From plans/01-platform-plan-v3.md §16, in dev/backlogmap/phases.yaml</text>`+"\n", tx, y+h-14)
}

func legend(b *strings.Builder, x, y float64, removed int) {
	items := []struct{ fill, stroke, dash, text string }{
		{doneFill, doneLine, "", "Done"},
		{activeFill, activeLine, "", "In progress"},
		{todoFill, todoLine, "", "To do"},
		{todoFill, todoLine, "4 3", "To do, blocked"},
	}
	cx := x
	for _, it := range items {
		fmt.Fprintf(b, `<rect x="%.0f" y="%.0f" width="34" height="20" rx="5" fill="%s" stroke="%s" stroke-dasharray="%s"/>`+"\n", cx, y, it.fill, it.stroke, it.dash)
		fmt.Fprintf(b, `<text x="%.0f" y="%.0f">%s</text>`+"\n", cx+42, y+15, it.text)
		cx += 190
	}
	lines := []struct{ color, width, text string }{
		{line, "1.5", "between done tasks"},
		{muted, "2", "into an open task"},
		{alert, "3", "an open dependency that blocks"},
	}
	for _, l := range lines {
		fmt.Fprintf(b, `<line x1="%.0f" y1="%.0f" x2="%.0f" y2="%.0f" stroke="%s" stroke-width="%s"/>`+"\n", cx, y+10, cx+40, y+10, l.color, l.width)
		fmt.Fprintf(b, `<text x="%.0f" y="%.0f">%s</text>`+"\n", cx+50, y+15, l.text)
		cx += 300
	}
	fmt.Fprintf(b, `<text x="%.0f" y="%.0f" class="sm s">An arrow points from a dependency to the task that waits for it. %d edges that another path already implies are left out. Hover a task for its full title.</text>`+"\n", x, y+44, removed)
}

func percent(f float64) int { return int(math.Round(f * 100)) }
