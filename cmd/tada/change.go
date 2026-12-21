package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

func changes() (tadav1connect.ChangeServiceClient, error) {
	client, address, option, err := connection()
	if err != nil {
		return nil, err
	}
	return tadav1connect.NewChangeServiceClient(client, address, option), nil
}

// reviewChange shows a change to the person who decides about it.
func reviewChange(ctx context.Context, args []string) error {
	client, err := changes()
	if err != nil {
		return err
	}
	answer, err := client.GetChange(ctx, connect.NewRequest(&tadav1.GetChangeRequest{RunId: args[0]}))
	if err != nil {
		return err
	}
	printChange(os.Stdout, args[0], answer.Msg)
	return nil
}

// printChange begins with the effect and ends with the decision. Most of the
// text is from an agent or a repository, so nothing of it reaches the terminal
// without revealed.
func printChange(to io.Writer, run string, c *tadav1.GetChangeResponse) {
	line := func(format string, args ...any) { _, _ = fmt.Fprintf(to, format+"\n", args...) }
	section := func(title string) { line("\n== %s", title) }
	line("%s", revealed(c.Title))
	line("run %s in %s", run, revealed(c.Repository))
	if c.SourceUrl != "" {
		line("from %s", revealed(c.SourceUrl))
	}
	if c.Tree == "" {
		problems(line, c)
		return
	}

	section("Effect, in the words of the agent. Nobody has checked them")
	if c.Explanation == "" {
		line("The agent gave no explanation and no example. Ask for one, or read the difference with more care.")
	} else {
		line("%s", indent(revealed(c.Explanation)))
	}

	section("Difference")
	line("%s", indent(revealed(c.Diff)))

	section("Files")
	for _, f := range c.Files {
		if f.Binary {
			line("  %-8s %s: the difference does NOT show its content", f.Kind, name(f.Path))
			continue
		}
		line("  %-8s %s (+%d -%d)", f.Kind, name(f.Path), f.AddedLines, f.RemovedLines)
	}

	section("Gates")
	for _, g := range c.Gates {
		line("  %-15s %s: %s", g.Gate, g.Outcome, strings.TrimSpace(indent(revealed(g.Summary))))
	}
	section("Not checked")
	nothing := true
	for _, g := range c.Gates {
		for _, text := range g.NotChecked {
			nothing = false
			line("  %-15s %s", g.Gate, strings.TrimSpace(indent(revealed(text))))
		}
	}
	if nothing {
		line("  The gates name nothing.")
	}
	line("  No gate judges whether the explanation of the agent is true, or whether this is what was asked for.")

	section("Cost")
	line("  %.4f EUR for the calls of the model", float64(c.CostMicroeuro)/1e6)

	section("What an approval does")
	line("  tada opens a pull request on %s for exactly this tree. Whoever can read that repository sees it.", revealed(c.Product))
	line("  It merges nothing: a person does that on GitHub. If the product moves before that, the approval is worth nothing.")
	line("  Title: %s", revealed(c.PullRequestTitle))
	line("%s", indent(revealed(c.PullRequestBody)))

	problems(line, c)
	if d := c.Decision; d != nil {
		line("\n%s by %s on %s%s", d.Decision, revealed(d.Login), d.DecidedAt.AsTime().Local().Format("2006-01-02 15:04"), exceptionText(d.Exception))
		if d.Reason != "" {
			line("  %s", revealed(d.Reason))
		}
		if p := c.Promotion; p != nil {
			line("pull request %s: %s", number(p.PullRequestNumber), p.Status)
		} else if d.Decision == "approved" {
			line("no pull request yet; it waits for the changes before it, if there are any")
		}
		if d.Decision == "approved" && c.Promotion.GetStatus() != "merged" && c.Promotion.GetStatus() != "closed" {
			line("\nTo take the approval back:\n  tada reject %s %s \"why\"", run, c.Tree)
		}
		return
	}
	line("\nTo decide:")
	if len(c.Problems) == 0 {
		line("  tada approve %s %s", run, c.Tree)
	}
	line("  tada reject %s %s \"why\"", run, c.Tree)
}

func problems(line func(string, ...any), c *tadav1.GetChangeResponse) {
	if len(c.Problems) > 0 && c.Promotion.GetStatus() != "merged" {
		line("\n== Cannot be approved")
		for _, problem := range c.Problems {
			line("  %s", revealed(problem))
		}
	}
}

func number(n int32) string {
	if n == 0 {
		return "without a number yet"
	}
	return fmt.Sprint(n)
}

func exceptionText(exception bool) string {
	if exception {
		return ", as an exception: this person also started or steered the run"
	}
	return ""
}

// name keeps the name of a file on one line.
func name(path string) string {
	return strings.NewReplacer("\n", "<U+000A>", "\t", "<U+0009>").Replace(revealed(path))
}

func indent(text string) string {
	return "  " + strings.ReplaceAll(strings.TrimRight(text, "\n"), "\n", "\n  ")
}

// revealed shows the characters that a person would not see, or that would
// control the terminal. An approver must know that they are there.
func revealed(text string) string {
	var b strings.Builder
	for _, c := range text {
		if c != '\n' && c != '\t' && (!unicode.IsGraphic(c) || c == '\u2800' || c != ' ' && unicode.Is(unicode.Zs, c) ||
			unicode.In(c, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector)) {
			fmt.Fprintf(&b, "<U+%04X>", c)
			continue
		}
		b.WriteRune(c)
	}
	return b.String()
}

func approveChange(ctx context.Context, args []string) error {
	client, err := changes()
	if err != nil {
		return err
	}
	answer, err := client.ApproveChange(ctx, connect.NewRequest(&tadav1.ApproveChangeRequest{
		RunId: args[0], Tree: args[1], Reason: strings.Join(args[2:], " "),
	}))
	if err != nil {
		return err
	}
	fmt.Printf("approved the tree %s%s\n", args[1], exceptionText(answer.Msg.Exception))
	fmt.Printf("tada opens the pull request within a minute or two, or after a pause (tada status shows it); tada review %s shows its number\n", args[0])
	return nil
}

func rejectChange(ctx context.Context, args []string) error {
	reason := strings.TrimSpace(strings.Join(args[2:], " "))
	if reason == "" {
		return errors.New("why? A person must be able to go on from the reason")
	}
	client, err := changes()
	if err != nil {
		return err
	}
	if _, err := client.RejectChange(ctx, connect.NewRequest(&tadav1.RejectChangeRequest{RunId: args[0], Tree: args[1], Reason: reason})); err != nil {
		return err
	}
	fmt.Println("rejected; the change leaves staging, and a person must look at the work item")
	return nil
}
