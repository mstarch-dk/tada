package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"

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
	f := flag.NewFlagSet("review", flag.ContinueOnError)
	f.SetOutput(stderr)
	ask := f.Bool("ask", false, "instead, show what a review by tada's reviewer would be: its model, its provider and the highest price")
	yes := f.Bool("yes", false, "with --ask: start it")
	handIn := f.String("hand-in", "", "instead, hand in what your own assistant found, as advice for the approver: a file with JSON, or - for the input. It has tree, summary, findings (severity, title, explanation, file, line) and not_checked")
	if err := f.Parse(args); err != nil {
		return helped(err)
	}
	if args = f.Args(); len(args) != 1 || *yes && !*ask || *ask && *handIn != "" {
		return errors.New("usage: tada review [--ask [--yes] | --hand-in <file>] <run id>")
	}
	if *handIn != "" {
		return handInReview(ctx, args[0], *handIn)
	}
	if *ask {
		return askForReview(ctx, args[0], *yes)
	}
	client, err := changes()
	if err != nil {
		return err
	}
	answer, err := client.GetChange(ctx, connect.NewRequest(&tadav1.GetChangeRequest{RunId: args[0]}))
	if err != nil {
		return err
	}
	printChange(stdout, args[0], answer.Msg)
	return nil
}

// askForReview says what a review round costs at most, and starts it after a yes.
func askForReview(ctx context.Context, run string, yes bool) error {
	client, _, err := runs()
	if err != nil {
		return err
	}
	answer, err := client.PreviewReview(ctx, connect.NewRequest(&tadav1.PreviewReviewRequest{RunId: run}))
	if err != nil {
		return err
	}
	p := answer.Msg
	if p.Problem != "" {
		return fmt.Errorf("no reviewer can look at this change: %s", oneLine(p.Problem))
	}
	say("Review %d of at most %d for this change, by the model %s.", p.Round, p.Rounds, oneLine(p.Model))
	say("Its provider, %s, gets the code. It costs at most %s, and each look of the reviewer at most %s of that.", oneLine(p.Provider), euro(p.MostMicroeuro), euro(p.ReviewMicroeuro))
	say("Findings that block go to the agent, which then works on the change. The result waits for a decision again, and until then this change stays as it is.")
	if !yes {
		say("To start it: tada review --ask --yes %s", run)
		return nil
	}
	started, err := client.AskForReview(ctx, connect.NewRequest(&tadav1.AskForReviewRequest{RunId: run, Tree: p.Tree}))
	if err != nil {
		return err
	}
	say("run %s", started.Msg.RunId)
	say("to follow it: tada follow %s", started.Msg.RunId)
	return nil
}

// handInReview stores what an assistant found in a change, as advice. The file names
// the tree that the assistant looked at, so that it cannot be about another one.
func handInReview(ctx context.Context, run, file string) error {
	from := io.Reader(os.Stdin)
	if file != "-" {
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		from = f
	}
	const most = 1 << 20 // as api
	data, err := io.ReadAll(io.LimitReader(from, most+1))
	if err != nil {
		return err
	}
	if len(data) > most {
		return errors.New("the review is larger than 1 MB")
	}
	r := &tadav1.HandInReviewRequest{}
	if err := protojson.Unmarshal(data, r); err != nil {
		return errors.New("the review does not have the right form: tada review --help has its fields")
	}
	if r.RunId != "" && r.RunId != run {
		return fmt.Errorf("the review is about the run %s", oneLine(r.RunId))
	}
	r.RunId = run
	client, err := changes()
	if err != nil {
		return err
	}
	if _, err := client.HandInReview(ctx, connect.NewRequest(r)); err != nil {
		return err
	}
	say("Handed in, as advice for whoever decides. The change does not count as reviewed.")
	return nil
}

// printHandedIn shows the reviews of assistants, apart from that of tada.
func printHandedIn(line func(string, ...any), all []*tadav1.HandedInReview) {
	for _, r := range all {
		name := "no name given"
		if r.Assistant != "" {
			name = revealed(r.Assistant)
		}
		line("  The assistant of %s (%s), %s:", revealed(r.Person), name, r.HandedInAt.AsTime().Local().Format("2006-01-02 15:04"))
		line("  %s", strings.TrimSpace(indent(revealed(r.Summary))))
		if len(r.Findings) == 0 {
			line("  It names no finding.")
		}
		for _, f := range r.Findings {
			line("  [%s] %s (%s)\n    %s", revealed(f.Severity), revealed(f.Title), revealed(place(f.File, f.Line)), strings.TrimSpace(indent(indent(revealed(f.Explanation)))))
		}
		for _, text := range r.NotChecked {
			line("  It did not check: %s", strings.TrimSpace(indent(indent(revealed(text)))))
		}
	}
}

func place(file string, line int32) string {
	switch {
	case file == "":
		return "the whole change"
	case line > 0:
		return fmt.Sprintf("%s:%d", file, line)
	}
	return file
}

// printChange begins with the effect and ends with the decision. Most of the
// text is from an agent or a repository, so nothing of it reaches the terminal
// without revealed.
func printChange(to io.Writer, run string, c *tadav1.GetChangeResponse) { //nolint:gocognit // one section after the other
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

	if c.Tier != nil {
		printTier(line, section, c)
	}
	if len(c.OpenGates) > 0 {
		section("LOOK HERE FIRST: these gates failed, and an approval accepts that")
		line("  The agent had its last try. The other gates let the change go on.")
		for _, g := range c.Gates {
			if slices.Contains(c.OpenGates, g.Gate) {
				line("  %-15s %s", g.Gate, strings.TrimSpace(indent(revealed(g.Summary))))
				line("  %-15s If you approve: %s", "", accepting(g.Gate))
			}
		}
	}
	if c.Review.GetInSpiteOf() != "" {
		if c.Review.Result == "blocked" {
			section("LOOK HERE FIRST: the reviewer has findings that block, and an approval accepts that")
			line("  The agent had its last try. The reviewer is an agent too, and can be wrong.")
			printFindings(line, c.Review, true)
		} else if c.Review.InSpiteOf == "reviewer:second" {
			section("LOOK HERE FIRST: the second review that the risk tier asks for is missing, and an approval accepts that")
		} else {
			section("LOOK HERE FIRST: no reviewer has looked at this change, and an approval accepts that")
		}
		line("  If you approve: %s", accepting(c.Review.InSpiteOf))
	}
	if files := c.ChangedTests.GetUnread(); len(files) > 0 {
		section("LOOK HERE FIRST: test files of the product that this change alters, and in which tada cannot tell tests apart")
		line("  No gate says whether a test is weaker or gone. Compare them in the difference.")
		for _, f := range files {
			text := fmt.Sprintf("%s %s (%s)", f.How, f.File, f.Language)
			if f.NotRun {
				text += ": NOT RUN AS IT WAS, because the environment does not name it as a test"
			}
			line("  %s", revealed(text))
		}
	}
	if tests := c.ChangedTests.GetTests(); len(tests) > 0 {
		section("LOOK HERE FIRST: tests of the product that this change alters")
		line("  The agent says that a criterion asks for it. Nobody has checked that. If it does not, a fault can hide behind the new test.")
		for _, t := range tests {
			line("  %s", revealed(changedTest(t)))
		}
	}
	if renames := c.ChangedTests.GetRenames(); len(renames) > 0 {
		section("New names in the tests of the product")
		line("  The change renamed these in the product and in its tests. tada compared the tests: apart from those above, if any, only these names replace what was there.")
		for _, r := range renames {
			line("  %s", revealed(fmt.Sprintf("%s is now %s, from %s", r.Old, r.New, r.File)))
		}
	}

	if warned := slices.DeleteFunc(slices.Clone(c.Gates), func(g *tadav1.GateResult) bool {
		return g.Outcome != "warned" || g.Gate == "criteria" && c.Criteria != nil || g.Gate == "test_integrity" && len(c.ChangedTests.GetUnread()) > 0
	}); len(warned) > 0 {
		section("WARNINGS: these gates did not stop the change, and leave it to you")
		for _, g := range warned {
			line("  %-15s %s", g.Gate, strings.TrimSpace(indent(revealed(g.Summary))))
		}
	}

	if c.Review != nil {
		section("The reviewer, an agent that did not make the change. Nobody has checked its words")
		printReview(line, c.Review)
	}
	if len(c.HandedIn) > 0 {
		section("Advice from the assistants of people. It decides nothing, and tada did not check which model wrote it or what it read")
		printHandedIn(line, c.HandedIn)
	}

	section("What was asked for, and the tests that show it")
	printCriteria(line, c.Criteria)

	section("Effect, in the words of the agent. Nobody has checked them")
	if c.Explanation == "" {
		line("The agent gave no explanation and no example. Ask for one, or read the difference with more care.")
	} else {
		line("%s", indent(revealed(c.Explanation)))
	}

	section("Closing note of the agent. Nobody has checked it. Later agents can read it after an approval")
	if n := c.ClosingNote; n == nil {
		line("  THERE IS NONE. The agent did not write down what it decided and what it did not check, and later agents get nothing from this change.")
	} else {
		for _, part := range [][2]string{{"Done", n.Done}, {"Decided, and why", n.Decided}, {"Not checked", n.NotChecked}} {
			line("  %s:\n%s", part[0], indent(indent(revealed(part[1]))))
		}
	}

	section("Difference")
	line("%s", indent(revealed(c.Diff)))

	section("Files")
	unseen := 0
	for i, f := range c.Files {
		if !f.Unseen {
			line("  %-8s %s (%s)", f.Kind, name(f.Path), changed(f))
			continue
		}
		unseen++
		line("  %-8s %s (%s): the difference does NOT show it. To look at it: tada file %s %d <new file>", f.Kind, name(f.Path), changed(f), run, i+1)
	}

	section("New or changed packages")
	if d := c.Dependencies; d == nil {
		line("  No gate looked at them. Look for them in the difference.")
	} else if len(d.Packages) == 0 {
		line("  None.")
	} else {
		for _, p := range d.Packages {
			line("  %s", revealed(dependency(p)))
		}
	}

	section("Gates")
	for _, g := range c.Gates {
		line("  %-15s %s: %s", g.Gate, g.Outcome, strings.TrimSpace(indent(revealed(g.Summary))))
	}
	if levels := c.ChangedTests.GetLevels(); len(levels) > 0 {
		section("How tada compares the tests of this change")
		for _, l := range levels {
			line("  %-15s %s: %s", revealed(l.Language), strings.ReplaceAll(revealed(l.Level), "_", " "), revealed(l.Means))
		}
	}
	if len(c.NotApplied) > 0 {
		section("Gates that did not apply to this change")
		for _, g := range c.NotApplied {
			line("  %-15s %s\n  %-15s It applies if: %s", g.Gate, strings.TrimSpace(indent(revealed(g.Why))), "", strings.TrimSpace(indent(revealed(g.When))))
		}
	}
	if c.RequiredChecks != nil {
		section("Required checks on GitHub that can still fail")
		printRequiredChecks(line, c.RequiredChecks)
	}
	section("Not checked")
	nothing := true
	for _, g := range c.Gates {
		for _, text := range g.NotChecked {
			nothing = false
			line("  %-15s %s", g.Gate, strings.TrimSpace(indent(revealed(text))))
		}
	}
	for _, text := range c.Review.GetNotChecked() {
		nothing = false
		line("  %-15s %s", "reviewer", strings.TrimSpace(indent(revealed(text))))
	}
	if nothing {
		line("  The gates name nothing.")
	}
	line("  No gate judges whether the explanation of the agent is true, or whether this is what was asked for.")

	section("Cost")
	line("  %.4f EUR for the calls of the model", float64(c.CostMicroeuro)/1e6)

	alone := c.WithoutApproval != nil && len(c.WithoutApproval.NeedsPerson) == 0 && c.Decision == nil
	if alone {
		section("This change needs no approval in tada, because of the mode of its run")
	} else {
		section("What an approval does")
	}
	line("  tada opens a pull request on %s for exactly this tree. Whoever can read that repository sees it.", revealed(c.Product))
	line("  It merges nothing: a person does that on GitHub. If the product moves before that, tada brings the pull request up to date.")
	line("  Title: %s", revealed(c.PullRequestTitle))
	line("%s", indent(revealed(c.PullRequestBody)))

	problems(line, c)
	if d := c.Decision; d != nil {
		line("\n%s by %s on %s%s", d.Decision, revealed(d.Login), d.DecidedAt.AsTime().Local().Format("2006-01-02 15:04"), exceptionText(d.Exception))
		if len(d.InSpiteOf) > 0 {
			line("  in spite of what did not pass: %s", revealed(strings.Join(d.InSpiteOf, ", ")))
		}
		if d.Reason != "" {
			line("  %s", revealed(d.Reason))
		}
		if p := c.Promotion; p != nil {
			line("pull request %s: %s", number(p.PullRequestNumber), p.Status)
		} else if d.Decision == "approved" {
			line("no pull request yet; it waits for the changes before it, if there are any")
		}
		if d.Decision == "approved" && !over(c.Promotion) {
			line("\nTo take the approval back:\n  tada reject %s %s \"why\"", run, c.Tree)
		}
		return
	}
	if w := c.WithoutApproval; w != nil && !alone && len(w.NeedsPerson) > 0 {
		line("\nThe mode of the run asks for no approval, but this change needs one:")
		for _, why := range w.NeedsPerson {
			line("  %s", revealed(why))
		}
	}
	if alone {
		if p := c.Promotion; p != nil {
			line("\npull request %s: %s, without an approval in tada", number(p.PullRequestNumber), p.Status)
			if over(p) {
				return
			}
		} else if len(c.Problems) == 0 {
			line("\nno pull request yet; tada opens it by itself, within a minute or two or after a pause")
		}
		if len(c.Problems) == 0 {
			line("\nDecide about it on GitHub. To end it here:")
		} else {
			line("\nTo decide:")
		}
	} else {
		line("\nTo decide:")
	}
	if len(c.Problems) == 0 && !alone {
		var confirm, reason, means string
		if unseen > 0 {
			confirm += fmt.Sprintf(" --unseen %d", unseen)
			means += fmt.Sprintf("\n    With --unseen you confirm that the difference did not show you %d files, and that you take them as they are", unseen)
		}
		if n := c.Criteria.GetToConfirm(); n > 0 {
			confirm += fmt.Sprintf(" --not-shown %d", n)
			means += fmt.Sprintf("\n    With --not-shown you confirm that no test shows %d of the acceptance criteria, and that the change may go on without one", n)
		}
		accepted := slices.Clone(c.OpenGates)
		if review := c.Review.GetInSpiteOf(); review != "" {
			accepted = append(accepted, review)
		}
		if len(accepted) > 0 {
			confirm, reason = confirm+" --in-spite-of "+revealed(strings.Join(accepted, ",")), ` "why"`
			means += fmt.Sprintf("\n    With --in-spite-of you accept that these did not pass. Whoever can read %s sees your reason on the pull request", revealed(c.Product))
		}
		line("  tada approve%s %s %s%s%s", confirm, run, c.Tree, reason, means)
	}
	line("  tada reject %s %s \"why\"", run, c.Tree)
}

// accepting says what an approval in spite of a gate or the reviewer means. The page of the web
// has the same words.
func accepting(gate string) string {
	switch gate {
	case "reviewer:blocked":
		return "the change goes to the product with these findings. Whoever can read it sees that there were some, and not what they say."
	case "reviewer:missing":
		return "only the gates and you have judged the change."
	case "reviewer:second":
		return "one reviewer has looked, and its risk tier asks for two."
	case "unchanged_tests":
		return "tests that were there changed, although the work is a refactoring. A fault can hide behind that."
	case "lint":
		return "the findings of the linters go to the product with the change."
	case "test_integrity":
		return "the change to the tests that were there goes to the product. A fault can hide behind it."
	case "existing_tests":
		return "tests as they were before the change do not pass on it. Something that worked can be broken."
	case "reproduction":
		return "no new test shows that the change repairs what it should. Only you have judged it."
	}
	return "the change goes to the product although it does not meet this rule."
}

// printTier says how much attention the change needs, and why.
func printTier(line func(string, ...any), section func(string), c *tadav1.GetChangeResponse) {
	name := revealed(c.Tier.Tier)
	if name == "docs_test_only" {
		name = "only documentation or tests"
	}
	section("Risk tier: " + name)
	for _, r := range c.Tier.Rules {
		line("  Set by the rule %s: %s", revealed(r.Name), revealed(r.When))
	}
	line("  %s", revealed(c.Tier.Why))
	if c.Tier.AnotherReview {
		line("  This tier asks for two reviews. Reviews of this tree: %d", c.Review.GetDone())
	}
	line("  tada measured this in the change itself. A tier takes no check away.")
}

func printReview(line func(string, ...any), r *tadav1.Review) {
	switch r.Result {
	case "passed":
		line("  It has no finding that blocks.")
	case "blocked":
		line("  It has findings that BLOCK the change.")
	case "not_due":
		line("  NO REVIEWER HAS LOOKED at this change, and by its review policy none had to.")
	default:
		line("  NO REVIEWER HAS LOOKED at this change. That is no pass.")
	}
	printPolicy(line, "  ", r.Policy)
	if r.Advice != "" {
		line("  %s", oneLine(r.Advice))
	}
	if r.Tree != "" {
		line("  It looked at the tree %s", revealed(r.Tree))
	}
	if r.Summary != "" {
		line("  %s", strings.TrimSpace(indent(revealed(r.Summary))))
	}
	printFindings(line, r, false)
	for _, w := range r.Warnings {
		switch text := strings.TrimSpace(indent(indent(revealed(w.Explanation)))); {
		case !w.Answered && r.Result == "not_due":
			line("  Warning of %s: nobody has judged it", w.Gate)
		case !w.Answered:
			line("  Warning of %s: NOT CHECKED, the reviewer gave no answer", w.Gate)
		case w.Acceptable:
			line("  Warning of %s: it finds this right for the change: %s", w.Gate, text)
		default:
			line("  Warning of %s: it finds this NOT RIGHT for the change: %s", w.Gate, text)
		}
	}
}

func printFindings(line func(string, ...any), r *tadav1.Review, onlyBlocking bool) {
	if r.Result == "blocked" && len(r.Findings) == 0 {
		line("  THE FINDINGS ARE NOT STORED.")
	}
	for _, f := range r.Findings {
		if onlyBlocking && !f.Blocks {
			continue
		}
		about, blocks := place(f.File, f.Line), ""
		if f.Blocks {
			blocks = ", BLOCKS"
		}
		line("  [%s%s] %s (%s)\n    %s", revealed(f.Severity), blocks, revealed(f.Title), revealed(about), strings.TrimSpace(indent(indent(revealed(f.Explanation)))))
	}
}

func printCriteria(line func(string, ...any), all *tadav1.Criteria) {
	switch {
	case all == nil:
		line("  No gate looked at the acceptance criteria. Compare the change with the item.")
		return
	case len(all.Criteria) == 0:
		line("  The item has no acceptance criteria. Compare the change with its text.")
	default:
		line("  The agent chose the tests. tada checked that they exist and passed, and not what they prove.")
	}
	for _, c := range all.Criteria {
		state := "shown by"
		if !c.Shown {
			state = "NOT SHOWN: " + c.Why
		}
		line("  %d. %s\n     %s", c.Number, strings.TrimSpace(indent(indent(revealed(c.Text)))), revealed(state))
		for _, t := range c.Tests {
			line("       %s", revealed(criterionTest(t)))
		}
		if c.Said != "" {
			line("     The agent says: %s", strings.TrimSpace(indent(indent(revealed(c.Said)))))
		}
		switch r := c.Review; {
		case r != nil && r.Fits:
			line("     The reviewer, also an agent, finds that the tests fit: %s", strings.TrimSpace(indent(indent(revealed(r.Explanation)))))
		case r != nil:
			line("     The reviewer, also an agent, finds that the tests DO NOT FIT: %s", strings.TrimSpace(indent(indent(revealed(r.Explanation)))))
		case c.Shown:
			line("     No reviewer judged whether the tests fit.")
		}
	}
	if len(all.Unknown) > 0 {
		line("  The plan of the agent names criteria that the item does not have: %s", strings.Trim(fmt.Sprint(all.Unknown), "[]"))
	}
}

func criterionTest(t *tadav1.CriterionTest) string {
	text := t.File + "::" + t.Name + ": " + t.Result
	if t.Why != "" {
		text += ". " + t.Why
	}
	if t.OnMain {
		text += " (the product has this test already)"
	}
	return text
}

func changedTest(t *tadav1.ChangedTest) string {
	text := t.How + " " + t.File
	if t.Name != "" {
		text += "::" + t.Name
	}
	if t.Cause != "" {
		text += ", through " + t.Cause
	}
	return fmt.Sprintf("%s: criterion %d, %q", text, t.Criterion, t.Reason)
}

func dependency(p *tadav1.Dependency) string {
	text := fmt.Sprintf("%s %s %s: ", p.System, p.Name, p.Version)
	if len(p.Before) == 0 {
		text += "NEW"
	} else {
		text += "before " + strings.Join(p.Before, " and ")
	}
	if !p.Direct {
		text += ", needed by another package"
	}
	text += ", licence " + p.Licence
	if p.Published != "" {
		text += ", published " + p.Published
	}
	if len(p.Repairs) > 0 {
		text += ", NEWER THAN THIS REPOSITORY WANTS, let through because only it repairs " + strings.Join(p.Repairs, ", ")
	}
	if len(p.Vulnerabilities) > 0 {
		text += ", KNOWN VULNERABILITIES, as before: " + strings.Join(p.Vulnerabilities, ", ")
	}
	return text
}

// changed says how much of a file changed, and what is unusual about it.
func changed(f *tadav1.ChangedFile) string {
	text := fmt.Sprintf("+%d -%d", f.AddedLines, f.RemovedLines)
	if f.Binary || f.NotShown != "" {
		text = fmt.Sprintf("%s, %d bytes, before %d", revealed(f.Type), f.Size, f.OldSize)
	}
	if f.Program {
		text += ", CAN RUN AS A PROGRAM"
	}
	return text
}

// saveFile writes a file that the difference does not show, so that a person can
// look at it. An agent made it: it gets no right to run, replaces nothing, and
// its name is only a number here, because a name could be a command for a shell.
func saveFile(ctx context.Context, args []string) error {
	client, err := changes()
	if err != nil {
		return err
	}
	change, err := client.GetChange(ctx, connect.NewRequest(&tadav1.GetChangeRequest{RunId: args[0]}))
	if err != nil {
		return err
	}
	files := change.Msg.Files
	number, err := strconv.Atoi(args[1])
	if err != nil || number < 1 || number > len(files) || !files[number-1].Unseen {
		return fmt.Errorf("%q is not the number of a file that the difference does not show; tada review %s has them", args[1], args[0])
	}
	file := files[number-1]
	answer, err := client.GetChangedFile(ctx, connect.NewRequest(&tadav1.GetChangedFileRequest{RunId: args[0], Tree: change.Msg.Tree, Path: file.Path}))
	if err != nil {
		return err
	}
	to, err := os.OpenFile(args[2], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = to.Write(answer.Msg.Content)
	if err := errors.Join(err, to.Close()); err != nil {
		return err
	}
	what := "the new content"
	if answer.Msg.IsDifference {
		what = "the difference"
	}
	say("%s of %s is in %s. An agent made it, and nobody has checked it: do not run it, and open it only with a program that you trust with files of strangers", what, name(file.Path), args[2])
	return nil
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

func approveChange(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("approve", flag.ContinueOnError)
	flags.SetOutput(stderr)
	unseen := flags.Int("unseen", 0, "how many files the difference did not show you; you take them as they are")
	notShown := flags.Int("not-shown", 0, "how many acceptance criteria no test shows; the change may go on without one")
	accepted := flags.String("in-spite-of", "", "what did not pass and you accept, as tada review names it: gates, reviewer:blocked, reviewer:missing or reviewer:second, with a comma between them; needs a reason, which others see on the pull request")
	if err := flags.Parse(args); err != nil {
		return err
	}
	var inSpiteOf []string
	if *accepted != "" {
		inSpiteOf = strings.Split(*accepted, ",")
	}
	if args = flags.Args(); len(args) < 2 || *unseen < 0 || *unseen > math.MaxInt32 || *notShown < 0 || *notShown > math.MaxInt32 {
		return errors.New("usage: tada approve [--unseen <number>] [--not-shown <number>] [--in-spite-of <name,name>] <run id> <tree> [reason]")
	}
	client, err := changes()
	if err != nil {
		return err
	}
	answer, err := client.ApproveChange(ctx, connect.NewRequest(&tadav1.ApproveChangeRequest{
		RunId: args[0], Tree: args[1], Reason: strings.Join(args[2:], " "),
		Unseen: int32(*unseen), NotShown: int32(*notShown), InSpiteOf: inSpiteOf,
	}))
	if err != nil {
		return err
	}
	printf("approved the tree %s%s\n", args[1], exceptionText(answer.Msg.Exception))
	printf("tada opens the pull request within a minute or two, or after a pause (tada status shows it); tada review %s shows its number\n", args[0])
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
	printLine("rejected; the change leaves staging, and a person must look at the work item")
	return nil
}

// over: nothing can be taken back any more. The pull request can still be open,
// with the change of a later run.
func over(p *tadav1.Promotion) bool {
	return slices.Contains([]string{"merged", "closed", "replaced"}, p.GetStatus())
}
