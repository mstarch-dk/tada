package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

// answerRun lets a run go on that waits for a person. The version is the one that
// tada show printed, so that nobody answers something that they have not read.
func answerRun(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("tada answer", flag.ContinueOnError)
	flags.SetOutput(stderr)
	comment := flags.String("comment", "", "a `text` for the agent, next to the answers or to the yes")
	if err := flags.Parse(args); err != nil {
		return helped(err)
	}
	if flags.NArg() < 2 {
		return errors.New("want the id of a run and the version that tada show prints, and then <number>=<answer> for each question")
	}
	id := flags.Arg(0)
	version, err := strconv.ParseInt(flags.Arg(1), 10, 32)
	if err != nil {
		return fmt.Errorf("%q is not a version; tada show %s prints it", flags.Arg(1), id)
	}
	answers := map[int32]string{}
	for _, arg := range flags.Args()[2:] {
		number, answer, ok := strings.Cut(arg, "=")
		question, err := strconv.ParseInt(number, 10, 32)
		if !ok || err != nil || strings.TrimSpace(answer) == "" {
			return fmt.Errorf("%q is not an answer: want <number>=<answer>, such as 1=\"Ten items\"", arg)
		}
		if _, twice := answers[int32(question)]; twice {
			return fmt.Errorf("there are two answers to question %d", question)
		}
		answers[int32(question)] = answer
	}
	client, _, err := runs()
	if err != nil {
		return err
	}
	answer, err := client.AnswerRun(ctx, connect.NewRequest(&tadav1.AnswerRunRequest{RunId: id, ItemVersion: int32(version), Answers: answers, Comment: *comment}))
	if err != nil {
		return err
	}
	warnHidden(answer.Msg.HiddenText, "answer")
	say("the run goes on as soon as it has a place; tada follow %s follows it", id)
	if len(answers) > 0 || *comment != "" {
		say("You have steered this run now, so somebody else must approve its change if there is somebody")
	}
	return nil
}

// printWait shows what a person decides about. Everything of the agent is a claim.
func printWait(to io.Writer, id string, wait *tadav1.RunWait) {
	line := func(format string, args ...any) { _, _ = fmt.Fprintf(to, format+"\n", args...) }
	since := wait.Since.AsTime().Local().Format(time.DateTime)
	if wait.Kind == "pause" {
		pause := cmp.Or(wait.Pause, &tadav1.RunPause{})
		line("== %s paused the run at %s, for %s", oneLine(pause.AskedBy), since, oneLine(wait.Item))
		if pause.Reason != "" {
			line("%s", indent(revealed(pause.Reason)))
		}
		line("\nTo let it go on, with a message for the agent if it needs one:\n  tada resume run %s\nTo end the run instead: tada stop run %s <reason>", id, id)
		return
	}
	if wait.Kind == "takeover" {
		pause := cmp.Or(wait.Pause, &tadav1.RunPause{})
		line("== %s has the run since %s, and works on %s", oneLine(pause.AskedBy), since, oneLine(wait.Item))
		if pause.Reason != "" {
			line("%s", indent(revealed(pause.Reason)))
		}
		line("\nTo get its work into your clone, if the run is yours:\n  tada takeover %s\nTo give it back with your commits:\n  tada hand-back %s\nTo let tada go on without them:\n  tada resume run %s\nTo end the run instead: tada stop run %s <reason>", id, id, id, id)
		return
	}
	if wait.Kind == "plan" {
		line("== The run waits since %s for a yes to the plan of its agent, for %s", since, oneLine(wait.Item))
	} else {
		line("== The run waits since %s for answers to its agent, about %s", since, oneLine(wait.Item))
	}
	plan := wait.Plan
	if plan == nil {
		plan = &tadav1.AgentPlan{}
	}
	line("%s", indent(revealed(plan.Summary)))
	list := func(title string, entries []string) {
		if len(entries) == 0 {
			return
		}
		line("\n  %s", title)
		for _, entry := range entries {
			line("  - %s", strings.TrimSpace(indent(indent(revealed(entry)))))
		}
	}
	list("What it would do:", plan.Steps)
	var criteria []string
	for _, c := range plan.Criteria {
		what := fmt.Sprintf("criterion %d: ", c.Criterion)
		if c.Criterion == 0 {
			what = "the item as a whole: "
		}
		var tests []string
		for _, t := range c.Tests {
			tests = append(tests, test(t))
		}
		if len(tests) > 0 {
			what += strings.Join(tests, ", ")
		}
		if c.NotShown != "" {
			what += "no test, because " + c.NotShown
		}
		criteria = append(criteria, what)
	}
	list("How it would show each criterion:", criteria)
	var changed []string
	for _, t := range plan.ChangedTests {
		changed = append(changed, fmt.Sprintf("%s, for criterion %d: %s", test(t), t.Criterion, t.Reason))
	}
	list("Existing tests that it would change:", changed)
	list("What it takes for granted:", plan.Assumptions)
	list("What it would leave out:", plan.NotDone)
	list("Risks:", plan.Risks)

	say := []string{fmt.Sprintf("tada answer %s %d", id, wait.ItemVersion)}
	for _, q := range wait.Questions {
		line("\n  Question %d:\n%s", q.Number, indent(indent(revealed(q.Text))))
		if q.Answer != "" {
			line("  Answer of %s:\n%s", oneLine(q.AnsweredBy), indent(indent(revealed(q.Answer))))
		} else {
			say = append(say, fmt.Sprintf("%d=\"...\"", q.Number))
		}
	}
	what := "To answer:"
	switch {
	case wait.Kind == "plan":
		what = "To say yes, with --comment for a correction:"
	case len(say) == 1:
		what = "All questions have an answer. To let the agent go on with them:"
	}
	line("\n%s\n  %s\nTo end the run instead: tada stop run %s <reason>", what, strings.Join(say, " "), id)
}

func test(t *tadav1.PlannedTest) string {
	if t.Name == "" {
		return t.File
	}
	return t.Name + " in " + t.File
}
