package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

// backlogCommands are those of the shared backlog (ADR-0038). What
// agent-instructions prints says how to work with them.
var backlogCommands = []command{
	{"agent-instructions", "", "how to work with the backlog of a repository, for an assistant such as Claude Code. Begin here", 0, agentInstructions},
	{"item list", "[flags]", "list the open items in the order in which they should be done; --ready shows what can begin, --blocked what waits and for what", ownHelp, listItems},
	{"item search", "[flags] <text>", "find items by any of their texts, also finished and declined ones", ownHelp, searchItems},
	{"item flow", "[flags]", "show the open items in the steps that their dependencies allow, and what waits for a person", ownHelp, showFlow},
	{"item view", "[flags] <number>", "show everything about an item", ownHelp, viewItem},
	{"item history", "[flags] <number>", "show who changed what in an item, and when", ownHelp, showHistory},
	{"item create", "[flags] <title>", "add an item. Nothing starts", ownHelp, createBacklogItem},
	{"item edit", "[flags] <number>...", "change one item, or the same in several", ownHelp, editItems},
	{"item take", "[flags] <number>", "work on an item, so that nobody else begins it", ownHelp, takeItem},
	{"item ask", "[flags] <number> <question>", "ask something about an item", ownHelp, askItem},
	{"item answer", "[flags] <number> <number of the question> <answer>", "answer a question about an item", ownHelp, answerItem},
	{"item comment", "[flags] <number> <text>", "add a remark to an item", ownHelp, commentItem},
	{"item archive", "[flags] <number> <reason>", "decline an item. It stays readable", ownHelp, archiveItem},
	{"item restore", "[flags] <number>...", "make a declined or finished item ready again", ownHelp, stateCommand("item restore", "ready", "declined", "done")},
	{"item promote", "[flags] <number>...", "make a draft ready", ownHelp, stateCommand("item promote", "ready", "draft")},
	{"item demote", "[flags] <number>...", "make an item a draft", ownHelp, stateCommand("item demote", "draft", "ready", "needs_info", "needs_person")},
	{"item mode", "[flags] <plan|manual> <number>...", "let tada wait for a person more often at released items, or at those that it works on: plan, after the plan; manual, also at each question and before the pull request. It counts from the next such point. For fewer stops, a person uses the page of the item", ownHelp, modeOfItems},
	{"item review", "[flags] <high_risk|always> <number>", "let tada's reviewer look at the change of an item more often than now, also while tada works on it. Only a person makes it less often, on the page of the item", ownHelp, reviewOfItem},
	{"item askers", "[flags] <person|assistant|repository> <number>", "say who may ask tada for a review of an item: only a person, or also an assistant. repository takes that back. Not for assistants", ownHelp, askersOfItem},
	{"item rule-wrong", "[flags] <number> <reason>", "say that a rule is wrong which holds an item back as work that tada does not do. Read the item first: it shows what the rules found, and counts until the text changes. It releases nothing. Not for assistants", ownHelp, ruleWrong},
	{"item delete", "--yes [flags] <number>", "remove an item and its history for good; needs the role admin. To drop an item, archive it", ownHelp, deleteItem},
	{"item settings", "[flags]", "show the settings of the backlog, or change them with the role admin", ownHelp, itemSettings},
	{"milestone list", "[flags]", "list the milestones and how far they are", ownHelp, listMilestones},
	{"milestone create", "[flags] <title>", "add a milestone", ownHelp, createMilestone},
	{"milestone edit", "[flags] <key>", "change a milestone, or archive it", ownHelp, editMilestone},
	{"note list", "[flags]", "show the closing notes of agents that other agents get, or got before somebody hid them, with their full text; needs the role approver. Not for assistants", ownHelp, listNotes},
	{"note hide", "<run id>", "hide the closing note of a run from other agents, also before its change is merged; needs the role approver. Not for assistants", 1, hideNote},
	{"note unhide", "<run id>", "let other agents get a closing note again that somebody has hidden; needs the role approver. Not for assistants", 1, unhideNote},
	{"request list", "[flags]", "list the questions that a person answers with yes or no", ownHelp, listRequests},
	{"request raise", "[flags] <question>", "ask a person for a yes or a no, and let items wait for it", ownHelp, raiseRequest},
}

// backlogFlags are those of one command, and what every one of them has.
type backlogFlags struct {
	*flag.FlagSet
	client     tadav1connect.BacklogServiceClient
	repository string
	json       bool
	texts      []**string // that can be - for the standard input
}

func newBacklogFlags(name, usage string) *backlogFlags {
	f := &backlogFlags{FlagSet: flag.NewFlagSet("tada "+name, flag.ContinueOnError)}
	f.SetOutput(stderr)
	f.Usage = func() {
		_, _ = fmt.Fprintf(stderr, "usage: tada %s %s\n\n", name, usage)
		f.PrintDefaults()
	}
	f.StringVar(&f.repository, "repo", os.Getenv("TADA_REPOSITORY"), "the repository as `owner/name`, on staging or on GitHub. Otherwise TADA_REPOSITORY, or the remote origin of this checkout")
	f.BoolVar(&f.json, "json", false, "print JSON with a schemaVersion")
	return f
}

// open reads the arguments and connects. Flags can stand before and after the
// other arguments, of which there must be at least least, and at most most
// unless that is negative.
func (f *backlogFlags) open(args []string, least, most int) ([]string, error) {
	var rest []string
	for {
		if err := f.Parse(args); err != nil {
			return nil, err
		}
		left := f.Args()
		if len(left) == 0 {
			break
		}
		if read := len(args) - len(left); read > 0 && args[read-1] == "--" {
			rest = append(rest, left...)
			break
		}
		rest, args = append(rest, left[0]), left[1:]
	}
	if len(rest) < least || most >= 0 && len(rest) > most {
		f.Usage()
		return nil, fmt.Errorf("%s: %d arguments are not right here. A text with spaces needs quotation marks", f.Name(), len(rest))
	}
	if err := f.readInput(); err != nil {
		return nil, err
	}
	if f.repository == "" {
		if f.repository = originRepository(); f.repository == "" {
			return nil, errors.New("which repository? Use --repo <owner/name>, set TADA_REPOSITORY, or work in a checkout with a remote origin")
		}
	}
	client, address, option, err := connection()
	if err != nil {
		return nil, err
	}
	f.client = tadav1connect.NewBacklogServiceClient(client, address, option)
	return rest, nil
}

// readInput replaces the text - by the standard input.
func (f *backlogFlags) readInput() error {
	used := false
	for _, t := range f.texts {
		if *t == nil || **t != "-" {
			continue
		}
		if used {
			return errors.New("only one text can come from the standard input")
		}
		used = true
		text, err := readText(os.Stdin)
		if err != nil {
			return err
		}
		*t = &text
	}
	return nil
}

// originRepository is owner/name from the address of the remote origin, or
// empty.
func originRepository() string {
	address, err := exec.Command("git", "config", "--get", "remote.origin.url").Output() //nolint:noctx // it only reads a file
	if err != nil {
		return ""
	}
	return repositoryOf(string(address))
}

func repositoryOf(address string) string {
	address = strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(address), "/"), ".git")
	if _, after, ok := strings.Cut(address, "://"); ok {
		address = after
	} else {
		address = strings.Replace(address, ":", "/", 1) // git@github.com:owner/name
	}
	parts := strings.Split(address, "/")
	if len(parts) < 3 || slices.Contains(parts[len(parts)-2:], "") {
		return ""
	}
	return strings.Join(parts[len(parts)-2:], "/")
}

// values is a flag that can be repeated.
type values struct {
	to     *[]string
	commas bool
	first  func() // called for each use
}

func (v values) String() string { return "" }
func (v values) Set(s string) error {
	if v.first != nil {
		v.first()
	}
	if !v.commas {
		*v.to = append(*v.to, s)
		return nil
	}
	for one := range strings.SplitSeq(s, ",") {
		*v.to = append(*v.to, strings.TrimSpace(one))
	}
	return nil
}

// integers is a flag with numbers.
type integers struct{ to *[]int32 }

func (v integers) String() string { return "" }
func (v integers) Set(s string) error {
	for one := range strings.SplitSeq(s, ",") {
		n, err := strconv.ParseInt(strings.TrimSpace(one), 10, 32)
		if err != nil {
			return errors.New("not a number")
		}
		*v.to = append(*v.to, int32(n))
	}
	return nil
}

// text is a flag for a field that stays as it is without the flag.
func (f *backlogFlags) text(to **string, help string, names ...string) {
	f.texts = append(f.texts, to)
	for _, name := range names {
		f.Func(name, help, func(s string) error { *to = &s; return nil })
	}
}

func (f *backlogFlags) list(to *[]string, commas bool, help string, names ...string) {
	for _, name := range names {
		f.Var(values{to: to, commas: commas}, name, help)
	}
}

// changing adds the flags for everything that an item has. A new item has
// nothing to remove or clear.
func (f *backlogFlags) changing(c *tadav1.ItemChange, isNew bool) {
	f.text(&c.Description, "why the item exists, and what is not obvious: Markdown as `text`, or - for the standard input", "description", "d")
	f.text(&c.Type, "one of feature, bug, enhancement, task, chore, docs and spike, as `type`", "type")
	f.text(&c.Priority, "high, medium or low, as `priority`", "priority")
	f.text(&c.DueDate, "a `date` such as 2026-12-31", "due")
	f.text(&c.Milestone, "the `key` or title of a milestone", "milestone", "m")
	f.text(&c.Parent, "the `number` of the item that this one belongs to", "parent", "p")
	f.Func("rank", "the order by hand within a priority as a `number`, the lowest first", func(s string) error {
		rank, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return errors.New("not a number")
		}
		c.Rank = &rank
		return nil
	})
	f.BoolFunc("for-person", "tada must not begin it: only a person can do it. --for-person=false takes that back", func(s string) error {
		yes, err := strconv.ParseBool(s)
		c.ForPerson = &yes
		return err
	})
	f.BoolFunc("public", "everybody may read what is in it: texts, notes, questions and answers. A public repository that works without an approval needs this for each item. Only for a person with the role approver; --public=false takes it back", func(s string) error {
		yes, err := strconv.ParseBool(s)
		c.Public = &yes
		return err
	})

	c.Labels, c.BlockedBy, c.Related, c.DiscoveredFrom = &tadav1.ListChange{}, &tadav1.ListChange{}, &tadav1.ListChange{}, &tadav1.ListChange{}
	c.Assignees, c.References, c.Documentation = &tadav1.ListChange{}, &tadav1.ListChange{}, &tadav1.ListChange{}
	c.Decisions, c.ChangedFiles = &tadav1.ListChange{}, &tadav1.ListChange{}
	for _, l := range []struct {
		name, short, what string
		commas            bool
		change            *tadav1.ListChange
	}{
		{"label", "l", "`labels`", true, c.Labels},
		{"assignee", "a", "`people` who should do it", true, c.Assignees},
		{"blocked-by", "", "`numbers` of the items that must be done first", true, c.BlockedBy},
		{"related", "", "`numbers` of items that have to do with it", true, c.Related},
		{"discovered-from", "", "`numbers` of the items whose work showed the need for it", true, c.DiscoveredFrom},
		{"ref", "", "a reference as an `address` or path", false, c.References},
		{"doc", "", "documentation as an `address` or path", false, c.Documentation},
		{"decision", "", "`decisions` that it follows, such as ADR-0038", true, c.Decisions},
		{"changed-file", "", "the `path` of a file that the work changed", false, c.ChangedFiles},
	} {
		names := []string{l.name}
		if l.short != "" {
			names = append(names, l.short)
		}
		if isNew {
			f.list(&l.change.Add, l.commas, l.what+"; can be repeated", names...)
			continue
		}
		for _, name := range names {
			f.Var(values{to: &l.change.Add, commas: l.commas, first: func() { l.change.Replace = true }}, name, l.what+", instead of all that are there")
		}
		f.list(&l.change.Add, l.commas, "add "+l.what, "add-"+l.name)
		f.list(&l.change.Remove, l.commas, "remove "+l.what, "remove-"+l.name)
		f.BoolVar(&l.change.Replace, "clear-"+l.name, false, "remove all")
	}
	f.Var(integers{&c.WaitFor}, "wait-for", "`numbers` of requests that need a yes first")

	c.Plan, c.Notes, c.FinalSummary = &tadav1.TextChange{}, &tadav1.TextChange{}, &tadav1.TextChange{}
	for _, t := range []struct {
		name, what string
		change     *tadav1.TextChange
	}{
		{"plan", "how it will be done", c.Plan}, {"notes", "what was found and decided on the way", c.Notes},
		{"final-summary", "what was done, how it was checked, and what was not checked", c.FinalSummary},
	} {
		f.text(&t.change.Set, t.what+", as `text`, or - for the standard input. Replaces what is there", t.name)
		if !isNew {
			f.list(&t.change.Append, false, "add a paragraph of `text`", "append-"+t.name)
		}
	}

	c.AcceptanceCriteria, c.DefinitionOfDone = &tadav1.ChecklistChange{}, &tadav1.ChecklistChange{}
	f.list(&c.AcceptanceCriteria.Add, false, "add an acceptance `criterion`: something that can be checked", "ac")
	f.list(&c.DefinitionOfDone.Add, false, "add a `line` to the definition of done", "dod")
	if isNew {
		f.BoolVar(&c.DefinitionOfDone.Replace, "no-dod-defaults", false, "leave out the definition of done of the repository")
	} else {
		f.Var(values{to: &c.AcceptanceCriteria.Set, first: func() { c.AcceptanceCriteria.Replace = true }}, "acceptance-criteria",
			"a `criterion`, instead of all that are there. One with the same text stays met")
		f.BoolVar(&c.AcceptanceCriteria.Replace, "clear-ac", false, "remove all acceptance criteria")
		for name, change := range map[string]*tadav1.ChecklistChange{"ac": c.AcceptanceCriteria, "dod": c.DefinitionOfDone} {
			f.Var(integers{&change.Check}, "check-"+name, "mark `numbers` as met")
			f.Var(integers{&change.Uncheck}, "uncheck-"+name, "mark `numbers` as open")
			f.Var(integers{&change.Remove}, "remove-"+name, "remove `numbers`; the others keep theirs")
		}
	}
	f.list(&c.Comments, false, "add a remark as `text`", "comment")
	f.list(&c.Questions, false, "ask a `question`", "ask")
}

// current asks for the items as they are now, for a write.
func (f *backlogFlags) current(ctx context.Context, numbers []string) (versions []*tadav1.ItemVersion, items []*tadav1.BacklogItem, err error) {
	for _, number := range numbers {
		answer, err := f.client.GetItem(ctx, connect.NewRequest(&tadav1.GetItemRequest{Repository: f.repository, Number: number}))
		if err != nil {
			return nil, nil, err
		}
		item := answer.Msg.Details.Item
		versions, items = append(versions, &tadav1.ItemVersion{Number: item.Number, Version: item.Version}), append(items, item)
	}
	return versions, items, nil
}

func (f *backlogFlags) edit(ctx context.Context, numbers []string, c *tadav1.ItemChange) error {
	versions, _, err := f.current(ctx, numbers)
	if err != nil {
		return err
	}
	return f.editVersions(ctx, versions, c)
}

func (f *backlogFlags) editVersions(ctx context.Context, versions []*tadav1.ItemVersion, c *tadav1.ItemChange) error {
	answer, err := f.client.EditItems(ctx, connect.NewRequest(&tadav1.EditItemsRequest{Repository: f.repository, Items: versions, Change: c}))
	if err != nil {
		return err
	}
	return f.changed(answer.Msg.Items...)
}

// changed says what a write has made.
func (f *backlogFlags) changed(items ...*tadav1.BacklogItem) error {
	if f.json {
		return printJSON("items-changed", &tadav1.EditItemsResponse{Items: items})
	}
	for _, i := range items {
		say("%s", itemLine(i))
	}
	return nil
}

func (f *backlogFlags) filters(r *tadav1.ListItemsRequest) (all *bool) {
	f.list(&r.States, true, "only these `states`: draft, needs_info, ready, in_progress, needs_person, done, declined", "state", "s")
	f.list(&r.Types, true, "only these `types`", "type")
	f.list(&r.Priorities, true, "only these `priorities`", "priority")
	f.list(&r.Labels, true, "only with all these `labels`", "label", "l")
	f.StringVar(&r.Milestone, "milestone", "", "only of this milestone, by `key` or title")
	f.StringVar(&r.Milestone, "m", "", "the same as --milestone")
	f.StringVar(&r.Parent, "parent", "", "only the children of the item with this `number`")
	f.StringVar(&r.Parent, "p", "", "the same as --parent")
	f.StringVar(&r.Assignee, "assignee", "", "only those of a `person`")
	f.StringVar(&r.Assignee, "a", "", "the same as --assignee")
	f.StringVar(&r.TakenBy, "taken-by", "", "only what this `person` works on, also through an assistant; tada for what tada works on")
	f.BoolVar(&r.OnlyMine, "mine", false, "only what you have taken, also through an assistant, or are assigned to")
	f.BoolVar(&r.OnlyReady, "ready", false, "only what can begin")
	f.BoolVar(&r.OnlyBlocked, "blocked", false, "only what waits for another item or a request")
	f.BoolVar(&r.OnlyWithQuestions, "questions", false, "only with an open question")
	f.BoolFunc("for-person", "only what tada must not begin; --for-person=false for the others", func(s string) error {
		yes, err := strconv.ParseBool(s)
		r.ForPerson = &yes
		return err
	})
	f.Func("limit", "at most this `number` of items", func(s string) error {
		n, err := strconv.ParseInt(s, 10, 32)
		if err != nil || n < 1 {
			return errors.New("not a number above 0")
		}
		r.Limit = int32(n)
		return nil
	})
	return f.Bool("all", false, "also what is done or declined")
}

func listItems(ctx context.Context, args []string) error {
	f, r := newBacklogFlags("item list", "[flags]"), &tadav1.ListItemsRequest{}
	all := f.filters(r)
	f.StringVar(&r.Search, "search", "", "only with this `text` in any of their texts")
	if _, err := f.open(args, 0, 0); err != nil {
		return helped(err)
	}
	if len(r.States) == 0 && !*all {
		r.States = []string{"draft", "needs_info", "ready", "in_progress", "needs_person"}
	}
	return f.show(ctx, r)
}

func searchItems(ctx context.Context, args []string) error {
	f, r := newBacklogFlags("item search", "[flags] <text>"), &tadav1.ListItemsRequest{}
	f.filters(r) // --all is what it does anyway
	rest, err := f.open(args, 1, 1)
	if err != nil {
		return helped(err)
	}
	r.Search = rest[0]
	return f.show(ctx, r)
}

func (f *backlogFlags) show(ctx context.Context, r *tadav1.ListItemsRequest) error {
	r.Repository = f.repository
	answer, err := f.client.ListItems(ctx, connect.NewRequest(r))
	if err != nil {
		return err
	}
	if f.json {
		return printJSON("item-list", answer.Msg)
	}
	printItems(stdout, answer.Msg)
	return nil
}

func showFlow(ctx context.Context, args []string) error {
	f, r := newBacklogFlags("item flow", "[flags]"), &tadav1.GetFlowRequest{}
	f.StringVar(&r.Milestone, "milestone", "", "only of this milestone, by `key` or title. Others still hold back its items")
	f.StringVar(&r.Milestone, "m", "", "the same as --milestone")
	if _, err := f.open(args, 0, 0); err != nil {
		return helped(err)
	}
	r.Repository = f.repository
	answer, err := f.client.GetFlow(ctx, connect.NewRequest(r))
	if err != nil {
		return err
	}
	if f.json {
		return printJSON("item-flow", answer.Msg)
	}
	printFlow(stdout, answer.Msg)
	return nil
}

func viewItem(ctx context.Context, args []string) error {
	f := newBacklogFlags("item view", "[flags] <number>")
	rest, err := f.open(args, 1, 1)
	if err != nil {
		return helped(err)
	}
	answer, err := f.client.GetItem(ctx, connect.NewRequest(&tadav1.GetItemRequest{Repository: f.repository, Number: rest[0]}))
	if err != nil {
		return err
	}
	if f.json {
		return printJSON("item", answer.Msg.Details)
	}
	printDetails(stdout, answer.Msg.Details)
	return nil
}

func showHistory(ctx context.Context, args []string) error {
	f := newBacklogFlags("item history", "[flags] <number>")
	rest, err := f.open(args, 1, 1)
	if err != nil {
		return helped(err)
	}
	answer, err := f.client.GetItemHistory(ctx, connect.NewRequest(&tadav1.GetItemHistoryRequest{Repository: f.repository, Number: rest[0]}))
	if err != nil {
		return err
	}
	if f.json {
		return printJSON("item-history", answer.Msg)
	}
	printHistory(stdout, answer.Msg)
	return nil
}

func createBacklogItem(ctx context.Context, args []string) error {
	f, c := newBacklogFlags("item create", "[flags] <title>"), &tadav1.ItemChange{}
	f.changing(c, true)
	draft := f.Bool("draft", false, "not ready to be done yet")
	rest, err := f.open(args, 1, 1)
	if err != nil {
		return helped(err)
	}
	c.Title = &rest[0]
	if *draft {
		c.State = new(string)
		*c.State = "draft"
	}
	answer, err := f.client.CreateItem(ctx, connect.NewRequest(&tadav1.CreateItemRequest{Repository: f.repository, Change: c}))
	if err != nil {
		return err
	}
	return f.changed(answer.Msg.Item)
}

func editItems(ctx context.Context, args []string) error {
	f, c := newBacklogFlags("item edit", "[flags] <number>..."), &tadav1.ItemChange{}
	f.changing(c, false)
	f.text(&c.Title, "a new title, as `text`", "title", "t")
	f.text(&c.State, "draft, needs_info, ready, needs_person, done or declined, as `state`. To work on an item, use tada item take; ready gives it back", "state", "s")
	f.StringVar(&c.DeclineReason, "reason", "", "why it is declined, as `text`")
	f.BoolVar(&c.Force, "force", false, "make it done although criteria are open")
	f.BoolVar(&c.TakeOver, "take-over", false, "change the state although somebody else works on it")
	f.BoolVar(&c.ClearRank, "clear-rank", false, "remove the order by hand")
	f.Var(integers{&c.StopWaitingFor}, "stop-waiting-for", "`numbers` of requests that it no longer needs")
	version := f.Int("version", 0, "the `version` that you have read: refuse the change if somebody changed the item since. For one item")
	rest, err := f.open(args, 1, -1)
	if err != nil {
		return helped(err)
	}
	given := 0
	f.Visit(func(one *flag.Flag) {
		if !slices.Contains([]string{"repo", "json", "version", "force", "take-over", "reason"}, one.Name) {
			given++
		}
	})
	switch {
	case given == 0:
		return errors.New("what should change? tada item edit -h shows the flags")
	case len(rest) > 1 && c.Title != nil:
		return errors.New("several items with the same title could not be told apart")
	case *version != 0 && len(rest) > 1:
		return errors.New("--version is for one item")
	case *version != 0:
		return f.editVersions(ctx, []*tadav1.ItemVersion{{Number: rest[0], Version: int32(*version)}}, c) //nolint:gosec // a wrong one is refused
	}
	return f.edit(ctx, rest, c)
}

func takeItem(ctx context.Context, args []string) error {
	f := newBacklogFlags("item take", "[flags] <number>")
	takeOver := f.Bool("take-over", false, "also if somebody else works on it. Ask them first")
	rest, err := f.open(args, 1, 1)
	if err != nil {
		return helped(err)
	}
	versions, _, err := f.current(ctx, rest)
	if err != nil {
		return err
	}
	answer, err := f.client.TakeItem(ctx, connect.NewRequest(&tadav1.TakeItemRequest{
		Repository: f.repository, Number: rest[0], Version: versions[0].Version, TakeOver: *takeOver,
	}))
	if err != nil {
		return err
	}
	return f.changed(answer.Msg.Item)
}

func askItem(ctx context.Context, args []string) error {
	f := newBacklogFlags("item ask", "[flags] <number> <question>")
	rest, err := f.open(args, 2, 2)
	if err != nil {
		return helped(err)
	}
	return f.edit(ctx, rest[:1], &tadav1.ItemChange{Questions: rest[1:]})
}

func answerItem(ctx context.Context, args []string) error {
	f := newBacklogFlags("item answer", "[flags] <number> <number of the question> <answer>")
	rest, err := f.open(args, 3, 3)
	if err != nil {
		return helped(err)
	}
	question, err := strconv.ParseInt(rest[1], 10, 32)
	if err != nil {
		return fmt.Errorf("%q is not the number of a question; tada item view %s shows them", rest[1], rest[0])
	}
	return f.edit(ctx, rest[:1], &tadav1.ItemChange{Answers: map[int32]string{int32(question): rest[2]}})
}

// modeOfItems changes the mode only towards more stops. The way back is on the
// pages, like the release (ADR-0040).
func modeOfItems(ctx context.Context, args []string) error {
	f := newBacklogFlags("item mode", "[flags] <plan|manual> <number>...")
	rest, err := f.open(args, 2, -1)
	if err != nil {
		return helped(err)
	}
	client, address, option, err := connection()
	if err != nil {
		return err
	}
	req := &tadav1.ChangeModeRequest{Repository: f.repository, Mode: rest[0], OnlyMoreStops: true}
	for _, number := range rest[1:] {
		item, err := f.client.GetItem(ctx, connect.NewRequest(&tadav1.GetItemRequest{Repository: f.repository, Number: number}))
		if err != nil {
			return err
		}
		now := item.Msg.Details.Item
		req.Items = append(req.Items, &tadav1.ItemMode{Number: now.Number, Version: now.Version})
	}
	answer, err := tadav1connect.NewReleaseServiceClient(client, address, option).ChangeMode(ctx, connect.NewRequest(req))
	if err != nil {
		return err
	}
	if f.json {
		return printJSON("items", answer.Msg)
	}
	for _, item := range answer.Msg.Items {
		say("%s has the mode %s now", oneLine(item.Number), oneLine(rest[0]))
	}
	return nil
}

// reviewOfItem changes the review policy only to a stricter one. The way back is on
// the pages, like that of the mode.
func reviewOfItem(ctx context.Context, args []string) error {
	f := newBacklogFlags("item review", "[flags] <high_risk|always> <number>")
	rest, err := f.open(args, 2, 2)
	if err != nil {
		return helped(err)
	}
	client, address, option, err := connection()
	if err != nil {
		return err
	}
	item, err := f.client.GetItem(ctx, connect.NewRequest(&tadav1.GetItemRequest{Repository: f.repository, Number: rest[1]}))
	if err != nil {
		return err
	}
	now := item.Msg.Details.Item
	answer, err := tadav1connect.NewReleaseServiceClient(client, address, option).ChangeReview(ctx, connect.NewRequest(&tadav1.ChangeReviewRequest{
		Repository: f.repository, Number: now.Number, Version: now.Version, Policy: rest[0], OnlyStricter: true,
	}))
	if err != nil {
		return err
	}
	if f.json {
		return printJSON("item", answer.Msg)
	}
	say("%s has the review policy %s now", oneLine(answer.Msg.Item.Number), oneLine(rest[0]))
	return nil
}

// askersOfItem says who may ask for a review of an item.
func askersOfItem(ctx context.Context, args []string) error {
	f := newBacklogFlags("item askers", "[flags] <person|assistant|repository> <number>")
	rest, err := f.open(args, 2, 2)
	if err != nil {
		return helped(err)
	}
	client, address, option, err := connection()
	if err != nil {
		return err
	}
	item, err := f.client.GetItem(ctx, connect.NewRequest(&tadav1.GetItemRequest{Repository: f.repository, Number: rest[1]}))
	if err != nil {
		return err
	}
	now := item.Msg.Details.Item
	answer, err := tadav1connect.NewReleaseServiceClient(client, address, option).ChangeReviewAskers(ctx, connect.NewRequest(&tadav1.ChangeReviewAskersRequest{
		Repository: f.repository, Number: now.Number, Version: now.Version, Askers: rest[0],
	}))
	if err != nil {
		return err
	}
	if f.json {
		return printJSON("item", answer.Msg)
	}
	say("Who may ask for a review of %s: %s", oneLine(answer.Msg.Item.Number), askersText(rest[0]))
	return nil
}

func askersText(askers string) string {
	switch askers {
	case "person":
		return "only a person"
	case "assistant":
		return "also an assistant"
	}
	return "as in the " + oneLine(askers)
}

// askerRules reads <type>=<person|assistant>.
func askerRules(texts []string) (rules []*tadav1.ReviewAskerRule, err error) {
	for _, text := range texts {
		of, askers, ok := strings.Cut(text, "=")
		if !ok {
			return nil, fmt.Errorf("%q: want <type of work>=<person|assistant>", text)
		}
		rules = append(rules, &tadav1.ReviewAskerRule{Type: of, Askers: askers})
	}
	return rules, nil
}

// reviewRules reads <type>=<policy> or label:<label>=<policy>. The last = counts,
// because a label can have one.
func reviewRules(texts []string) (rules []*tadav1.ReviewRule, err error) {
	for _, text := range texts {
		at := strings.LastIndex(text, "=")
		if at < 1 {
			return nil, fmt.Errorf("%q: want <type of work>=<policy> or label:<label>=<policy>", text)
		}
		rule := &tadav1.ReviewRule{Type: text[:at], Policy: text[at+1:]}
		if label, ok := strings.CutPrefix(text[:at], "label:"); ok {
			rule.Type, rule.Label = "", label
		}
		rules = append(rules, rule)
	}
	return rules, nil
}

func commentItem(ctx context.Context, args []string) error {
	f := newBacklogFlags("item comment", "[flags] <number> <text>")
	rest, err := f.open(args, 2, 2)
	if err != nil {
		return helped(err)
	}
	return f.edit(ctx, rest[:1], &tadav1.ItemChange{Comments: rest[1:]})
}

func archiveItem(ctx context.Context, args []string) error {
	f := newBacklogFlags("item archive", "[flags] <number> <reason>")
	takeOver := f.Bool("take-over", false, "although somebody else works on it")
	rest, err := f.open(args, 2, 2)
	if err != nil {
		return helped(err)
	}
	declined := "declined"
	return f.edit(ctx, rest[:1], &tadav1.ItemChange{State: &declined, DeclineReason: rest[1], TakeOver: *takeOver})
}

// stateCommand moves items to a state, but only from those that its name fits.
func stateCommand(name, to string, from ...string) func(context.Context, []string) error {
	return func(ctx context.Context, args []string) error {
		f := newBacklogFlags(name, "[flags] <number>...")
		rest, err := f.open(args, 1, -1)
		if err != nil {
			return helped(err)
		}
		versions, items, err := f.current(ctx, rest)
		if err != nil {
			return err
		}
		for _, i := range items {
			if !slices.Contains(from, i.State) {
				return fmt.Errorf("%s is %s, and %s is for an item that is %s. Nothing was changed", oneLine(i.Number), stateName(i.State), f.Name(), stateName(strings.Join(from, " or ")))
			}
		}
		return f.editVersions(ctx, versions, &tadav1.ItemChange{State: &to})
	}
}

// ruleWrong overrules every rule that holds back an item now.
func ruleWrong(ctx context.Context, args []string) error {
	f := newBacklogFlags("item rule-wrong", "[flags] <number> <reason>")
	rest, err := f.open(args, 2, 2)
	if err != nil {
		return helped(err)
	}
	client, address, option, err := connection()
	if err != nil {
		return err
	}
	releases := tadav1connect.NewReleaseServiceClient(client, address, option)
	preview, err := releases.PreviewRelease(ctx, connect.NewRequest(&tadav1.PreviewReleaseRequest{Repository: f.repository, Numbers: rest[:1]}))
	if err != nil {
		return err
	}
	number := strings.ToUpper(rest[0])
	if len(preview.Msg.Items) != 1 || preview.Msg.Items[0].Details.Item.Number != number {
		return fmt.Errorf("%s is an epic: name one of the items inside it", oneLine(number))
	}
	item := preview.Msg.Items[0]
	request := &tadav1.OverruleRulesRequest{Repository: f.repository, Number: number, Version: item.Details.Item.Version, Reason: rest[1]}
	for _, r := range item.RefusedWork {
		if !r.Overruled {
			say("%s found %q: %s", oneLine(r.Rule), oneLine(r.Found), oneLine(r.Message))
			request.Rules = append(request.Rules, r.Rule)
		}
	}
	if len(request.Rules) == 0 {
		return fmt.Errorf("no rule holds back %s", oneLine(number))
	}
	answer, err := releases.OverruleRules(ctx, connect.NewRequest(request))
	if err != nil {
		return err
	}
	if !f.json {
		say("You said that this is wrong for %s. A change of its text ends that, and the gate on the changed files still looks.", oneLine(number))
	}
	return f.changed(answer.Msg.Item)
}

func deleteItem(ctx context.Context, args []string) error {
	f := newBacklogFlags("item delete", "--yes [flags] <number>")
	yes := f.Bool("yes", false, "needed, because nothing brings the item back")
	rest, err := f.open(args, 1, 1)
	if err != nil {
		return helped(err)
	}
	versions, items, err := f.current(ctx, rest)
	if err != nil {
		return err
	}
	if !*yes {
		return fmt.Errorf("this removes %s %q and its history for good. Do it with --yes, or keep it readable with tada item archive", oneLine(items[0].Number), oneLine(items[0].Title))
	}
	if _, err := f.client.DeleteItem(ctx, connect.NewRequest(&tadav1.DeleteItemRequest{Repository: f.repository, Number: rest[0], Version: versions[0].Version})); err != nil {
		return err
	}
	say("%s is deleted. Its number stays used", oneLine(items[0].Number))
	return nil
}

func itemSettings(ctx context.Context, args []string) error {
	f := newBacklogFlags("item settings", "[flags]")
	var prefix *string
	var defaults []string
	f.text(&prefix, "what new numbers begin with, as `letters`. Items that exist keep theirs", "prefix")
	f.list(&defaults, false, "a `line` of the definition of done that new items get, instead of all that are there", "dod-default")
	mode := f.String("default-mode", "", "where tada waits for a person if nobody says it at the release or the start: auto, plan or manual")
	review := f.String("review", "", "when the reviewer of tada looks at a change that no rule is for: never, high_risk or always")
	var rules []string
	f.list(&rules, false, "a `rule` for the review, instead of all that are there: <type of work>=<policy> or label:<label>=<policy>. The strictest that matches counts", "review-rule")
	askers := f.String("review-askers", "", "who may ask for a review here: person, assistant (also an assistant), or installation, which takes the choice back")
	var askersOf []string
	f.list(&askersOf, false, "a `rule` for who may ask for a review, instead of all that are there: <type of work>=<person|assistant>", "review-asker-rule")
	clearAskers := f.Bool("clear-review-asker-rules", false, "no rules for who may ask for a review")
	clearRules := f.Bool("clear-review-rules", false, "no rules for the review")
	clearDefaults := f.Bool("clear-dod-defaults", false, "new items get no definition of done")
	if _, err := f.open(args, 0, 0); err != nil {
		return helped(err)
	}
	read := func() (*tadav1.GetBacklogSettingsResponse, error) {
		answer, err := f.client.GetBacklogSettings(ctx, connect.NewRequest(&tadav1.GetBacklogSettingsRequest{Repository: f.repository}))
		if err != nil {
			return nil, err
		}
		return answer.Msg, nil
	}
	now, err := read()
	if err != nil {
		return err
	}
	if prefix != nil || defaults != nil || *clearDefaults || *mode != "" || *review != "" || rules != nil || *clearRules || *askers != "" || askersOf != nil || *clearAskers {
		now.Settings.ReviewAskers = cmp.Or(*askers, now.Settings.ReviewAskers)
		if askersOf != nil || *clearAskers {
			if now.Settings.ReviewAskerRules, err = askerRules(askersOf); err != nil {
				return err
			}
		}
		now.Settings.ReviewPolicy = cmp.Or(*review, now.Settings.ReviewPolicy)
		if rules != nil || *clearRules {
			if now.Settings.ReviewRules, err = reviewRules(rules); err != nil {
				return err
			}
		}
		now.Settings.DefaultMode = cmp.Or(*mode, now.Settings.DefaultMode)
		if prefix != nil {
			now.Settings.Prefix = *prefix
		}
		if defaults != nil || *clearDefaults {
			now.Settings.DoneDefaults = defaults
		}
		if _, err := f.client.ChangeBacklogSettings(ctx, connect.NewRequest(&tadav1.ChangeBacklogSettingsRequest{Repository: f.repository, Settings: now.Settings})); err != nil {
			return err
		}
		if now, err = read(); err != nil {
			return err
		}
	}
	if f.json {
		return printJSON("backlog-settings", now)
	}
	say("New numbers begin with %s", oneLine(now.Settings.Prefix))
	say("Mode if nobody chooses one: %s", oneLine(now.Settings.DefaultMode))
	say("Review of a change that no rule is for: %s", oneLine(now.Settings.ReviewPolicy))
	for _, r := range now.Settings.ReviewRules {
		of := "the label " + r.Label
		if r.Type != "" {
			of = r.Type
		}
		say("  - for %s: %s", oneLine(of), oneLine(r.Policy))
	}
	if now.Settings.ReviewAskers == "" {
		say("Who may ask for a review: %s, as in the installation", askersText(now.Settings.InstallationReviewAskers))
	} else {
		say("Who may ask for a review: %s", askersText(now.Settings.ReviewAskers))
	}
	for _, r := range now.Settings.ReviewAskerRules {
		say("  - for %s: %s", oneLine(r.Type), askersText(r.Askers))
	}
	say("Definition of done of new items:")
	for _, line := range now.Settings.DoneDefaults {
		say("  - %s", oneLine(line))
	}
	if len(now.Settings.DoneDefaults) == 0 {
		say("  none")
	}
	return nil
}

func listMilestones(ctx context.Context, args []string) error {
	f := newBacklogFlags("milestone list", "[flags]")
	if _, err := f.open(args, 0, 0); err != nil {
		return helped(err)
	}
	answer, err := f.client.ListMilestones(ctx, connect.NewRequest(&tadav1.ListMilestonesRequest{Repository: f.repository}))
	if err != nil {
		return err
	}
	if f.json {
		return printJSON("milestone-list", answer.Msg)
	}
	printMilestones(stdout, answer.Msg.Milestones)
	return nil
}

func (f *backlogFlags) milestone(c *tadav1.MilestoneChange) {
	f.text(&c.Description, "Markdown as `text`, or - for the standard input", "description", "d")
	f.text(&c.DueDate, "a `date` such as 2026-12-31", "due")
}

func createMilestone(ctx context.Context, args []string) error {
	f, c := newBacklogFlags("milestone create", "[flags] <title>"), &tadav1.MilestoneChange{}
	f.milestone(c)
	rest, err := f.open(args, 1, 1)
	if err != nil {
		return helped(err)
	}
	c.Title = &rest[0]
	answer, err := f.client.CreateMilestone(ctx, connect.NewRequest(&tadav1.CreateMilestoneRequest{Repository: f.repository, Change: c}))
	if err != nil {
		return err
	}
	if f.json {
		return printJSON("milestone-created", answer.Msg)
	}
	say("%s", oneLine(answer.Msg.Key))
	return nil
}

func editMilestone(ctx context.Context, args []string) error {
	f, c := newBacklogFlags("milestone edit", "[flags] <key>"), &tadav1.MilestoneChange{}
	f.milestone(c)
	f.text(&c.Title, "a new title, as `text`", "title", "t")
	f.BoolFunc("archive", "hide it; its items keep it. --archive=false brings it back", func(s string) error {
		yes, err := strconv.ParseBool(s)
		c.Archived = &yes
		return err
	})
	rest, err := f.open(args, 1, 1)
	if err != nil {
		return helped(err)
	}
	all, err := f.client.ListMilestones(ctx, connect.NewRequest(&tadav1.ListMilestonesRequest{Repository: f.repository}))
	if err != nil {
		return err
	}
	i := slices.IndexFunc(all.Msg.Milestones, func(m *tadav1.Milestone) bool { return m.Key == rest[0] })
	if i < 0 {
		return fmt.Errorf("there is no milestone %q; tada milestone list shows them", rest[0])
	}
	if _, err := f.client.EditMilestone(ctx, connect.NewRequest(&tadav1.EditMilestoneRequest{
		Repository: f.repository, Key: rest[0], Version: all.Msg.Milestones[i].Version, Change: c,
	})); err != nil {
		return err
	}
	say("%s is changed", oneLine(rest[0]))
	return nil
}

func listRequests(ctx context.Context, args []string) error {
	f, r := newBacklogFlags("request list", "[flags]"), &tadav1.ListRequestsRequest{}
	f.BoolVar(&r.OnlyOpen, "open", false, "only those that need an answer")
	if _, err := f.open(args, 0, 0); err != nil {
		return helped(err)
	}
	r.Repository = f.repository
	answer, err := f.client.ListRequests(ctx, connect.NewRequest(r))
	if err != nil {
		return err
	}
	if f.json {
		return printJSON("request-list", answer.Msg)
	}
	printRequests(stdout, answer.Msg.Requests)
	return nil
}

func raiseRequest(ctx context.Context, args []string) error {
	f, r := newBacklogFlags("request raise", "[flags] <question>"), &tadav1.RaiseRequestRequest{}
	f.StringVar(&r.Reason, "reason", "", "why it is needed, as `text`; required")
	f.StringVar(&r.Item, "item", "", "a yes counts only for the item with this `number`, and not for the whole repository")
	f.list(&r.Waiting, true, "`numbers` of the items that wait for the yes", "waiting")
	f.BoolVar(&r.NotWidening, "widens-nothing", false, "a yes gives tada and its agents no new right, so an operator can answer")
	rest, err := f.open(args, 1, 1)
	if err != nil {
		return helped(err)
	}
	r.Repository, r.Question = f.repository, rest[0]
	answer, err := f.client.RaiseRequest(ctx, connect.NewRequest(r))
	if err != nil {
		return err
	}
	if f.json {
		return printJSON("request-raised", answer.Msg)
	}
	say("request %d; tada request list shows its answer", answer.Msg.Number)
	return nil
}
