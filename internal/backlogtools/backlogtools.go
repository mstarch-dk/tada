// Package backlogtools is the MCP server with which the agents of a run search
// and read the backlog of their repository, ask a person, propose other work,
// leave a closing note, and store and change the plan of a specification
// (ADR-0038). Only agentgateway and mcp-gateway talk to it.
// What an agent may see and write is decided in internal/backlog.
package backlogtools

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"tada/internal/backlog"
	"tada/internal/untrusted"
)

// The headers of internal/mcpgateway, whose tests use this server and so cannot
// be imported here.
const (
	headerRun        = "X-Tada-Run"
	headerStep       = "X-Tada-Step"
	headerRepository = "X-Tada-Repository"
)

// maxRequest is more than mcp-gateway can be set to let through: 8 MiB for a
// message. How long the arguments may be is decided there.
const maxRequest = 9 << 20

// Backlog is what the tools need of it.
type Backlog interface {
	SearchAsAgent(ctx context.Context, a backlog.Actor, repository uuid.UUID, query string) ([]backlog.Found, int, error)
	ReadAsAgent(ctx context.Context, a backlog.Actor, repository uuid.UUID, number string) (backlog.ForAgent, error)
	AskAsAgent(ctx context.Context, a backlog.Actor, repository uuid.UUID, question, reason string) (backlog.Decision, error)
	ProposeAsAgent(ctx context.Context, a backlog.Actor, repository uuid.UUID, c backlog.Change) (backlog.Proposal, error)
	NoteAsAgent(ctx context.Context, a backlog.Actor, repository uuid.UUID, note backlog.ClosingNote) error
	PlanAsAgent(ctx context.Context, a backlog.Actor, repository uuid.UUID, plan backlog.Plan) (backlog.Planned, error)
	ShowPlan(ctx context.Context, a backlog.Actor, repository uuid.UUID, number string) (string, error)
	AddToPlan(ctx context.Context, a backlog.Actor, repository uuid.UUID, s backlog.Step) (backlog.Changed, error)
	ChangeInPlan(ctx context.Context, a backlog.Actor, repository uuid.UUID, number string, version int32, s backlog.Step) (backlog.Changed, error)
	RemoveFromPlan(ctx context.Context, a backlog.Actor, repository uuid.UUID, number string, version int32, reason string) (backlog.Changed, error)
	ChangePlan(ctx context.Context, a backlog.Actor, repository uuid.UUID, version int32, s backlog.About) (backlog.Changed, error)
}

// Server answers MCP over HTTP, without sessions.
type Server struct {
	Backlog Backlog
	// KeyFile has the key that agentgateway and mcp-gateway show. It is read for
	// each request, so that it can be changed without a restart.
	KeyFile string
}

// The definitions of the tools. A person approves exactly this text, so every
// change of it needs a new approval in each installation (internal/mcpgateway).
var tools = []any{
	describe("search", "Search the backlog",
		"Search the backlog of this repository: work that was released to tada or is finished. Returns the number, state and title of at most 20 items that contain every word of the query. Use it to find out whether something was decided or done before.",
		"query", "Words to look for. Leave it empty for the items that changed last."),
	describe("read", "Read an item of the backlog",
		"Read one item of the backlog of this repository: its description, acceptance criteria, links and result. "+inParts,
		"number", "The number of the item, such as MR-12."),
	writes("ask", "Ask a person",
		"Ask a person of tada for a decision or a permission without which the work cannot be finished. If somebody has answered the same question before, you get the answer. Otherwise your work ends at once and nothing of it is kept: tada begins the item again after a yes, and then tells you the answer. So ask as soon as you know it, and never for what you can decide yourself.",
		[][2]string{
			{"question", "One question that a yes or a no answers. It must be clear to somebody who sees only this sentence and the item."},
			{"reason", "Why the work cannot go on without the answer, in plain words."},
		}, nil),
	writes("propose", "Propose other work",
		"Propose an item for the backlog of this repository, for work that you noticed and that does not belong to yours. It becomes a draft with a link to your item, and a person decides about it: nothing starts by itself. At most five for all of your work on this item. The same title again changes nothing.",
		[][2]string{
			{"title", "What should be different afterwards, in one line."},
			{"description", "What you saw and where, why it matters and for whom, in plain words. Somebody who does not know your work must understand it."},
		}, map[string]any{"type": map[string]any{
			"type": "string", "enum": []string{"feature", "bug", "enhancement", "task", "chore", "docs", "spike"}, "description": "The kind of work. Leave it out if you are not sure.",
		}}),
	writes("note", "Leave a closing note",
		"Leave the closing note of your work, as the last thing that you do. The person who decides about your change sees it, and after a yes, agents who work on this repository later read it. Another call replaces the note. Each part has at most 4000 characters. Write what is true, also if it is not good.",
		[][2]string{
			{"done", "What you did, and how it works now."},
			{"decided", "What you decided and why, with what you did not choose. Say so if there was nothing to decide."},
			{"not_checked", "What you did not check, or are not sure of. Say so if there is nothing."},
		}, nil),
	writes("plan", "Store the plan of a specification",
		"Store the whole plan of a specification: an epic with its items, in the order of the work. Only a run that plans can use it. Everything becomes a draft, and a person decides about each: nothing starts. A plan is stored also when it is incomplete. You get a list of its faults, which the person sees too. Send the whole plan again to correct it: the new version replaces the old one.",
		[][2]string{
			{"title", "The epic in one line: what people can do when all of it is done."},
			{"summary", "The epic for a person who decides about it: the goal, how you cut the work and why, what you assumed, and what is still open. At most 4000 characters."},
		}, map[string]any{
			"items": objects("All items that the solution needs. More than 20 are hard to review together, but do not leave out work to stay below that. At most 100 can be stored.",
				with(ofItem, map[string]any{"waits_for": numbered("integer", "The items that must be done first, by their place in this list. The first item is 1. Empty if there is none.")})),
			"not_covered": notCovered,
		}, "items", "not_covered"),
	describe("plan_show", "Show the plan",
		"Show the plan that you work on, as it is now: its faults, its items in their order with their versions, and what it does not cover. Or show one item of it with its texts. "+inParts,
		"number", "The number of an item of the plan, such as MR-12. Leave it empty for the whole plan."),
	writes("plan_add", "Add an item to the plan",
		"Add one item to the plan that you work on. It becomes a draft, and nothing starts. You get its number and the faults that the plan has now. A plan can have 100 items, with those that were removed. A long plan does not fit into one call of the tool plan: store its first items with that one, and add the others with this one.",
		nil, with(ofItem, map[string]any{"waits_for": waitsFor, "after": after}), "title", "description", "work", "lines", "criteria", "waits_for", "covers"),
	writes("plan_change", "Change an item of the plan",
		"Change one item of the plan that you work on, or move it to another place in the order. Send only what is different: what you leave out stays, and a list replaces the whole list. Only drafts of this plan can be changed.",
		[][2]string{numberOf}, with(ofItem, map[string]any{"waits_for": waitsFor, "after": after, "version": version}), "version"),
	writes("plan_remove", "Remove an item from the plan",
		"Take one item out of the plan that you work on. It is declined with your reason and stays in the history. Items that waited for it wait for what it waited for, and the answer names them.",
		[][2]string{numberOf, {"reason", "Why the plan does not need it, for the person who reads the plan. At most 2000 characters."}}, map[string]any{"version": version}, "version"),
	writes("plan_about", "Change the plan as a whole",
		"Change the title or the summary of the plan that you work on, or the list of what it does not cover. What you leave out stays.",
		nil, map[string]any{
			"version": version, "title": text("The epic in one line: what people can do when all of it is done."),
			"summary":     text("The whole new summary for a person who decides about the plan: the goal, how the work is cut and why, what was assumed, and what is still open. At most 4000 characters."),
			"not_covered": notCovered,
		}, "version"),
}

// What the tools for plans have in common.
var (
	ofItem = map[string]any{
		"title":       text("What is different afterwards, in one line."),
		"description": text("Why it is needed and what it has to do, for somebody who sees only this item. Name the parts of the code that it is about."),
		"work": map[string]any{"type": "string", "enum": backlog.Works(), "description": "The type of the work. tada does the first five, a person does the others. " +
			"If an item needs work of two types, cut it into two."},
		"lines":    map[string]any{"type": "integer", "description": "How many lines will change, without tests: at most 400. 0 only for work of a person that changes no file."},
		"criteria": numbered("string", "How somebody sees that it is done: 1 to 10, one thing each, and for the work of tada something that a test can show."),
		"covers":   numbered("integer", "The numbers of the parts of the specification that this item does."),
	}
	notCovered = objects("Every part of the specification that no item covers, also if it needs no work. Empty if there is none.", map[string]any{
		"part":   map[string]any{"type": "integer", "description": "The number of the part."},
		"reason": text("Why no item covers it."),
	})
	waitsFor = numbered("string", "The numbers of the items of this plan that must be done first, such as MR-12. Empty if there is none. Waits must not go in a circle.")
	after    = text("Its place in the order: the number of the item that comes right before it, or first. Without it, a new item is the last one and another one stays where it is.")
	numberOf = [2]string{"number", "The number of the item, such as MR-12."}
	version  = map[string]any{"type": "integer", "description": "The version that you have read, from plan_show or the text of your task. It changes only when a person changes something. If it is an old one, nothing is changed and you get the newest."}
)

func with(one, more map[string]any) map[string]any {
	all := maps.Clone(one)
	maps.Copy(all, more)
	return all
}

func text(about string) map[string]any { return map[string]any{"type": "string", "description": about} }

func numbered(kind, about string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": kind}, "description": about}
}

// objects is a list of objects that have all of these properties.
func objects(about string, properties map[string]any) map[string]any {
	return map[string]any{"type": "array", "description": about, "items": map[string]any{
		"type": "object", "additionalProperties": false, "required": slices.Sorted(maps.Keys(properties)), "properties": properties,
	}}
}

// writes describes a tool that adds something. All texts are needed, and more is
// what can be left out, unless its name is in needed.
func writes(name, title, description string, texts [][2]string, more map[string]any, needed ...string) map[string]any {
	properties, required := map[string]any{}, slices.Clone(needed)
	for _, t := range texts {
		properties[t[0]] = map[string]any{"type": "string", "description": t[1]}
		required = append(required, t[0])
	}
	maps.Copy(properties, more)
	return map[string]any{
		"name": name, "title": title, "description": description,
		"inputSchema": map[string]any{"type": "object", "additionalProperties": false, "required": required, "properties": properties},
		"annotations": map[string]any{"readOnlyHint": false, "destructiveHint": false, "openWorldHint": false},
	}
}

// Only for a tool that shows something which nobody can make shorter by asking
// for less.
const inParts = "A long answer comes in parts, and its first line says how many there are."

func describe(name, title, description, argument, about string) map[string]any {
	schema := map[string]any{
		"type": "object", "additionalProperties": false,
		"properties": map[string]any{argument: map[string]any{"type": "string", "description": about}},
	}
	if name != "search" {
		schema["properties"].(map[string]any)["part"] = map[string]any{"type": "integer", "description": "Which part of a long answer. Leave it out for the first one."}
	}
	if name == "read" {
		schema["required"] = []string{argument}
	}
	return map[string]any{
		"name": name, "title": title, "description": description, "inputSchema": schema,
		"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "openWorldHint": false},
	}
}

type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"params"`
}

// ServeHTTP implements http.Handler for the address /mcp.
func (s Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r) {
		http.Error(w, "this server is only for agentgateway", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed) // there is no stream of messages to listen to
		return
	}
	var m message
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequest))
	if err == nil {
		err = json.Unmarshal(data, &m)
	}
	if err != nil {
		http.Error(w, "this is not a message of MCP", http.StatusBadRequest)
		return
	}
	if len(m.ID) == 0 {
		w.WriteHeader(http.StatusAccepted) // a notification
		return
	}
	answer := map[string]any{"jsonrpc": "2.0", "id": m.ID}
	switch m.Method {
	case "initialize":
		answer["result"] = map[string]any{
			"protocolVersion": "2025-06-18", "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]string{"name": "backlog", "version": "1"},
		}
	case "ping":
		answer["result"] = map[string]any{}
	case "tools/list": // mcp-gateway asks this too, for no run
		answer["result"] = map[string]any{"tools": tools}
	case "tools/call":
		text, err := s.call(r, m.Params.Name, m.Params.Arguments)
		result := map[string]any{}
		if err != nil {
			text, result["isError"] = explain(err), true
		}
		result["content"] = []any{map[string]string{"type": "text", "text": text}}
		answer["result"] = result
	default:
		answer["error"] = map[string]any{"code": -32601, "message": "there is no such method"}
	}
	w.Header().Set("Content-Type", "application/json")
	e := json.NewEncoder(w)
	e.SetEscapeHTML(false) // it would count against the limit of mcp-gateway
	if err := e.Encode(answer); err != nil {
		log.Printf("answer %s: %v", m.Method, err)
	}
}

func (s Server) authorized(r *http.Request) bool {
	data, err := os.ReadFile(s.KeyFile)
	key := strings.TrimSpace(string(data))
	if err != nil || key == "" {
		log.Printf("the key of this server cannot be read: %v", err)
		return false
	}
	want, got := sha256.Sum256([]byte("Bearer "+key)), sha256.Sum256([]byte(r.Header.Get("Authorization")))
	return subtle.ConstantTimeCompare(want[:], got[:]) == 1
}

// errMistake is one that the agent can read and correct.
var errMistake = errors.New("")

// explain says what went wrong. Problems of the server stay in its log.
func explain(err error) string {
	for _, known := range []error{errMistake, backlog.ErrNotFound, backlog.ErrInvalid, backlog.ErrForbidden, backlog.ErrRefused} {
		if errors.Is(err, known) {
			return err.Error()
		}
	}
	log.Printf("a tool failed: %v", err)
	return "The backlog cannot be read at the moment."
}

func (s Server) call(r *http.Request, tool string, arguments json.RawMessage) (string, error) {
	// agentgateway sets both from the checked token and removes what an agent
	// sent. Nothing in the arguments can choose them.
	run, err := uuid.Parse(r.Header.Get(headerRun))
	if err != nil {
		return "", fmt.Errorf("the header of the run: %w", err)
	}
	repository, err := uuid.Parse(r.Header.Get(headerRepository))
	if err != nil {
		return "", fmt.Errorf("the header of the repository: %w", err)
	}
	var given struct {
		Query, Number, Question, Reason string
		Title, Description, Type        string
		Done, Decided                   string
		NotChecked                      string `json:"not_checked"`
		Part                            int
	}
	if len(arguments) > 0 {
		if err := json.Unmarshal(arguments, &given); err != nil {
			return "", fmt.Errorf("the arguments do not have the form that the description of the tool gives%w", errMistake)
		}
	}
	switch tool {
	case "search":
		found, total, err := s.Backlog.SearchAsAgent(r.Context(), backlog.Run(run), repository, given.Query)
		if err != nil {
			return "", err
		}
		return list(found, total), nil
	case "read":
		item, err := s.Backlog.ReadAsAgent(r.Context(), backlog.Run(run), repository, given.Number)
		if err != nil {
			return "", err
		}
		return part(show(item), given.Part)
	case "ask":
		d, err := s.Backlog.AskAsAgent(r.Context(), backlog.Run(run), repository, given.Question, given.Reason)
		if err != nil {
			return "", err
		}
		if d.Answer != "" {
			return fmt.Sprintf("A person has decided about this already, in request %d. The answer is %s: %s", d.Request, d.Answer, d.Reason), nil
		}
		return fmt.Sprintf("A person has to answer request %d. tada ends your work now. Do nothing else.", d.Request), nil
	case "propose":
		p, err := s.Backlog.ProposeAsAgent(r.Context(), backlog.Run(run), repository, backlog.Change{Title: &given.Title, Body: &given.Description, Type: &given.Type})
		if err != nil {
			return "", err
		}
		if p.Known {
			return fmt.Sprintf("This was proposed already, as %s. Nothing was changed.", p.Number), nil
		}
		return fmt.Sprintf("%s is a draft now, and a person decides about it. You can propose %d more.", p.Number, p.Left), nil
	case "note":
		// The step too comes only from agentgateway.
		step, err := uuid.Parse(r.Header.Get(headerStep))
		if err != nil {
			return "", fmt.Errorf("the header of the step: %w", err)
		}
		if err := s.Backlog.NoteAsAgent(r.Context(), backlog.Run(run), repository, backlog.ClosingNote{Step: step, Done: given.Done, Decided: given.Decided, NotChecked: given.NotChecked}); err != nil {
			return "", err
		}
		return "The note is kept. If you change something after it, write it again.", nil
	case "plan":
		var plan backlog.Plan
		if err := json.Unmarshal(arguments, &plan); err != nil {
			return "", fmt.Errorf("the plan does not have the form that the description of the tool gives%w", errMistake)
		}
		p, err := s.Backlog.PlanAsAgent(r.Context(), backlog.Run(run), repository, plan)
		if err != nil {
			return "", err
		}
		stored := fmt.Sprintf("The plan is stored as %s, with %d drafts, and a person decides about them.", p.Epic, p.Items)
		if len(p.Faults) == 0 {
			return stored + " End your work.", nil
		}
		return stored + " tada found these faults, and the person sees them:\n- " + strings.Join(p.Faults, "\n- ") +
			"\nCorrect what you can. If you send the whole plan again, it replaces this version. What only a person can decide can stay as it is.", nil
	}
	if strings.HasPrefix(tool, "plan_") {
		return s.step(r.Context(), backlog.Run(run), repository, tool, arguments)
	}
	return "", fmt.Errorf("there is no tool %.100q%w", tool, errMistake)
}

// step is a call that reads or changes the plan of the run in a small step.
func (s Server) step(ctx context.Context, run backlog.Actor, repository uuid.UUID, tool string, arguments json.RawMessage) (string, error) {
	var given struct {
		Number, Reason string
		Version        *int32
		Title, Summary *string
		Description    *string
		Work, After    *string
		Lines          *int
		Criteria       *[]string
		WaitsFor       *[]string `json:"waits_for"`
		Covers         *[]int
		NotCovered     *[]backlog.NotCovered `json:"not_covered"`
		Part           int
	}
	if len(arguments) > 0 {
		if err := json.Unmarshal(arguments, &given); err != nil {
			return "", fmt.Errorf("the arguments do not have the form that the description of the tool gives%w", errMistake)
		}
	}
	if given.Version == nil && tool != "plan_show" && tool != "plan_add" {
		return "", fmt.Errorf("which version have you read? plan_show says it%w", errMistake)
	}
	one := backlog.Step{
		Title: given.Title, Description: given.Description, Work: given.Work, Lines: given.Lines,
		Criteria: given.Criteria, WaitsFor: given.WaitsFor, Covers: given.Covers, After: given.After,
	}
	var c backlog.Changed
	var err error
	did := ""
	switch tool {
	case "plan_show":
		shown, err := s.Backlog.ShowPlan(ctx, run, repository, given.Number)
		if err != nil {
			return "", err
		}
		return part(shown, given.Part)
	case "plan_add":
		c, err = s.Backlog.AddToPlan(ctx, run, repository, one)
		did = "is in the plan now, with the version 0"
	case "plan_change":
		c, err = s.Backlog.ChangeInPlan(ctx, run, repository, given.Number, *given.Version, one)
		did = "is changed"
	case "plan_remove":
		c, err = s.Backlog.RemoveFromPlan(ctx, run, repository, given.Number, *given.Version, given.Reason)
		did = "is not in the plan any more"
	case "plan_about":
		c, err = s.Backlog.ChangePlan(ctx, run, repository, *given.Version, backlog.About{Title: given.Title, Summary: given.Summary, NotCovered: given.NotCovered})
		did = "is changed"
	default:
		return "", fmt.Errorf("there is no tool %.100q%w", tool, errMistake)
	}
	if err != nil {
		return "", err
	}
	said := append([]string{c.Number + " " + did + "."}, c.Said...)
	if len(c.Faults) == 0 {
		return strings.Join(append(said, "tada finds no faults in the plan."), "\n"), nil
	}
	const most = 50
	said = append(said, fmt.Sprintf("tada finds %d faults in the plan now:", len(c.Faults)))
	for _, fault := range c.Faults[:min(most, len(c.Faults))] {
		said = append(said, "- "+fault)
	}
	if more := len(c.Faults) - most; more > 0 {
		said = append(said, fmt.Sprintf("- and %d more", more))
	}
	return strings.Join(said, "\n"), nil
}

func list(found []backlog.Found, total int) string {
	if total == 0 {
		return "No released or finished item has all these words."
	}
	var b strings.Builder
	for _, i := range found {
		fmt.Fprintf(&b, "%s [%s] %s\n", i.Number, i.State, oneLine(i.Title))
	}
	if total > len(found) {
		fmt.Fprintf(&b, "\nThese are %d of %d items. Add a word to find fewer.\n", len(found), total)
	}
	return b.String()
}

// words for a link, as the item sees it, and from the other side.
var words = map[string][2]string{
	"parent": {"part of", "has the part"}, "blocked_by": {"waits for", "is waited for by"},
	"related": {"related to", "related to"}, "discovered_from": {"found during", "led to"},
}

func show(i backlog.ForAgent) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s\nState: %s\n", i.Number, oneLine(i.Title), i.State)
	if i.Type != "" {
		fmt.Fprintf(&b, "Type: %s\n", i.Type)
	}
	if len(i.Labels) > 0 {
		fmt.Fprintf(&b, "Labels: %s\n", oneLine(strings.Join(i.Labels, ", ")))
	}
	for _, l := range i.Links {
		side := 0
		if l.From {
			side = 1
		}
		fmt.Fprintf(&b, "Link: %s %s [%s] %s\n", words[l.Kind][side], l.Number, l.State, oneLine(l.Title))
	}
	section := func(title, text string) {
		if text = strings.TrimSpace(text); text != "" {
			fmt.Fprintf(&b, "\n%s:\n\n%s\n", title, text)
		}
	}
	section("Description", i.Body)
	var criteria strings.Builder
	for _, c := range i.Criteria {
		met := " "
		if c.Met {
			met = "x"
		}
		fmt.Fprintf(&criteria, "%d. [%s] %s\n", c.Number, met, c.Text)
	}
	section("Acceptance criteria", criteria.String())
	section("Result", i.FinalSummary)
	section("Notes", i.Notes)
	return b.String()
}

// maxPart is how many characters a part of an answer has. mcp-gateway gives an
// agent 48,000 of an answer, with its own words.
const maxPart = 40_000

// part returns one part of a text, from 1, and says which one it is if there are
// several. 0 is the first one.
func part(text string, number int) (string, error) {
	parts := split(text)
	if number == 0 {
		number = 1
	}
	if number < 1 || number > len(parts) {
		return "", fmt.Errorf("there is no part %d: the answer has %d%w", number, len(parts), errMistake)
	}
	if len(parts) == 1 {
		return text, nil
	}
	return fmt.Sprintf("This is part %d of %d. The argument part gives the others.\n\n%s", number, len(parts), parts[number-1]), nil
}

// split cuts a text at the end of a line, or within one that is very long. All
// parts together are the text.
func split(text string) []string {
	var parts []string
	begin, line, length, ofLine := 0, 0, 0, 0 // the last two: characters since the first two
	for i, c := range text {
		// As mcp-gateway counts, which makes hidden characters visible.
		size := utf8.RuneCountInString(untrusted.Reveal(string(c)))
		if length+size > maxPart {
			if line > begin && ofLine < maxPart/2 {
				parts, begin, length = append(parts, text[begin:line]), line, ofLine
			} else {
				parts, begin, length, ofLine = append(parts, text[begin:i]), i, 0, 0
			}
		}
		length, ofLine = length+size, ofLine+size
		if c == '\n' {
			line, ofLine = i+1, 0
		}
	}
	return append(parts, text[begin:])
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
