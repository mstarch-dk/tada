package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

// outcomes shows the revert rate and the signals behind it.
func outcomes(ctx context.Context, args []string) error {
	client, address, option, err := connection()
	if err != nil {
		return err
	}
	request := &tadav1.GetOutcomesRequest{}
	if len(args) > 0 {
		request.Repository = args[0]
	}
	answer, err := tadav1connect.NewOutcomeServiceClient(client, address, option).GetOutcomes(ctx, connect.NewRequest(request))
	if err != nil {
		return err
	}
	printOutcomes(stdout, answer.Msg)
	return nil
}

func printOutcomes(to io.Writer, o *tadav1.GetOutcomesResponse) {
	line := func(format string, args ...any) { _, _ = fmt.Fprintf(to, format+"\n", args...) }
	if o.Merges == 0 {
		line("Revert rate within 30 days: none yet, no merge is older than 30 days.")
	} else {
		line("Revert rate within 30 days: %.1f %%, %d of %d merges.", 100*float64(o.Reverted)/float64(o.Merges), o.Reverted, o.Merges)
	}
	line("%d merges are still in their 30 days, and not in the rate.", o.Waiting)
	if len(o.OpenGates) > 0 {
		line("\nChanges that a person could approve although a gate had failed, or without the yes of the reviewer:")
		for _, g := range o.OpenGates {
			line("  %-16s %d, of these %d approved and %d rejected", g.Gate, g.Open, g.Approved, g.Rejected)
		}
	}
	if len(o.Signals) == 0 {
		return
	}
	line("\nSignals; only those marked counted are in the rate:")
	for _, s := range o.Signals {
		source := "commit " + s.Commit[:min(len(s.Commit), 12)]
		if s.PullRequestNumber != 0 {
			source = fmt.Sprintf("pull request #%d", s.PullRequestNumber)
			if s.Author != "" {
				source += " by " + s.Author
			}
		}
		about := ""
		if s.RunId != "" {
			about = fmt.Sprintf(", about #%d of run %s", s.PromotedPullRequestNumber, s.RunId)
		}
		counted := ""
		if s.Counted {
			counted = ", counted"
		}
		line("  %s  %-9s %-6s %s in %s%s%s: %s", s.OccurredAt.AsTime().Local().Format(time.DateOnly), s.Link, s.Kind,
			source, revealed(s.Repository), about, counted, revealed(s.Reason))
	}
}
