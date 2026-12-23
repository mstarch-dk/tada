package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"tada/internal/backlogimport"
)

// importBacklog is the trial run of the import from Backlog.md (ADR-0038). It
// runs where the project is, and asks no server of tada. The import itself
// follows with TASK-29.11.
func importBacklog(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("tada backlog import", flag.ContinueOnError)
	flags.SetOutput(stderr)
	trial := flags.Bool("trial", false, "only say what would be imported and lost")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 || !*trial {
		return errors.New("want --trial and the directory of the project. Only the trial run exists so far")
	}
	project, err := backlogimport.Read(ctx, backlogimport.Command(flags.Arg(0)))
	if err != nil {
		return err
	}
	plan := backlogimport.Map(project, time.Now())
	say("%s", summary(plan))
	if project.OtherBranches {
		say("\nIn a git checkout, Backlog.md mixes in what other branches and worktrees have. For exactly one commit, unpack it with git archive in a directory outside git and try that.")
	}
	say("\nNothing was written.")
	if len(plan.Losses) == 0 {
		say("Everything has a place in tada.")
		return nil
	}
	say("\nNo place in tada:")
	for _, l := range plan.Losses {
		value := ""
		if l.Value != "" {
			value = " " + oneLine(shortened(l.Value))
		}
		say("  %s  %s%s\n        %s", oneLine(l.Where), oneLine(l.Field), value, oneLine(l.Why))
	}
	return fmt.Errorf("%d values have no place", len(plan.Losses))
}

// summary counts what an import would store, to compare with Backlog.md.
func summary(p backlogimport.Plan) string {
	states := map[string]int{}
	counts := make([]int, 9)
	for _, i := range p.Items {
		states[i.State]++
		if i.Parent != "" {
			counts[0]++
		}
		for n, more := range []int{len(i.BlockedBy), len(i.Labels), len(i.Criteria) + len(i.DoneList), len(i.Questions), len(i.Comments), len(i.History), len(i.References) + len(i.Documentation) + len(i.Decisions), len(i.ChangedFiles)} {
			counts[n+1] += more
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d items and %d milestones", len(p.Items), len(p.Milestones))
	for _, state := range slices.Sorted(maps.Keys(states)) {
		fmt.Fprintf(&b, "\n  %5d %s", states[state], state)
	}
	b.WriteString("\nwith")
	for n, what := range []string{"parents", "dependencies", "labels", "criteria", "questions", "comments", "entries of the history", "links", "changed files"} {
		fmt.Fprintf(&b, "\n  %5d %s", counts[n], what)
	}
	return b.String()
}

func shortened(s string) string {
	if r := []rune(s); len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return s
}
