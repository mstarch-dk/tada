package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

// scoreboard shows which models did which work, and what an accepted item cost.
func scoreboard(ctx context.Context, args []string) (err error) {
	flags := flag.NewFlagSet("scoreboard", flag.ContinueOnError)
	days := flags.Int("days", 180, "")
	req := &tadav1.GetScoreboardRequest{}
	if req.Repository, err = oneRepository(flags, args); err != nil {
		return err
	}
	if *days < 1 || *days > 3650 {
		return errors.New("want a number of days between 1 and 3650")
	}
	req.Days = int32(*days) //nolint:gosec // checked above
	client, address, option, err := connection()
	if err != nil {
		return err
	}
	answer, err := tadav1connect.NewScoreboardServiceClient(client, address, option).GetScoreboard(ctx, connect.NewRequest(req))
	if err != nil {
		return err
	}
	printScoreboard(stdout, answer.Msg)
	return nil
}

func printScoreboard(to io.Writer, answer *tadav1.GetScoreboardResponse) {
	line := func(format string, args ...any) { _, _ = fmt.Fprintf(to, format+"\n", args...) }
	if len(answer.Scores) == 0 {
		line("No model has worked on an item in the last %d days. Runs with a script or a recording in place of a model do not count.", answer.Days)
		printProviders(line, answer)
		return
	}
	line("Items on which models worked in the last %d days. Models get different items, so easy work flatters one of them.", answer.Days)
	before := ""
	for _, s := range answer.Scores {
		if title := oneLine(s.Role) + ", " + workType(s.Type); title != before {
			line("\n%s:", title)
			before = title
		}
		line("  %s%s", oneLine(s.Model), served(s.Provider, s.Version, s.VersionUnknown))
		merged := "merged, not known whether a person changed the code"
		if s.Role == "planner" {
			merged = "plans that a person approved"
		}
		for _, part := range []struct {
			count int32
			words string
		}{
			{s.Unchanged, "merged unchanged"}, {s.Edited, "merged after a person changed the code"}, {s.EditUnknown, merged},
			{s.Reverted, "merged and reverted later"}, {s.Closed, "closed"}, {s.NotFinished, "not finished"},
		} {
			if part.count > 0 {
				line("    %4d %s", part.count, part.words)
			}
		}
		if s.Accepted == nil {
			line("         no item has a result yet")
		} else {
			line("    accepted: %s of %d", percent(s.Accepted), s.Unchanged+s.Edited+s.EditUnknown+s.Reverted+s.Closed+s.NotFinished)
		}
		if s.CostPerAccepted != nil {
			line("    cost for each accepted item: %s", figure(s.CostPerAccepted, euros))
			line("    time for each accepted item: %s", figure(s.SecondsPerAccepted, minutes))
		}
		line("    cost of all its work: %s", euros(float64(s.CostMicroeuro)))
		var rest []string
		for _, part := range []struct {
			count int32
			words string
		}{
			{s.Open, "still open"}, {s.OtherEnd, "ended without a change for a good reason"}, {s.Unclear, "failed, and nobody has said why (tada failures check)"},
			{s.Apart, "not because of the model"},
		} {
			if part.count > 0 {
				rest = append(rest, fmt.Sprintf("%d %s", part.count, part.words))
			}
		}
		if len(rest) > 0 {
			line("    not in the share: %s", strings.Join(rest, "; "))
		}
		if s.CostApartMicroeuro > 0 {
			line("    not in its cost: %s of runs that failed for another reason than the model", euros(float64(s.CostApartMicroeuro)))
		}
	}
	for _, r := range answer.Rankings {
		title := workType(r.Type)
		if len(r.ByAccepted) == 0 {
			line("\nNo ranking for %s: it needs two models with at least %d items with a result each.", title, answer.LeastItems)
			continue
		}
		line("\nBest for %s, by the worse end of the interval:", title)
		line("  most accepted: %s%s", ranking(r.ByAccepted), chance(r.AcceptedClose))
		if len(r.ByCost) > 0 {
			line("  least cost for each accepted item: %s%s", ranking(r.ByCost), chance(r.CostClose))
		}
	}
	printProviders(line, answer)
	line("\nThe intervals are of 95 %%. This only informs you: tada models set changes a model.")
}

// served says who served a model, and which version of it.
func served(provider, version string, unknown bool) string {
	text := ""
	if provider != "" {
		text = " from " + oneLine(provider)
	}
	switch {
	case version != "":
		text += ", version " + oneLine(version)
	case unknown:
		text += ", version not known"
	}
	return text
}

// printProviders shows how the calls went: a provider can fail although its
// models are good.
func printProviders(line func(string, ...any), answer *tadav1.GetScoreboardResponse) {
	if len(answer.Providers) == 0 {
		return
	}
	line("\nCalls to providers in the last %d days, also for evaluations:", answer.Days)
	show := func(indent string, u *tadav1.Use) {
		line("%s%d calls for %s; %.0f %% of the input came from the cache; an answer took %.0f s (median)", indent, u.Calls, euros(float64(u.CostMicroeuro)), 100*u.Cached, u.MedianSeconds)
		if u.Outages+u.OtherFailures+u.Retries > 0 {
			line("%s%d failed because of the provider, %d for another reason; %d tried again", indent, u.Outages, u.OtherFailures, u.Retries)
		}
	}
	for _, p := range answer.Providers {
		line("  %s", oneLine(p.Provider))
		show("    ", p.Total)
		for _, m := range p.Models {
			line("    %s%s", oneLine(m.Model), served("", m.Version, m.VersionUnknown))
			show("      ", m.Use)
		}
	}
}

func workType(name string) string {
	return cmp.Or(strings.ReplaceAll(oneLine(name), "_", " "), "type of work not known")
}

func ranking(names []string) string {
	var list []string
	for i, name := range names {
		list = append(list, fmt.Sprintf("%d. %s", i+1, oneLine(name)))
	}
	return strings.Join(list, ", ")
}

func chance(is bool) string {
	if is {
		return " (the first two are so close that it can be chance)"
	}
	return ""
}

func percent(f *tadav1.Figure) string {
	return fmt.Sprintf("%.0f %% (%.0f to %.0f %%)", 100*f.Value, 100*f.Low, 100*f.High)
}

func figure(f *tadav1.Figure, words func(float64) string) string {
	switch {
	case !f.HasInterval:
		return words(f.Value) + " (too few items for an interval)"
	case f.NoHigh:
		return fmt.Sprintf("%s (%s or more)", words(f.Value), words(f.Low))
	}
	return fmt.Sprintf("%s (%s to %s)", words(f.Value), words(f.Low), words(f.High))
}

func euros(microeuro float64) string { return fmt.Sprintf("€%.2f", microeuro/1e6) }

func minutes(seconds float64) string {
	return fmt.Sprintf("%.0f min", (time.Duration(seconds) * time.Second).Minutes())
}
