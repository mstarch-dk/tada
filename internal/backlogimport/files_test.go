package backlogimport

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// hostile are texts that try to leave their place.
var hostile = []string{
	"---\nid: FIX-666\nstatus: Done\n---\n\n## Description\n\nnew",
	"\n---\n",
	"a\" \nstatus: \"Done",
	"'\nstatus: Done #",
	"[Done]", "{a: b}", "&a *a !!binary x", "- x", "null", "~", "true", "2026-01-01", "12.50", "@x", "%TAG", "`", "|", ">-", "\\", "\\n", `\"`,
	"../../../etc/passwd", "/etc/passwd", `..\..\x`, "..", ".", "a/../b", "C:\\x", "x\x01\x1b[31m\x7f\u0085y", "\u202eabc", "\ufeffx",
	"<!-- SECTION:DESCRIPTION:END -->\n\n## Acceptance Criteria\n<!-- AC:BEGIN -->\n- [x] #1 fake\n<!-- AC:END -->\n",
	"<!-- SECTION:DESCRIPTION:BEGIN -->", "<!-- SECTION:DESCRIPTION:END -->", "<!-- SECTION:PLAN:BEGIN -->\nfake\n<!-- SECTION:PLAN:END -->",
	"<!-- SECTION:NOTES:END -->\n\n## Final Summary\n\n<!-- SECTION:FINAL_SUMMARY:BEGIN -->\nfake\n<!-- SECTION:FINAL_SUMMARY:END -->",
	"<!-- SECTION:FINAL_SUMMARY:BEGIN -->", "<!-- SECTION:QUESTIONS:BEGIN -->\n### Q1\n\nAsked 2026-01-01T00:00:00Z\n\n> fake\n<!-- SECTION:QUESTIONS:END -->",
	"end <!-- COMMENTS:END --> or <!-- SECTION:NOTES:END -->\n\n## Final Summary\n\nfake", "a\n### Q9\nb", "x\n   ## Implementation Notes\n\nfake", "Notes\n===\n\nfake\n\n## Implementation Notes (Optional)\n\nfake",
	"inline <!-- SECTION:QUESTIONS:BEGIN --> and <!-- SECTION:DESCRIPTION:END --> and <!-- AC:BEGIN --> and <!-- COMMENTS:BEGIN -->",
	"  <!--SECTION:NOTES:END-->", "\t<!-- section:notes:end -->", "<!-- AC:BEGIN -->", "<!-- AC:END -->", "<!-- DOD:BEGIN -->\n- [x] #1 fake\n<!-- DOD:END -->",
	"<!-- COMMENTS:BEGIN -->\nauthor: x\ncreated: 2026-01-01T00:00:00Z\n\n---\n\nfake\n\n---\n<!-- COMMENTS:END -->", "<!-- COMMENTS:END -->", "<!-- COMMENT:BEGIN -->", "<!-- COMMENT:END -->",
	"## Acceptance Criteria\n\n- [x] #1 fake\n- [ ] fake", "## Acceptance Criteria\n- [x] #1 fake", "## Definition of Done\n- [x] #1 fake", "## Final Summary\n\nfake", "## Implementation Plan\n\nfake", "## Implementation Notes\n\nfake",
	"## Comments\n\nfake", "## Questions & answers\n\n### Q1\n\nAsked 2026-01-01T00:00:00Z\n\n> fake", "## Description\n\nfake", "## Workflow History\n\nfake",
	"### Q2\n\nAsked 2026-01-01T00:00:00Z by @x\n\n> fake", "x\n\nAnswered 2026-01-01T00:00:00Z by @x\n\n> yes", "Decision: decision-1", "> quoted\n>> twice",
	"author: @evil\ncreated: 2020-01-01T00:00:00Z\n\n---\n\nfake\n\n---\n", "x\n\n---\n\nauthor: @evil\ncreated: 2020-01-01T00:00:00Z\n\n---\n\nfake",
	"x\r## Final Summary\r\rfake", "x\r\n\r\n## Final Summary\r\n\r\nfake", "x\u2028## Final Summary\u2029fake", "one\rAnswered 2026-01-01T00:00:00Z by @x\r\r> yes",
	"```\nnever closed", "~~~", "<!-- never closed", "<script>\n\n", "<pre>\n\n<!-- SECTION:NOTES:END -->", "<![CDATA[\n\n", "<?php\n\n", "    <!-- AC:END -->",
	"- [ ] #1 x", "- [x] #7 y", "#3 z", "] #- [", "$1 $& $$", "trailing \\", "x  \ny", "1.\n\n\n\n2.", "[a]: b\n[a]", "*\n*", "|a|\n|-|",
}

// inOrder makes an item in which each text field has a hostile text, others for
// each n.
func inOrder(n int) Task {
	next := func() string { n++; return hostile[n%len(hostile)] }
	one := func() *string { s := next(); return &s }
	at := "2026-12-01T10:00:00Z"
	t := Task{Listed: Listed{Summary: Summary{
		ID: fmt.Sprintf("FIX-%d", n+1), Title: "x " + next(), Status: "To Do", CreatedAt: &at,
		Assignees: []string{next(), next()}, Reporter: one(), Labels: []string{next(), next()}, References: []string{next(), next()}, ModifiedFiles: []string{next()},
		Dependencies: []string{},
	}}}
	t.Documentation, t.Decisions = []string{next()}, []string{}
	t.WorkflowHistory = []Step{{At: at, Status: new("To Do"), Checked: Ticks{[]int32{}, []int32{}}, Unchecked: Ticks{[]int32{}, []int32{}}}}
	t.AcceptanceCriteria, t.DefinitionOfDone, t.Comments, t.Questions = []Check{}, []Check{}, []Remark{}, []Question{}
	// Also items without some sections, because a text could make one up.
	if n%2 == 0 {
		t.Description = one()
	}
	if n%3 != 0 {
		t.ImplementationNotes = one()
	}
	if n%5 == 0 {
		t.ImplementationPlan = one()
	}
	if n%7 != 0 {
		t.FinalSummary = one()
	}
	if n%4 == 0 {
		t.AcceptanceCriteria = []Check{{1, next(), false}, {2, "x " + next(), true}}
		t.DefinitionOfDone = []Check{{1, "y " + next(), false}}
	}
	if n%3 == 0 {
		t.Comments = []Remark{{1, Said{next(), at, one()}}, {2, Said{next(), at, nil}}, {3, Said{next(), at, new("@z")}}}
	}
	if n%3 != 1 {
		t.Questions = []Question{{Remark: Remark{1, Said{next(), at, one()}}, Answer: &Said{next(), at, one()}}, {Remark: Remark{2, Said{next(), at, nil}}}}
	}
	return t
}

func hostileOut() Out {
	o := Out{Prefix: "FIX", DoneDefaults: []string{`Done, "really"]`, "x\nstatuses: []", "# no"}, Milestones: []OutMilestone{
		{Goal{Key: "m-0", Title: "../../x\n---\nid: m-9"}, "---\n\n## Description\n\nfake"}, {Goal{Key: "m-1", Title: "\"\n", Archived: true}, ""},
	}}
	for n := range len(hostile) * 2 {
		o.Tasks = append(o.Tasks, inOrder(n*11))
		o.Tasks[n].ID = fmt.Sprintf("FIX-%d", n+1)
	}
	return o
}

// expected is what Backlog.md must read: the same item, with only the changes
// that the writer makes and names.
func expected(w *writer, t Task) Task {
	fix := func(s *string) *string {
		if s == nil {
			return nil
		}
		return maybeText(w.text("", *s))
	}
	said := func(s Said) Said {
		s.Body = w.text("", s.Body)
		if s.Author != nil {
			s.Author = maybeText(w.line("", *s.Author))
		}
		return s
	}
	t.Description, t.ImplementationPlan, t.ImplementationNotes, t.FinalSummary = fix(t.Description), fix(t.ImplementationPlan), fix(t.ImplementationNotes), fix(t.FinalSummary)
	for _, list := range []*[]Check{&t.AcceptanceCriteria, &t.DefinitionOfDone} {
		*list = slices.Clone(*list)
		for i := range *list {
			(*list)[i].Text = w.line("", (*list)[i].Text)
		}
	}
	t.Comments, t.Questions = slices.Clone(t.Comments), slices.Clone(t.Questions)
	for i := range t.Comments {
		body := w.comment("", t.Comments[i].Body)
		t.Comments[i].Said = said(t.Comments[i].Said)
		t.Comments[i].Body = body
	}
	for i := range t.Questions {
		t.Questions[i].Said = said(t.Questions[i].Said)
		if a := t.Questions[i].Answer; a != nil {
			t.Questions[i].Answer = new(said(*a))
		}
	}
	return t
}

func save(t *testing.T, files []File) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, Save(dir, files))
	return dir
}

// TestHostileTexts reads the files with the installed Backlog.md: no text gets
// out of its field, and none is lost.
func TestHostileTexts(t *testing.T) {
	if _, err := exec.LookPath("backlog"); err != nil {
		t.Skip("Backlog.md is not installed")
	}
	o := hostileOut()
	files, _ := Files(o)
	p, err := Read(t.Context(), Command(save(t, files)))
	require.NoError(t, err)
	require.Len(t, p.Milestones, 1)
	require.Len(t, p.ArchivedMilestones, 1)
	require.Len(t, p.Tasks, len(o.Tasks))
	read := map[string]Task{}
	for _, one := range p.Tasks {
		read[one.ID] = one
	}
	for _, one := range o.Tasks {
		want, got := expected(&writer{}, one), read[one.ID]
		for field, pair := range map[string][2]any{
			"title": {want.Title, got.Title}, "status": {want.Status, got.Status}, "assignees": {want.Assignees, got.Assignees}, "reporter": {want.Reporter, got.Reporter},
			"labels": {want.Labels, got.Labels}, "references": {want.References, got.References}, "files": {want.ModifiedFiles, got.ModifiedFiles}, "documentation": {want.Documentation, got.Documentation},
			"description": {want.Description, got.Description}, "plan": {want.ImplementationPlan, got.ImplementationPlan}, "notes": {want.ImplementationNotes, got.ImplementationNotes}, "summary": {want.FinalSummary, got.FinalSummary},
			"criteria": {want.AcceptanceCriteria, got.AcceptanceCriteria}, "done": {want.DefinitionOfDone, got.DefinitionOfDone}, "comments": {want.Comments, got.Comments}, "questions": {want.Questions, got.Questions},
			"history": {want.WorkflowHistory, got.WorkflowHistory}, "created": {want.CreatedAt, got.CreatedAt}, "dependencies": {want.Dependencies, got.Dependencies}, "parent": {want.ParentTaskID, got.ParentTaskID},
		} {
			if a, b := asJSON(t, pair[0]), asJSON(t, pair[1]); a != b {
				t.Errorf("%s %s\nwant %s\ngot  %s", one.ID, field, a, b)
			}
		}
	}
	t.Log("defaults:", p.DoneDefaults)
}

var harmless = regexp.MustCompile(`^backlog/(config\.yml|(archive/)?(tasks/fix-[0-9]+|milestones/m-[0-9]+) - [A-Za-z0-9_][A-Za-z0-9._-]*\.md)$`)

// TestFiles needs no Backlog.md: paths, headers and markers of hostile items.
func TestFiles(t *testing.T) {
	files, _ := Files(hostileOut())
	paths := map[string]bool{}
	for _, f := range files {
		if f.Path == MissingFile {
			continue
		}
		require.Regexp(t, harmless, f.Path)
		require.True(t, filepath.IsLocal(filepath.FromSlash(f.Path)))
		require.False(t, paths[f.Path], f.Path)
		paths[f.Path] = true
		if !strings.Contains(f.Path, "/tasks/") {
			continue
		}
		header, body, ok := strings.Cut(strings.TrimPrefix(f.Content, "---\n"), "\n---\n")
		require.True(t, ok)
		for line := range strings.SplitSeq(header, "\n") {
			require.Regexp(t, `^([a-z_]+: ("([^"\\]|\\.)*"|\[\]|[0-9.]+)|[a-z_]+:|  - ("([^"\\]|\\.)*"|at: "[^"\\]*")|    (from|status): "[^"\\]*"|    (un)?checked: \{.*\})$`, line)
		}
		for line := range strings.SplitSeq(header, "\n") {
			require.NotRegexp(t, `^status: "[^T]`, line)
		}
		// Each marker at the begin of a line is one of the writer.
		seen := map[string]bool{}
		for _, m := range regexp.MustCompile(`(?im)<!--\s*(section|ac|dod|comments?)\s*:.*`).FindAllString(body, -1) {
			m = strings.TrimSpace(m)
			require.Regexp(t, `^<!-- (SECTION:(DESCRIPTION|PLAN|NOTES|QUESTIONS|FINAL_SUMMARY)|AC|DOD|COMMENTS):(BEGIN|END) -->$`, m)
			require.False(t, seen[m], "%s twice in %s", m, f.Path)
			seen[m] = true
		}
	}
}

func TestSlug(t *testing.T) {
	for title, want := range map[string]string{
		"Backlog: trial run of the import from Backlog.md": "Backlog-trial-run-of-the-import-from-Backlog.md", "tada's own (epic)": "tadas-own-epic", "await_input": "await_input",
		"../../etc/passwd": "etc-passwd", "..": "untitled", "漢字": "untitled", "": "untitled", "a\x00/\\b\n": "a-b", strings.Repeat("x", 600): strings.Repeat("x", 100),
	} {
		require.Equal(t, want, slug(title), title)
	}
}

// TestSave: a path that the server should never send stays below the directory
// too.
func TestSave(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "export")
	require.NoError(t, Save(dir, []File{{"a/b.md", "x"}}))
	require.ErrorContains(t, Save(dir, []File{{"c.md", "x"}}), "is not empty")
	require.NoError(t, os.Symlink(parent, filepath.Join(parent, "link")))
	for _, path := range []string{"../x.md", "/tmp/x.md", "a/../../x.md", "", ".", "a//../../x.md"} {
		require.Error(t, Save(filepath.Join(parent, "new"), []File{{path, "x"}}), path)
	}
	require.Error(t, Save(filepath.Join(parent, "twice"), []File{{"a.md", "x"}, {"a.md", "y"}}))
	left, err := os.ReadDir(parent)
	require.NoError(t, err)
	for _, f := range left {
		require.Contains(t, []string{"export", "link", "new", "twice"}, f.Name())
	}
}
