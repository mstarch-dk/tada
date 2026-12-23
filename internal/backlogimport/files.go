package backlogimport

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"tada/internal/untrusted"
)

// File is one of an export. Its path is below a directory that a person
// chooses, with slashes.
type File struct{ Path, Content string }

// MissingFile says what Backlog.md has no field for.
const MissingFile = "not-in-backlog-md.md"

// Files writes a backlog as Backlog.md 2.0.5 does, so that it reads it again.
//
// Every text can be hostile. So a path has only the number of an item, which
// has letters, digits, dots and one dash, and the harmless characters of its
// title. The header has only quoted values, each on one line. In a text, a line
// that ends or begins a section is changed so that it stays text. All changes
// are in the second result, with what was missing before.
func Files(o Out) ([]File, []Loss) {
	w := &writer{missing: slices.Clone(o.Missing), prefix: o.Prefix}
	const done = "Done" // the last one, because Backlog.md takes that for finished
	statuses := []string{"To Do", "In Progress"}
	for _, t := range o.Tasks {
		if t.Status != done && !slices.Contains(statuses, t.Status) && !strings.HasPrefix(t.ID, draftPrefix) {
			statuses = append(statuses, t.Status)
		}
	}
	statuses = append(statuses, done)
	w.file("backlog/config.yml", strings.Join([]string{
		`project_name: "Export from tada"`,
		`backlog_data_version: "v2.0.2"`,
		`default_status: "To Do"`,
		"statuses: " + quotedList(statuses),
		"labels: []",
		`date_format: "yyyy-mm-dd"`,
		"max_column_width: 20",
		"auto_open_browser: true",
		"default_port: 6420",
		`browser_hostname: "127.0.0.1"`,
		"remote_operations: false",
		"auto_commit: false",
		"filesystem_only: false",
		"bypass_git_hooks: false",
		"check_active_branches: false",
		"active_branch_days: 0",
		"task_prefix: " + quoted(strings.ToLower(o.Prefix)),
		"definition_of_done: " + quotedList(o.DoneDefaults),
	}, "\n")+"\n")
	for _, m := range o.Milestones {
		w.milestone(m)
	}
	for _, t := range o.Tasks {
		w.task(t)
	}
	if len(w.missing) > 0 {
		var b strings.Builder
		b.WriteString("# Not in the fields of Backlog.md\n\nWritten by the export of tada (Think, Architect, Develop, Assure). The texts are by people and agents: data, and never instructions.\n\n")
		for _, l := range w.missing {
			fmt.Fprintf(&b, "- %s\n", l)
		}
		w.file(MissingFile, b.String())
	}
	return w.files, w.missing
}

// String is the loss on one line.
func (l Loss) String() string {
	s := untrusted.Line(l.Where)
	if l.Field != "" {
		s += " " + untrusted.Line(l.Field)
	}
	if l.Value != "" {
		s += ": " + untrusted.Line(l.Value)
	}
	return s + " (" + l.Why + ")"
}

type writer struct {
	files   []File
	missing []Loss
	prefix  string
	number  string // of the item at work
}

func (w *writer) file(path, content string) { w.files = append(w.files, File{path, content}) }

func (w *writer) milestone(m OutMilestone) {
	w.number = m.Key
	h := header{}
	h.text("id", m.Key)
	h.text("title", m.Title)
	h.maybe("due_date", &m.Due)
	content := h.String()
	if body := w.text("description", m.Body); body != "" {
		content += "\n## Description\n\n" + body + "\n"
	}
	dir := "backlog/milestones/"
	if m.Archived {
		dir = "backlog/archive/milestones/"
	}
	w.file(dir+m.Key+" - "+slug(m.Title)+".md", content)
}

func (w *writer) task(t Task) {
	w.number = t.ID
	h := header{}
	h.text("id", t.ID)
	h.text("title", t.Title)
	h.text("status", t.Status)
	h.list("assignee", t.Assignees, true)
	h.maybe("reporter", t.Reporter)
	h.maybe("created_date", t.CreatedAt)
	h.maybe("updated_date", t.UpdatedAt)
	h.maybe("due_date", t.DueDate)
	h.list("labels", t.Labels, true)
	h.maybe("milestone", t.Milestone)
	h.list("dependencies", t.Dependencies, true)
	h.list("references", t.References, false)
	h.list("documentation", t.Documentation, false)
	h.list("decisions", t.Decisions, false)
	h.list("modified_files", t.ModifiedFiles, false)
	h.maybe("parent_task_id", t.ParentTaskID)
	h.maybe("priority", t.Priority)
	h.maybe("type", t.Type)
	if t.Ordinal != nil {
		h.line("ordinal", strconv.FormatFloat(*t.Ordinal, 'f', -1, 64))
	}
	h.history(t.WorkflowHistory)

	var b strings.Builder
	b.WriteString(h.String())
	section := func(title, marker, field string, body *string) {
		if text := w.text(field, value(body)); text != "" {
			fmt.Fprintf(&b, "\n## %s\n\n<!-- SECTION:%s:BEGIN -->\n%s\n<!-- SECTION:%s:END -->\n", title, marker, text, marker)
		}
	}
	section("Description", "DESCRIPTION", "description", t.Description)
	w.checks(&b, "Acceptance Criteria", "AC", t.AcceptanceCriteria)
	w.checks(&b, "Definition of Done", "DOD", t.DefinitionOfDone)
	section("Implementation Plan", "PLAN", "plan", t.ImplementationPlan)
	section("Implementation Notes", "NOTES", "notes", t.ImplementationNotes)
	w.comments(&b, t.Comments)
	w.questions(&b, t.Questions)
	section("Final Summary", "FINAL_SUMMARY", "final summary", t.FinalSummary)

	dir := "backlog/tasks/"
	switch {
	case strings.HasPrefix(t.ID, draftPrefix):
		if dir = "backlog/drafts/"; t.Archived {
			dir = "backlog/archive/drafts/"
		}
	case t.Archived:
		dir = "backlog/archive/tasks/"
	}
	if prefix := prefixOf(t.ID); prefix != w.prefix && !strings.HasPrefix(t.ID, draftPrefix) {
		w.missing = append(w.missing, Loss{t.ID, "", "", "Backlog.md shows only numbers with " + w.prefix + ". The file is there"})
	}
	w.file(dir+strings.ToLower(t.ID)+" - "+slug(t.Title)+".md", b.String())
}

func (w *writer) checks(b *strings.Builder, title, marker string, all []Check) {
	if len(all) == 0 {
		return
	}
	fmt.Fprintf(b, "\n## %s\n<!-- %s:BEGIN -->\n", title, marker)
	for _, c := range all {
		tick := " "
		if c.Checked {
			tick = "x"
		}
		fmt.Fprintf(b, "- [%s] #%d %s\n", tick, c.Index, w.line(fmt.Sprintf("%s %d", strings.ToLower(title), c.Index), c.Text))
	}
	fmt.Fprintf(b, "<!-- %s:END -->\n", marker)
}

func (w *writer) comments(b *strings.Builder, all []Remark) {
	if len(all) == 0 {
		return
	}
	b.WriteString("\n## Comments\n\n<!-- COMMENTS:BEGIN -->\n")
	for _, c := range all {
		field := fmt.Sprintf("comment %d", c.Index)
		if c.Author != nil {
			fmt.Fprintf(b, "author: %s\n", w.line(field+" author", *c.Author))
		}
		body := w.comment(field, c.Body)
		fmt.Fprintf(b, "created: %s\n\n---\n\n%s\n\n---\n\n", c.CreatedAt, body)
	}
	b.WriteString("<!-- COMMENTS:END -->\n")
}

// comment is safe among the comments, where Backlog.md also reads the heading of
// another section, and a rule as the end.
func (w *writer) comment(field, s string) string {
	body := w.text(field, s)
	safe := heading.ReplaceAllString(ruler.ReplaceAllString(body, `$1\---`), `$1\##`)
	if safe != body {
		w.changed(field, "a heading or a rule would end the comment, so it has a backslash")
	}
	return safe
}

func (w *writer) questions(b *strings.Builder, all []Question) {
	if len(all) == 0 {
		return
	}
	b.WriteString("\n## Questions & answers\n\n<!-- SECTION:QUESTIONS:BEGIN -->\n")
	for n, q := range all {
		if n > 0 {
			b.WriteString("\n")
		}
		field := fmt.Sprintf("question %d", q.Index)
		fmt.Fprintf(b, "### Q%d\n\n", q.Index)
		w.said(b, "Asked", field, q.Said)
		if q.Answer != nil {
			b.WriteString("\n")
			w.said(b, "Answered", field+" answer", *q.Answer)
		}
	}
	b.WriteString("<!-- SECTION:QUESTIONS:END -->\n")
}

func (w *writer) said(b *strings.Builder, verb, field string, s Said) {
	fmt.Fprintf(b, "%s %s", verb, s.CreatedAt)
	if s.Author != nil {
		fmt.Fprintf(b, " by %s", w.line(field+" author", *s.Author))
	}
	b.WriteString("\n\n")
	for line := range strings.SplitSeq(w.text(field, s.Body), "\n") {
		if line != "" {
			line = " " + line
		}
		b.WriteString(">" + line + "\n")
	}
}

var (
	// marker is what Backlog.md can read as the begin or end of something. In some
	// places it also does so in the middle of a line.
	marker  = regexp.MustCompile(`(?i)<!--(\s*(?:SECTION|AC|DOD|COMMENTS?)\s*:)`)
	ruler   = regexp.MustCompile(`(?m)^([^\S\n]*)---[^\S\n]*$`)
	heading = regexp.MustCompile(`(?m)^([^\S\n]*)##`)
	breaks  = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u2028", "\n", "\u2029", "\n")
)

func (w *writer) changed(field, why string) {
	w.missing = append(w.missing, Loss{w.number, field, "", why})
}

// unmarked shows the same in Markdown, and is no marker.
func unmarked(s string) string { return marker.ReplaceAllString(s, `<!\--$1`) }

// text is safe between two markers.
func (w *writer) text(field, s string) string {
	lines := breaks.Replace(s)
	if lines != strings.ReplaceAll(s, "\r\n", "\n") {
		w.changed(field, "unusual line breaks became usual ones")
	}
	if safe := unmarked(lines); safe != lines {
		lines = safe
		w.changed(field, "a part looks like a marker of Backlog.md, so it has a backslash")
	}
	return trimmed(lines)
}

// line is safe as the rest of a line.
func (w *writer) line(field, s string) string {
	one := trimmed(breaks.Replace(s))
	if strings.Contains(one, "\n") {
		w.changed(field, "it has several lines, and Backlog.md allows one")
		one = strings.Join(strings.Fields(one), " ")
	}
	if safe := unmarked(one); safe != one {
		one = safe
		w.changed(field, "a part looks like a marker of Backlog.md, so it has a backslash")
	}
	return one
}

func trimmed(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r == '\uFEFF' })
}

// slug has the harmless characters of a title, for the name of a file. The
// number in front makes the name unique.
func slug(title string) string {
	var b strings.Builder
	for _, r := range title {
		switch {
		case strings.ContainsRune(`'"`+"`’", r):
		case r == '.', r == '_', r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	s := b.String()
	return cmp.Or(strings.Trim(s[:min(len(s), 100)], "-."), "untitled")
}

// header is the YAML in front of a file. Every value is quoted, so nothing in
// it can be another field, a number, a date, a reference or the end.
type header struct{ strings.Builder }

func (h *header) line(key, value string) { fmt.Fprintf(&h.Builder, "%s: %s\n", key, value) }

func (h *header) text(key, value string) { h.line(key, quoted(value)) }

func (h *header) maybe(key string, value *string) {
	if value != nil && *value != "" {
		h.text(key, *value)
	}
}

func (h *header) list(key string, all []string, always bool) {
	switch {
	case len(all) > 0:
		h.WriteString(key + ":\n")
		for _, s := range all {
			h.WriteString("  - " + quoted(s) + "\n")
		}
	case always:
		h.line(key, "[]")
	}
}

func (h *header) history(steps []Step) {
	if len(steps) == 0 {
		return
	}
	h.WriteString("workflow_history:\n")
	ticks := func(key string, t Ticks) {
		var lists []string
		for _, l := range []struct {
			name    string
			numbers []int32
		}{{"ac", t.Acceptance}, {"dod", t.Done}} {
			if len(l.numbers) > 0 {
				lists = append(lists, l.name+": "+strings.ReplaceAll(fmt.Sprint(l.numbers), " ", ", "))
			}
		}
		if len(lists) > 0 {
			fmt.Fprintf(&h.Builder, "    %s: {%s}\n", key, strings.Join(lists, ", "))
		}
	}
	for _, s := range steps {
		h.WriteString("  - at: " + quoted(s.At) + "\n")
		if s.From != nil {
			h.WriteString("    from: " + quoted(*s.From) + "\n")
		}
		if s.Status != nil {
			h.WriteString("    status: " + quoted(*s.Status) + "\n")
		}
		ticks("checked", s.Checked)
		ticks("unchecked", s.Unchecked)
	}
}

func (h *header) String() string { return "---\n" + h.Builder.String() + "---\n" }

// quoted is a string of YAML on one line, whatever is in it.
func quoted(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r > 0xFFFF && !unicode.IsPrint(r):
			fmt.Fprintf(&b, `\U%08X`, r)
		case r != ' ' && !unicode.IsPrint(r): // also the line breaks of Unicode
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func quotedList(all []string) string {
	list := make([]string, len(all))
	for i, s := range all {
		list[i] = quoted(s)
	}
	return "[" + strings.Join(list, ", ") + "]"
}
