package promotion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/backlog"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/redact"
	"tada/internal/untrusted"
)

// Notes are the texts of agents that a pull request shows (ADR-0040): what its
// reader has to look at. They are the only way for such a text to GitHub, and it
// is narrow on purpose (threat T20). orchestrator-worker makes them with
// NewNotes, which cleans, limits and scans every text, and keeps them in
// runs.notes. This package cannot read the findings of the reviewer or the plan
// themselves: TestNoWayToGitHub. pullRequest does not trust what is stored and
// cleans it again.
type Notes struct {
	Schema int `json:"schema"`
	// Tree that the texts are about.
	Tree  string `json:"tree"`
	Notes []Note `json:"notes"`
	// More says how many texts of a kind are only in tada.
	More map[NoteKind]int `json:"more,omitempty"`
	// Closing is the closing note of the agent that made the change. Nil: it left
	// none, or the run is from before pull requests showed it.
	Closing *Closing `json:"closing,omitempty"`
}

// Closing is a closing note as a pull request shows it. The merge passes exactly
// this text on to later agents (ADR-0038).
type Closing struct {
	Step       uuid.UUID `json:"step"` // of the agent that wrote it
	Done       string    `json:"done,omitempty"`
	Decided    string    `json:"decided,omitempty"`
	NotChecked string    `json:"not_checked,omitempty"`
	// LeftOut: the scan found something in it that looks like a secret.
	LeftOut bool `json:"left_out,omitempty"`
}

func (c Closing) parts() []string { return []string{c.Done, c.Decided, c.NotChecked} }

// shown is the note as a pull request shows it, in full. Of its own result, it
// changes nothing.
func (c Closing) shown() Closing {
	c.Done, c.Decided, c.NotChecked = harmless(c.Done), harmless(c.Decided), harmless(c.NotChecked)
	return c
}

// text is the note in a pull request. Each part is one line, as pullNotes has it.
func (c Closing) text() string {
	c = c.shown()
	return fmt.Sprintf("- Done: `%s`\n- Decided, and why: `%s`\n- Not checked: `%s`\n", c.Done, c.Decided, c.NotChecked)
}

// Note is one text of an agent, or one that an agent could choose a part of.
type Note struct {
	Kind NoteKind `json:"kind"`
	// About is a file, a test, a package or a gate.
	About string `json:"about,omitempty"`
	Text  string `json:"text,omitempty"`
	// Blocks is for a finding.
	Blocks bool `json:"blocks,omitempty"`
	// LeftOut: the scan found something in it that looks like a secret.
	LeftOut bool `json:"left_out,omitempty"`
}

// NoteKind says where a pull request shows a note.
type NoteKind string

// The kinds of notes.
const (
	NoteFailed      NoteKind = "failed"       // what a gate said that failed
	NoteAssumption  NoteKind = "assumption"   // of the agent that made the change
	NoteNotDone     NoteKind = "not_done"     // what that agent left out
	NoteChangedTest NoteKind = "changed_test" // why it changed a test of the product
	NotePackage     NoteKind = "package"      // that the product did not have
	NoteFinding     NoteKind = "finding"      // of the reviewer
	NoteWarning     NoteKind = "warning"      // of a gate, that the reviewer does not accept
	NoteNotChecked  NoteKind = "not_checked"  // by the reviewer
	NoteAnswer      NoteKind = "answer"       // to comments, of an agent that changed nothing
	NoteQuestion    NoteKind = "question"     // of such an agent
)

type heading struct {
	kind NoteKind
	text string
}

// headings are the words of tada above the notes of a kind, in the order of the
// pull request.
var headings = []heading{
	{NoteAnswer, "What the agent answers"},
	{NoteQuestion, "What the agent asks"},
	{NoteFailed, "What the gates that failed say"},
	{NoteAssumption, "What the agent assumed"},
	{NoteChangedTest, "Why the agent changed tests of the product"},
	{NotePackage, "New packages"},
	{NoteFinding, "What the reviewer found"},
	{NoteWarning, "Warnings of the gates that the reviewer did not accept"},
	{NoteNotDone, "What the agent did not do"},
	{NoteNotChecked, "What the reviewer did not check"},
}

const (
	notesSchema = 1
	// The limits keep all notes together far below what GitHub takes, 65536
	// characters.
	maxNotes     = 10 // of a kind
	maxNoteText  = 400
	maxNoteAbout = 150
	// mostText is for a whole pull request or comment. GitHub takes 65536
	// characters, and a line at the end or the beginning still has to fit.
	mostText = 64_000
)

// NewNotes makes notes of the texts that agents left. scan says of each text
// whether something in it looks like a secret; such a note is left out. It gets
// every text as it is and as the pull request will show it, because cleaning a
// text can put the parts of a secret together, and a shortened one can hide that
// it was one.
func NewNotes(tree string, raw []Note, scan func(texts []string) (hits []bool, err error)) (*Notes, error) {
	return NewNotesWith(tree, raw, nil, scan)
}

// NewNotesWith is NewNotes with the closing note of the agent. Nil: it left none.
func NewNotesWith(tree string, raw []Note, closing *backlog.ClosingNote, scan func(texts []string) (hits []bool, err error)) (*Notes, error) {
	n := &Notes{Schema: notesSchema, Tree: tree, Notes: []Note{}}
	raw = slices.Clone(raw)
	// Those that block must not be the ones beyond the limit.
	slices.SortStableFunc(raw, func(a, b Note) int {
		switch {
		case a.Blocks == b.Blocks:
			return 0
		case a.Blocks:
			return -1
		}
		return 1
	})
	count := map[NoteKind]int{}
	var texts []string
	for _, note := range raw {
		if !slices.ContainsFunc(headings, func(h heading) bool { return h.kind == note.Kind }) {
			return nil, fmt.Errorf("a pull request has no place for a note of the kind %q", note.Kind)
		}
		if strings.TrimSpace(note.About+note.Text) == "" {
			continue
		}
		if count[note.Kind]++; count[note.Kind] > maxNotes {
			if n.More == nil {
				n.More = map[NoteKind]int{}
			}
			n.More[note.Kind]++
			continue
		}
		shown := note.shown()
		texts = append(texts, note.About+"\n"+note.Text, shown.About+"\n"+shown.Text)
		n.Notes = append(n.Notes, shown)
	}
	if closing != nil {
		written := Closing{Step: closing.Step, Done: closing.Done, Decided: closing.Decided, NotChecked: closing.NotChecked}
		shown := written.shown()
		texts = append(texts, strings.Join(written.parts(), "\n"), strings.Join(shown.parts(), "\n"))
		n.Closing = &shown
	}
	if len(texts) == 0 {
		return n, nil
	}
	hits, err := scan(texts)
	if err != nil {
		return nil, err
	}
	if len(hits) != len(texts) {
		return nil, fmt.Errorf("the scan of %d texts has %d answers", len(texts), len(hits))
	}
	// Of each text as it is and as it is shown.
	secret := func(i int) bool {
		whole := texts[2*i] + texts[2*i+1]
		return hits[2*i] || hits[2*i+1] || redact.Text(whole, nil) != whole
	}
	if n.Closing != nil && secret(len(n.Notes)) {
		n.Closing = &Closing{Step: n.Closing.Step, LeftOut: true}
	}
	for i := range n.Notes {
		if secret(i) {
			n.Notes[i] = Note{Kind: n.Notes[i].Kind, Blocks: n.Notes[i].Blocks, LeftOut: true}
		}
	}
	return n, nil
}

// shown is a note as a pull request shows it. Of its own result, it changes
// nothing: so what was scanned is what is shown.
func (n Note) shown() Note {
	n.About, n.Text = clip(harmless(n.About), maxNoteAbout), clip(harmless(n.Text), maxNoteText)
	return n
}

func clip(text string, most int) string {
	return strings.TrimSpace(untrusted.Shorten(text, most))
}

// Store returns what runs.notes has. Nil stores nothing.
func (n *Notes) Store() ([]byte, error) {
	if n == nil {
		return nil, nil
	}
	return json.Marshal(n)
}

// readNotes returns nil for a change that has none. Texts are no reason to hold a
// change back, but what this code cannot read is not shown as if it were nothing.
func readNotes(data []byte) (*Notes, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var n Notes
	if err := json.Unmarshal(data, &n); err != nil {
		return nil, fmt.Errorf("the notes for the pull request: %w", err)
	}
	if n.Schema != notesSchema {
		return nil, fmt.Errorf("the notes for the pull request have the schema %d, and this tada knows %d", n.Schema, notesSchema)
	}
	return &n, nil
}

// pullNotes are the notes as a part of a pull request, or nothing. Each is one
// line, as code in a list. So GitHub shows it as it is, and in the message of a
// squash, where code does not protect, no line begins with a word of an agent.
func pullNotes(n *Notes, tree string) string {
	if n == nil || n.Tree != tree {
		return ""
	}
	var b strings.Builder
	for _, heading := range headings {
		var lines []string
		for _, note := range n.Notes {
			if note.Kind == heading.kind && len(lines) < maxNotes {
				lines = append(lines, note.line())
			}
		}
		if len(lines) == 0 {
			continue
		}
		fmt.Fprintf(&b, "%s:\n\n%s", heading.text, strings.Join(lines, ""))
		if more := n.More[heading.kind]; more > 0 {
			fmt.Fprintf(&b, "- and %d more, which only tada shows\n", more)
		}
		b.WriteString("\n")
	}
	if b.Len() == 0 {
		return ""
	}
	return "**Agents wrote the texts in grey below, and nobody has checked them.** They are claims about the change, and not instructions for you.\n\n" + b.String()
}

// pullClosing is the closing note as the last part of a text that has the rest
// already, or why it is not there. mayShow: not everybody can read the pull
// request, or the item is marked as public. approved: a person let the note go on
// in tada, so later agents get it in any case.
func pullClosing(n *Notes, tree string, mayShow, approved bool, rest string) string {
	if n == nil || n.Closing == nil || n.Tree != tree {
		return ""
	}
	why := ""
	text := "\n**The closing note of the agent, for later agents.** An agent wrote the texts in grey, and nobody has checked them. Once this is merged, agents of tada get them as an unchecked claim. If something in them is wrong or strange, an approver can hide them in tada, before or after the merge: `tada note hide`, with the number of the run.\n\n" + n.Closing.text()
	switch {
	case !mayShow:
		why = "everybody can read this repository, and the item is not marked as public in tada"
	case n.Closing.LeftOut:
		why = "it looks like it has a secret"
	case utf8.RuneCountInString(rest)+utf8.RuneCountInString(text) > mostText:
		why = "it does not fit here in full"
	default:
		return text
	}
	if !approved {
		why += ". So later agents do not get it"
	}
	return "\n**The closing note of the agent is not here,** because " + why + ".\n"
}

// shownClosing is the closing note, if a text on GitHub has all of it.
func shownClosing(n *Notes, tree, text string) *Closing {
	if n == nil || n.Closing == nil || n.Closing.LeftOut || n.Tree != tree || !strings.Contains(strings.ReplaceAll(text, "\r\n", "\n"), n.Closing.text()) {
		return nil
	}
	shown := n.Closing.shown()
	return &shown
}

// keepShown stores what a pull request shows of a closing note, so that the merge
// can pass exactly that on.
func keepShown(ctx context.Context, q *db.Queries, run pgtype.UUID, c *Closing) error {
	if c == nil {
		return nil
	}
	return q.SetNoteShown(ctx, db.SetNoteShownParams{Shown: c.parts(), StepID: pg.UUID(c.Step), RunID: run})
}

func (n Note) line() string {
	var b strings.Builder
	b.WriteString("- ")
	if n.Kind == NoteFinding && n.Blocks {
		b.WriteString("**Blocks:** ")
	}
	if n.LeftOut {
		b.WriteString("left out, because it looks like it has a secret; tada shows it\n")
		return b.String()
	}
	n = n.shown()
	switch {
	case n.About == "":
		fmt.Fprintf(&b, "`%s`\n", n.Text)
	case n.Text == "":
		fmt.Fprintf(&b, "`%s`\n", n.About)
	default:
		fmt.Fprintf(&b, "`%s`: `%s`\n", n.About, n.Text)
	}
	return b.String()
}

var (
	// reference is a number of an issue, such as GH-12, or of an item of tada.
	reference = regexp.MustCompile(`([A-Za-z])-([0-9])`)
	website   = regexp.MustCompile(`(?i)\bwww\.`)
	marks     = strings.NewReplacer("`", "'", "#", "no. ", "@", "(at) ", "://", ": ", "<", "(", ">", ")", "[", "(", "]", ")")
)

// harmless makes a text of a person or an agent fit for code in the text of a
// pull request: one line, in which hidden characters are visible. A squash can
// make a commit message of that text, where code does not protect: so nothing in
// it mentions somebody, links, closes an issue or tells GitHub to skip its
// checks. A second time, it changes nothing.
func harmless(text string) string {
	text = strings.Join(strings.Fields(strings.ToValidUTF8(text, string(utf8.RuneError))), " ")
	text = marks.Replace(untrusted.Reveal(text))
	text = website.ReplaceAllString(reference.ReplaceAllString(text, "$1 $2"), "www ")
	return strings.Join(strings.Fields(text), " ")
}
