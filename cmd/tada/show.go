package main

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

func showRun(ctx context.Context, args []string) error {
	client, _, err := runs()
	if err != nil {
		return err
	}
	answer, err := client.GetRun(ctx, connect.NewRequest(&tadav1.GetRunRequest{RunId: args[0]}))
	if err != nil {
		return err
	}
	printRun(stdout, args[0], answer.Msg)
	return nil
}

// askedBy names who asked for a review, and with which assistant.
func askedBy(r *tadav1.ReviewRound) string {
	if r.Assistant != "" {
		return r.Person + " (assistant " + r.Assistant + ")"
	}
	return r.Person
}

// printRounds says what reviews somebody asked for, of this change or of the one before.
func printRounds(line func(string, ...any), run *tadav1.GetRunResponse) {
	if r := run.ReviewRound; r != nil {
		of := "a run that is deleted"
		if r.RunId != "" {
			of = "the run " + r.RunId
		}
		line("It is a review of the change of %s, which %s asked for", of, oneLine(askedBy(r)))
	}
	for _, r := range run.ReviewRounds {
		line("%s asked for a review of its change: the run %s, %s", oneLine(askedBy(r)), r.RunId, oneLine(r.Status))
	}
}

// printRun says what became of a run: why it ended, what it cost, and where
// its change, its transcript and the results of its gates are.
func printRun(to io.Writer, id string, run *tadav1.GetRunResponse) {
	line := func(format string, args ...any) { _, _ = fmt.Fprintf(to, format+"\n", args...) }
	ended := run.Status == "succeeded" || run.Status == "failed" || run.Status == "stopped"
	line("%s", oneLine(run.Title))
	line("run %s in %s: %s", id, oneLine(run.Repository), oneLine(run.Status))
	switch {
	case run.Status == "succeeded" && run.StagingCommit != "":
		line("Why it ended: its change went to staging. %s", fate(run))
	case ended:
		line("Why it ended: %s", oneLine(run.EndReason))
	case run.Wait != nil:
		line("It waits for a person, without a limit on time")
	default:
		line("It has not ended. tada follow %s follows it", id)
	}
	if p := run.Pause; p != nil {
		what := "wants it to pause"
		if p.Takeover {
			what = "takes it over"
		}
		line("%s %s%s. It stops as soon as its work is safe; tada resume run %s takes that back", oneLine(p.AskedBy), what, because(p.Reason), id)
	}
	printPolicy(line, "", run.Review)
	printRounds(line, run)
	line("Cost: %s for the calls of the model", euro(run.CostMicroeuro))

	if run.Wait != nil {
		line("")
		printWait(to, id, run.Wait)
	}

	line("\n== Steps")
	var patch, evidence string
	var events int64
	for _, s := range run.Steps {
		text := fmt.Sprintf("  %-12s %-10s %s", fmt.Sprintf("%s %d", oneLine(s.Name), s.Attempt), oneLine(s.Status), euro(s.CostMicroeuro))
		if s.EndReason != "" {
			text += "  " + oneLine(s.EndReason)
		}
		line("%s", text)
		if a := s.Agent; a != nil {
			events += a.Events
			what := fmt.Sprintf("    agent: %d events", a.Events)
			if a.Reason != "" {
				what += ", " + oneLine(a.Reason)
				if a.Detail != "" {
					what += ": " + oneLine(a.Detail)
				}
			}
			line("%s", what)
			if a.Messages > 0 {
				line("    %s", messages(a.Messages, a.UndeliveredMessages))
			}
			if a.CutModelAnswers > 0 {
				line("    answers of the model that were cut off at their limit: %d", a.CutModelAnswers)
			}
			if a.CutToolAnswers > 0 {
				line("    answers of tools that the agent did not get as a whole: %d", a.CutToolAnswers)
			}
			if a.PatchKey != "" {
				patch = a.PatchKey
			}
		}
		for _, g := range s.Gates {
			line("    gate %s: %s for the tree %s: %s", oneLine(g.Gate), oneLine(g.Outcome), oneLine(g.TreeHash), oneLine(g.Summary))
			for _, n := range g.NotChecked {
				line("      not checked: %s", oneLine(n))
			}
			if g.EvidenceKey != "" {
				evidence = g.EvidenceKey
			}
		}
	}
	if len(run.Steps) == 0 {
		line("  none yet")
	}

	if len(run.Interventions) > 0 {
		line("\n== What people did")
		for _, i := range run.Interventions {
			who := oneLine(i.Person)
			if i.Assistant != "" {
				who = oneLine(i.Assistant) + ", the assistant of " + who
			}
			at := "before the first step"
			if i.Step != "" {
				at = "at " + oneLine(i.Step)
			}
			line("  %s  %s by %s, %s%s", i.At.AsTime().Local().Format(time.DateTime), oneLine(i.What), who, at, because(i.Reason))
		}
	}

	line("\n== Where it is")
	switch {
	case run.StagingCommit != "":
		line("  Change: in staging, commit %s with the tree %s, on the branch %s. tada review %s shows it",
			oneLine(run.StagingCommit), oneLine(run.StagingTree), oneLine(run.Branch), id)
	case patch != "":
		line("  Change: not in staging. The last agent left one in object storage: artifacts/%s", oneLine(patch))
		line("          On the server: orchestrator-worker patch %s", id)
	default:
		line("  Change: none. No agent has left one")
	}
	switch {
	case run.TranscriptDeleted:
		line("  Transcript: deleted, because its time was over")
	case events > 0:
		line("  Transcript: %d events of the agents. tada transcript %s shows them, and records that you read them", events, id)
	default:
		line("  Transcript: none. No agent has said anything")
	}
	switch {
	case evidence == "":
		line("  Gate results: none")
	case run.StagingTree != "":
		line("  Gate results: above. Their evidence is in object storage, such as artifacts/%s. tada review %s shows those for the tree in staging", oneLine(evidence), id)
	default:
		line("  Gate results: above. Their evidence is in object storage, such as artifacts/%s", oneLine(evidence))
	}

	switch run.Status {
	case "succeeded":
		if run.StagingCommit == "" {
			line("\nA person decides about each draft: tada item view <number> shows it. tada rework lets an agent change the plan, and its page in the browser has the faults, the changes and the approval")
			break
		}
		line("\nin staging: commit %s, tree %s, for %s", oneLine(run.StagingCommit), oneLine(run.StagingTree), euro(run.CostMicroeuro))
		if run.Change == "undecided" && (run.Mode == "auto" || run.Mode == "plan") {
			line("In the mode %s, tada opens the pull request without an approval, unless something needs a person: tada review %s says so", run.Mode, id)
		} else if run.Change == "undecided" {
			line("An approver decides now: tada review %s", id)
		}
	case "failed", "stopped":
		line("\nThe work item %s has the state %s: a person decides what becomes of it", run.WorkItemId, oneLine(run.WorkItemState))
	}
}

func because(reason string) string {
	if reason == "" {
		return ""
	}
	return ", because: " + oneLine(reason)
}

// fate says what became of the change of a run that succeeded.
func fate(run *tadav1.GetRunResponse) string {
	pull := "the pull request"
	if run.PullRequestNumber != 0 {
		pull = fmt.Sprintf("pull request %d", run.PullRequestNumber)
	}
	why := ""
	if reason := strings.TrimPrefix(run.WithdrawnReason, "rejected: "); reason != "" {
		why = ": " + oneLine(reason)
	}
	who := "A person approved it"
	if run.Mode == "auto" || run.Mode == "plan" {
		// It can still have needed one, which tada review shows.
		who = "Its mode, " + run.Mode + ", asks for no approval"
	}
	switch run.Change {
	case "undecided":
		return "No person has decided about it yet"
	case "approved":
		return "A person approved it. It has no pull request yet"
	case "opening":
		return who + ", and tada opens the pull request"
	case "open":
		return who + ", and " + pull + " is open. A person merges it on GitHub"
	case "merged":
		return "It was merged with " + pull
	case "closed":
		return who + ", but " + pull + " was closed without a merge"
	case "replaced":
		if slices.ContainsFunc(run.ReviewRounds, func(r *tadav1.ReviewRound) bool { return r.Replaced }) {
			return "A review was asked for, and its run has the change now"
		}
		return who + ". A later run answered what was said about " + pull + ", and that one has its change now"
	case "rejected":
		return "A person rejected it" + why
	case "withdrawn":
		return "It was withdrawn" + why
	}
	// Such as a server that is older than this command.
	return "This server does not say what became of it"
}

func messages(all, undelivered int32) string {
	text := fmt.Sprintf("%d messages from people", all)
	if all == 1 {
		text = "1 message from a person"
	}
	switch {
	case undelivered == 0 && all == 1:
		return text + "; it reached the agent"
	case undelivered == 0:
		return text + "; all reached the agent"
	}
	return fmt.Sprintf("%s; %d did not reach the agent", text, undelivered)
}
