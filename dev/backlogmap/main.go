// Command backlogmap draws the backlog as an SVG map: the tasks by phase with
// their state and dependencies, an estimate of how much of plan v3 is done, and
// the next phase of the plan. It only reads the backlog. Graphviz lays out the
// graph. Run it as make backlog-map.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	out := flag.String("out", "dist", "directory for backlog-map.svg and backlog-map.html")
	phasesFile := flag.String("phases", "dev/backlogmap/phases.yaml", "the phases of the plan")
	cli := flag.String("backlog", "backlog", "the backlog CLI")
	dotCmd := flag.String("dot", "dev/backlogmap/dot.sh", "a command that reads DOT and prints SVG; a local dot works with -dot='dot -Tsvg'")
	keepDot := flag.Bool("keep-dot", false, "also write backlog-map.dot")
	flag.Parse()
	if err := draw(*out, *phasesFile, *cli, *dotCmd, *keepDot); err != nil {
		fmt.Fprintln(os.Stderr, "backlogmap:", err)
		os.Exit(1)
	}
}

func draw(out, phasesFile, cli, dotCmd string, keepDot bool) error {
	phases, err := readPhases(phasesFile)
	if err != nil {
		return err
	}
	b, err := load(cli)
	if err != nil {
		return err
	}
	pr := progress(phases.Phases, b.Tasks)
	es, removed := edges(b.Tasks)
	graph := dot(columns(phases.Phases, b.Tasks), es)

	fields := strings.Fields(dotCmd)
	cmd := exec.Command(fields[0], fields[1:]...)
	cmd.Stdin = strings.NewReader(graph)
	cmd.Stderr = os.Stderr
	svg, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("%s: %w", dotCmd, err)
	}
	commit, _ := exec.Command("git", "rev-parse", "--short", "HEAD").Output()
	page, err := compose(string(svg), pr, removed, Header{
		Date:   time.Now().Format("2006-01-02 15:04"),
		Commit: string(bytes.TrimSpace(commit)),
		Plan:   phases.Plan,
	})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	files := map[string]string{
		"backlog-map.svg":  page,
		"backlog-map.html": htmlPage(page),
	}
	if keepDot {
		files["backlog-map.dot"] = graph
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(out, name), []byte(content), 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("%s: %d tasks, about %d%% of plan v3 done\n", filepath.Join(out, "backlog-map.svg"), pr.Tasks, percent(pr.Overall))
	return nil
}

// htmlPage wraps the SVG in a page of its own, for the claude.ai artifact.
func htmlPage(svg string) string {
	return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>tada backlog map</title>
<meta name="claude:search" content="A wide map of a software project's backlog: tasks as boxes grouped by phase, coloured by state, with arrows for their dependencies. At the top an estimate of how much of the plan is done, on the right the building blocks of the next phase. Also called a dependency graph, roadmap or progress overview.">
<style>html,body{margin:0;background:#fbfcfe}body{overflow-x:auto}svg{display:block;width:100%;min-width:2000px;height:auto}</style>
</head>
<body>
` + svg + `</body>
</html>
`
}
