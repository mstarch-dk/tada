package main

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

func repositoryChecks(ctx context.Context, args []string) error {
	c, err := repositoryService()
	if err != nil {
		return err
	}
	answer, err := c.GetCapabilities(ctx, connect.NewRequest(&tadav1.GetCapabilitiesRequest{Repository: args[0]}))
	if err != nil {
		return err
	}
	printCapabilities(stdout, args[0], answer.Msg)
	return nil
}

// printCapabilities shows the same as the page. Every word about a language comes
// from the server.
func printCapabilities(to io.Writer, repository string, c *tadav1.GetCapabilitiesResponse) {
	line := liner(to)
	line("What tada can check in %s", oneLine(repository))
	if c.Commit == "" {
		line("Nobody has counted the files yet. tada does that a few minutes after it can read the repository.")
	} else {
		line("%d files of main at %.12s, counted on %s", c.Files, oneLine(c.Commit), c.CountedAt.AsTime().Local().Format(time.DateTime))
		if len(c.Languages) == 0 {
			line("tada knows no language of these files.")
		}
	}
	for _, l := range c.Languages {
		endings := "only to name packages"
		if len(l.Endings) > 0 {
			endings = oneLine(strings.Join(l.Endings, " "))
		}
		line("\n%s, files: %d (%s)", oneLine(l.Name), l.Files, endings)
		for _, a := range l.Capabilities {
			line("  %-24s %-10s %s", oneLine(a.Title), strings.ReplaceAll(oneLine(a.Level), "_", " "), oneLine(a.Means))
			if a.Work != "" {
				line("  %-35s For the work: %s", "", oneLine(a.Work))
			}
		}
	}
	if len(c.Others) > 0 {
		var others []string
		for _, o := range c.Others {
			others = append(others, fmt.Sprintf("%s %d", oneLine(o.Ending), o.Files))
		}
		line("\nOther files: %s\n  %s", strings.Join(others, ", "), oneLine(c.OthersMean))
	}
	if c.RequiredChecks == nil {
		line("\ntada has no environment for this repository, so it cannot work there yet.")
		return
	}
	line("\nRequired checks on GitHub that can still fail")
	printRequiredChecks(line, c.RequiredChecks)
}

func printRequiredChecks(line func(string, ...any), checks *tadav1.RequiredChecks) {
	switch {
	case !checks.Compared:
		line("  Nobody has compared them with what tada runs, so each of them can.")
	case len(checks.NotCovered) == 0:
		line("  tada checks the same as they do.")
	}
	for _, check := range checks.NotCovered {
		line("  %s. tada does not check: %s", revealed(check.Name), revealed(strings.Join(check.Missing, ". ")))
	}
}
