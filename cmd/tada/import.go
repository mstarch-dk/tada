package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect"

	"tada/internal/auth"
	"tada/internal/backlogimport"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
	"tada/internal/redact"
)

// importBacklog brings a project of Backlog.md into the shared backlog
// (ADR-0038). It reads the project where it is. The trial run asks no server.
func importBacklog(ctx context.Context, args []string) error {
	const usage = "usage: tada backlog import --trial <directory>, or: tada backlog import [--repo <owner/name>] [--accept-losses <number>] <directory>"
	flags := flag.NewFlagSet("tada backlog import", flag.ContinueOnError)
	flags.SetOutput(stderr)
	trial := flags.Bool("trial", false, "only say what would be imported and lost, without a server")
	repository := repositoryFlag(flags)
	accepted := flags.Int("accept-losses", 0, "how many values you accept to lose: the `number` that the trial run names")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return errors.New(usage)
	}
	project, err := backlogimport.Read(ctx, backlogimport.Command(flags.Arg(0)))
	if err != nil {
		return err
	}
	plan := backlogimport.Map(project, time.Now())
	say("%s", summary(plan))
	if project.OtherBranches {
		say("\nIn a git checkout, Backlog.md mixes in what other branches and worktrees have. For exactly one commit, unpack it with git archive in a directory outside git and use that.")
	}
	if len(plan.Losses) == 0 {
		say("\nEverything has a place in tada.")
	} else {
		say("\nNo place in tada:")
	}
	for _, l := range plan.Losses {
		value := ""
		if l.Value != "" {
			value = " " + oneLine(shortened(redact.Text(l.Value, nil)))
		}
		say("  %s  %s%s\n        %s", oneLine(l.Where), oneLine(l.Field), value, oneLine(l.Why))
	}
	sayPlaces(plan.Texts())
	if *trial {
		say("\nNothing was written.")
	}
	switch losses := len(plan.Losses); {
	case *trial && losses == 0:
		return nil
	case *trial:
		return fmt.Errorf("%d values have no place", losses)
	case losses != *accepted:
		return fmt.Errorf("%d values have no place, and nothing was imported. If you accept that, add --accept-losses %d", losses, losses)
	}

	client, name, err := backlogFiles(*repository)
	if err != nil {
		return err
	}
	var answer *tadav1.ImportBacklogResponse
	err = confirmed(ctx, func(ctx context.Context) (err error) {
		answer, err = backlogimport.Send(ctx, client.ImportBacklog, name, *accepted, project)
		return err
	})
	if err != nil {
		return err
	}
	if answer.AlreadyThere {
		say("\n%s has exactly this already. Nothing was changed.", oneLine(name))
		return nil
	}
	say("\nImported %d items and %d milestones into %s. Nothing is released to tada.", answer.ItemCount, answer.MilestoneCount, oneLine(name))
	return nil
}

// exportBacklog writes the shared backlog as files that Backlog.md reads.
func exportBacklog(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("tada backlog export", flag.ContinueOnError)
	flags.SetOutput(stderr)
	repository := repositoryFlag(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return errors.New("usage: tada backlog export [--repo <owner/name>] <new directory>")
	}
	client, name, err := backlogFiles(*repository)
	if err != nil {
		return err
	}
	answer, err := client.ExportBacklog(ctx, connect.NewRequest(&tadav1.ExportBacklogRequest{Repository: name}))
	if err != nil {
		return err
	}
	files := make([]backlogimport.File, len(answer.Msg.Files))
	for i, f := range answer.Msg.Files {
		files[i] = backlogimport.File{Path: f.Path, Content: f.Content}
	}
	if err := backlogimport.Save(flags.Arg(0), files); err != nil {
		return err
	}
	say("Wrote %d items of %s to %s. To read them, run backlog there.", answer.Msg.ItemCount, oneLine(name), oneLine(flags.Arg(0)))
	if n := len(answer.Msg.Missing); n > 0 {
		say("%d things have no field in Backlog.md, or are not exactly the same. They are in %s.", n, backlogimport.MissingFile)
	}
	say("\nThis is a copy: tada does not follow changes in it. It has texts of agents and of strangers. Read it before you put it where others see it, such as a public repository.")
	return nil
}

// sayPlaces lists the texts in which a secret seems to be, without the secret.
func sayPlaces(texts []auth.Typed) {
	const most = 20
	var places []string
	for _, t := range texts {
		for _, kind := range redact.Find(t.Text) {
			places = append(places, oneLine(redact.Text(t.Field, nil))+" ("+kind+")")
		}
	}
	if len(places) == 0 {
		return
	}
	say("\nThese seem to have a secret in them. Take it out in Backlog.md, or confirm it when you import:")
	for _, p := range places[:min(most, len(places))] {
		say("  %s", p)
	}
	if more := len(places) - most; more > 0 {
		say("  and %d more", more)
	}
}

func repositoryFlag(flags *flag.FlagSet) *string {
	return flags.String("repo", os.Getenv("TADA_REPOSITORY"), "the repository as `owner/name`, on staging or on GitHub. Otherwise TADA_REPOSITORY, or the remote origin of this checkout")
}

// backlogFiles connects, and returns the repository that is meant.
func backlogFiles(repository string) (tadav1connect.BacklogFilesServiceClient, string, error) {
	if repository == "" {
		if repository = originRepository(); repository == "" {
			return nil, "", errors.New("which repository? Use --repo <owner/name>, set TADA_REPOSITORY, or work in a checkout with a remote origin")
		}
	}
	client, address, option, err := connection()
	if err != nil {
		return nil, "", err
	}
	return tadav1connect.NewBacklogFilesServiceClient(client, address, option), repository, nil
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
