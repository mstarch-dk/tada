package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

func failureService() (tadav1connect.FailureServiceClient, error) {
	client, address, option, err := connection()
	if err != nil {
		return nil, err
	}
	return tadav1connect.NewFailureServiceClient(client, address, option), nil
}

// oneRepository reads the flags of a command that can have one repository after them.
func oneRepository(flags *flag.FlagSet, args []string) (string, error) {
	flags.SetOutput(io.Discard)
	if err := flags.Parse(args); err != nil {
		return "", err
	}
	if flags.NArg() > 1 || flags.NArg() == 1 && strings.Count(flags.Arg(0), "/") != 1 {
		return "", errors.New("want at most one repository, as owner/name, after the flags")
	}
	return flags.Arg(0), nil
}

// failures counts what came of the runs.
func failures(ctx context.Context, args []string) (err error) {
	flags := flag.NewFlagSet("failures", flag.ContinueOnError)
	days := flags.Int("days", 30, "")
	madeUp := flags.Bool("made-up", false, "")
	req := &tadav1.GetFailuresRequest{}
	if req.Repository, err = oneRepository(flags, args); err != nil {
		return err
	}
	if *days < 1 || *days > 3650 {
		return errors.New("want a number of days between 1 and 3650")
	}
	req.Days, req.MadeUp = int32(*days), *madeUp //nolint:gosec // checked above
	c, err := failureService()
	if err != nil {
		return err
	}
	answer, err := c.GetFailures(ctx, connect.NewRequest(req))
	if err != nil {
		return err
	}
	printFailures(stdout, answer.Msg)
	return nil
}

// ends in the order in which they are shown, in words.
var ends = []struct{ result, words string }{
	{"change", "made a change"}, {"plan", "made a plan"}, {"question", "asked a question"}, {"split", "proposed to split the item"},
	{"not_needed", "had nothing to do"}, {"draft", "left a draft"}, {"stopped", "were stopped by a person"}, {"failed", "failed"},
}

func printFailures(to io.Writer, answer *tadav1.GetFailuresResponse) {
	line := func(format string, args ...any) { _, _ = fmt.Fprintf(to, format+"\n", args...) }
	total, results := int32(0), map[string]int32{}
	var classified []*tadav1.ResultCount // those that failed, and others with a class
	for _, r := range answer.Results {
		total += r.Runs
		results[r.Result] += r.Runs
		if r.Result == "failed" || r.Class != "" {
			classified = append(classified, r)
		}
	}
	if total == 0 {
		line("No run ended in the last %d days.", answer.Days)
		return
	}
	line("%d runs ended in the last %d days:", total, answer.Days)
	for _, end := range ends {
		if n := results[end.result]; n > 0 {
			line("  %4d %s", n, end.words)
		}
	}
	if len(classified) == 0 {
		return
	}

	const none = "no class yet"
	line("\nBy class:")
	for _, g := range grouped(classified, func(r *tadav1.ResultCount) string {
		if r.Class == "" {
			return fmt.Sprintf("%-20s %-12s", none, "")
		}
		return fmt.Sprintf("%-20s %-12s", oneLine(r.Class), oneLine(r.Cause))
	}) {
		var by []string
		for _, source := range []struct{ name, words string }{{"rule", "by a rule"}, {"model", "proposed by a model"}, {"person", "said by a person"}} {
			if n := count(g.rows, func(r *tadav1.ResultCount) bool { return r.Source == source.name }); n > 0 {
				by = append(by, fmt.Sprintf("%d %s", n, source.words))
			}
		}
		if n := count(g.rows, func(r *tadav1.ResultCount) bool { return r.Class != "" && !r.Settled }); n > 0 {
			by = append(by, fmt.Sprintf("%d wait for a person", n))
		}
		line("  %4d %s %s", g.runs, g.name, strings.Join(by, ", "))
	}

	for _, view := range []struct {
		title string
		name  func(*tadav1.ResultCount) string
	}{
		{"By model", func(r *tadav1.ResultCount) string { return cmp.Or(oneLine(r.Model), "no agent worked") }},
		{"By version of the definitions", definitionOf},
	} {
		line("\n%s, of all runs there:", view.title)
		for _, g := range grouped(answer.Results, view.name) {
			bad := slices.DeleteFunc(slices.Clone(g.rows), func(r *tadav1.ResultCount) bool { return r.Result != "failed" && r.Class == "" })
			line("  %s: %d runs, %d failed, %d of them because of the model", g.name, g.runs,
				count(g.rows, func(r *tadav1.ResultCount) bool { return r.Result == "failed" }),
				count(bad, func(r *tadav1.ResultCount) bool { return r.Result == "failed" && r.Cause == "model" }))
			for _, class := range grouped(bad, func(r *tadav1.ResultCount) string { return cmp.Or(oneLine(r.Class), none) }) {
				line("    %4d %s", class.runs, class.name)
			}
		}
	}

	for _, c := range answer.Checked {
		line("\nA person said the same as the %s in %d of %d runs.", oneLine(c.Source), c.Agreed, c.Checked)
	}
	line("\ntada failures check shows what a person should look at.")
}

func definitionOf(r *tadav1.ResultCount) string {
	switch {
	case r.Pipeline == "" && r.TadaVersion == "":
		return "no agent worked"
	case r.Version > 0:
		return fmt.Sprintf("%s v%d", oneLine(r.Pipeline), r.Version)
	}
	// Those that are part of tada have no number of their own.
	return fmt.Sprintf("%s of tada %.12s", cmp.Or(oneLine(r.Pipeline), "definitions"), oneLine(cmp.Or(r.TadaVersion, "unknown")))
}

type group struct {
	name string
	runs int32
	rows []*tadav1.ResultCount
}

// grouped puts the rows with the same name together, the largest group first.
func grouped(rows []*tadav1.ResultCount, name func(*tadav1.ResultCount) string) []group {
	groups := map[string]group{}
	for _, r := range rows {
		g := groups[name(r)]
		groups[name(r)] = group{name(r), g.runs + r.Runs, append(g.rows, r)}
	}
	return slices.SortedFunc(maps.Values(groups), func(a, b group) int {
		return cmp.Or(cmp.Compare(b.runs, a.runs), cmp.Compare(a.name, b.name))
	})
}

func count(rows []*tadav1.ResultCount, which func(*tadav1.ResultCount) bool) (runs int32) {
	for _, r := range rows {
		if which(r) {
			runs += r.Runs
		}
	}
	return runs
}

func failuresToCheck(ctx context.Context, args []string) (err error) {
	flags := flag.NewFlagSet("failures check", flag.ContinueOnError)
	madeUp := flags.Bool("made-up", false, "")
	req := &tadav1.ListFailuresToCheckRequest{}
	if req.Repository, err = oneRepository(flags, args); err != nil {
		return err
	}
	req.MadeUp = *madeUp
	c, err := failureService()
	if err != nil {
		return err
	}
	answer, err := c.ListFailuresToCheck(ctx, connect.NewRequest(req))
	if err != nil {
		return err
	}
	printFailuresToCheck(stdout, answer.Msg)
	return nil
}

func printFailuresToCheck(to io.Writer, answer *tadav1.ListFailuresToCheckResponse) {
	line := func(format string, args ...any) { _, _ = fmt.Fprintf(to, format+"\n", args...) }
	if len(answer.Failures) == 0 {
		line("There is nothing to check.")
		return
	}
	for _, f := range answer.Failures {
		line("%s  %s  %s: %s", f.RunId, f.EndedAt.AsTime().Local().Format(time.DateOnly), oneLine(f.Repository), oneLine(f.Title))
		line("  ended:  %s", oneLine(cmp.Or(f.EndReason, "without a reason")))
		switch {
		case f.Class != "" && f.Source == "model":
			line("  class:  %s (%s), proposed by %s: %s", oneLine(f.Class), oneLine(f.Cause), oneLine(f.SaidBy), oneLine(cmp.Or(f.Reason, "without a reason")))
		case f.Class != "":
			line("  class:  %s (%s), by the rule %s: %s", oneLine(f.Class), oneLine(f.Cause), oneLine(f.SaidBy), oneLine(f.Reason))
		case f.Problem != "":
			line("  class:  none, because %s", oneLine(f.Problem))
		default:
			line("  class:  none, because no rule knows this failure")
		}
	}
	if more := int(answer.Total) - len(answer.Failures); more > 0 {
		line("And %d more.", more)
	}
	line("\nLook at a run with tada show <run id>, and say why it failed with:")
	line("  tada failures classify <run id> <class> [reason]")
	line("The same class confirms it. The classes:")
	printClasses(to, answer.Classes)
}

func printClasses(to io.Writer, classes []*tadav1.FailureClass) {
	for _, c := range classes {
		_, _ = fmt.Fprintf(to, "  %-20s %-12s %s\n", oneLine(c.Name), oneLine(c.Cause), oneLine(c.About))
	}
}

func failureClasses(ctx context.Context, args []string) error {
	if len(args) > 0 {
		return errors.New("tada failures classes has no arguments")
	}
	c, err := failureService()
	if err != nil {
		return err
	}
	answer, err := c.GetFailures(ctx, connect.NewRequest(&tadav1.GetFailuresRequest{Days: 1}))
	if err != nil {
		return err
	}
	printClasses(stdout, answer.Msg.Classes)
	return nil
}

func classifyRun(ctx context.Context, args []string) error {
	c, err := failureService()
	if err != nil {
		return err
	}
	if _, err := c.ClassifyRun(ctx, connect.NewRequest(&tadav1.ClassifyRunRequest{RunId: args[0], Class: args[1], Reason: strings.Join(args[2:], " ")})); err != nil {
		return err
	}
	printLine("Stored. This class counts now; classify the run again to correct it.")
	return nil
}
