package main

import (
	"context"
	"fmt"
	"io"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

func listNotes(ctx context.Context, args []string) error {
	f := newBacklogFlags("note list", "[flags]")
	if _, err := f.open(args, 0, 0); err != nil {
		return helped(err)
	}
	answer, err := f.client.ListNotes(ctx, connect.NewRequest(&tadav1.ListNotesRequest{Repository: f.repository}))
	if err != nil {
		return err
	}
	if f.json {
		return printJSON("note-list", answer.Msg)
	}
	printNotes(stdout, answer.Msg)
	return nil
}

func printNotes(to io.Writer, list *tadav1.ListNotesResponse) {
	line := liner(to)
	if len(list.Notes) == 0 {
		line("No closing note was passed on to other agents yet.")
		return
	}
	line("Agents wrote these texts, and nobody has checked them. To hide one from other agents: tada note hide <run id>")
	for _, n := range list.Notes {
		state := "agents get it"
		if n.HiddenBecause != "" {
			state = "HIDDEN from agents: " + oneLine(n.HiddenBecause)
		}
		line("\n== %s %s\n  run %s, %s", oneLine(n.ItemNumber), oneLine(n.ItemTitle), oneLine(n.Note.RunId), passedOn(n.Note))
		if n.PullRequestNumber > 0 {
			line("  pull request %d", n.PullRequestNumber)
		}
		line("  %s", state)
		printNote(line, n.Note)
	}
	if more := int(list.Total) - len(list.Notes); more > 0 {
		line("\n%d older ones are not here. They are on the pages of their items.", more)
	}
}

// passedOn says who let a note go on, and when.
func passedOn(n *tadav1.ApprovedNote) string {
	if n.ApprovedBy == "" {
		return "passed on by the merge of its change, " + day(n.ApprovedAt.AsTime())
	}
	return fmt.Sprintf("approved by %s, %s", oneLine(n.ApprovedBy), day(n.ApprovedAt.AsTime()))
}

func printNote(line func(string, ...any), n *tadav1.ApprovedNote) {
	for _, part := range [][2]string{{"Done", n.Done}, {"Decided, and why", n.Decided}, {"Not checked", n.NotChecked}} {
		line("  %s:\n%s", part[0], indent(indent(revealed(part[1]))))
	}
}

func hideNote(ctx context.Context, args []string) error {
	if err := changeNote(ctx, args, false); err != nil {
		return err
	}
	printLine("Agents that begin or search from now on do not get this note. One that has read it already keeps it.")
	return nil
}

func unhideNote(ctx context.Context, args []string) error {
	if err := changeNote(ctx, args, true); err != nil {
		return err
	}
	printLine("Agents get this note again, once its change is approved or merged, and unless the change was reverted.")
	return nil
}

func changeNote(ctx context.Context, args []string, show bool) error {
	if len(args) != 1 {
		return fmt.Errorf("want the id of one run")
	}
	client, address, option, err := connection()
	if err != nil {
		return err
	}
	_, err = tadav1connect.NewBacklogServiceClient(client, address, option).HideNote(ctx, connect.NewRequest(&tadav1.HideNoteRequest{RunId: args[0], Show: show}))
	return err
}
