package pipeline

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"tada/internal/artifact"
	"tada/internal/definition"
	"tada/internal/gates"
	"tada/internal/review"
	"tada/internal/untrusted"
)

// Hidden says which characters of a text a person does not see. Somebody can
// write instructions for an agent with them.
type Hidden struct {
	Count int
	Kinds []string // each once, such as U+202E
}

// clean removes the characters that cannot be seen, except spaces, tabs and the
// ends of lines: control characters, marks that change the direction of the
// text, tags, joiners, variation selectors and fillers.
func clean(text string) (string, Hidden) {
	var hidden Hidden
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.Map(func(c rune) rune {
		switch {
		case c == '\n' || c == '\t' || !invisible(c):
			return c
		case c == '\u2028' || c == '\u2029' || c == '\r':
			return '\n' // is shown as one
		}
		hidden.Count++
		if kind := fmt.Sprintf("U+%04X", c); !slices.Contains(hidden.Kinds, kind) && len(hidden.Kinds) < 20 {
			hidden.Kinds = append(hidden.Kinds, kind)
		}
		return -1
	}, text)
	return text, hidden
}

func invisible(c rune) bool {
	return unicode.In(c, unicode.Cc, unicode.Cf, unicode.Co, unicode.Cs, unicode.Zl, unicode.Zp,
		unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector) ||
		c == '\u2800' // a Braille pattern without dots
}

// tags are the names of the tags around the inputs of an agent, where they are
// not those of the artifacts.
var tags = map[definition.Artifact]string{definition.GateResults: "checks"}

// task is what the agent gets: its prompt with the texts of its inputs. All of
// them are marked, because none is from tada alone.
func task(prompt definition.Prompt, texts map[definition.Artifact]string) (string, error) {
	return prompt.Fill(func(name definition.Artifact) (string, bool) {
		text, exists := texts[name]
		text, _ = clean(text)
		return untrusted.Mark(cmp.Or(tags[name], string(name)), text), exists
	})
}

// workItemText is the item as an agent gets it. around is what the backlog knows
// about it, from backlog.ForStart.
func workItemText(title, body, around string) string {
	title, _ = clean(title)
	text := "Title: " + strings.Join(strings.Fields(title), " ") + "\n\n" + body
	if around != "" {
		text += "\n\n" + around
	}
	return text
}

// inputText is what an agent reads of an artifact.
func inputText(kind definition.Artifact, content []byte) (string, error) {
	switch kind {
	case definition.GateResults:
		var results artifact.GateResults
		if err := json.Unmarshal(content, &results); err != nil {
			return "", err
		}
		if feedback := gates.Feedback(results); feedback != "" {
			return feedback, nil
		}
		var b strings.Builder
		for _, r := range results.Results {
			fmt.Fprintf(&b, "The check %q: %s. %s\n", r.Gate, r.Outcome, r.Summary)
		}
		return b.String(), nil
	case definition.Diff:
		var diff artifact.Diff
		if err := json.Unmarshal(content, &diff); err != nil {
			return "", err
		}
		return diffText(diff)
	case definition.Plan:
		return planText(content)
	}
	return "", fmt.Errorf("there are no words for the artifact %s", kind)
}

// findingsText is what a reviewer said, for the author of the change. tree is the
// change that the author has now. If it is another one, the gates sent that back,
// and no reviewer has seen it.
func findingsText(content []byte, tree string) (string, error) {
	var findings artifact.ReviewFindings
	if err := json.Unmarshal(content, &findings); err != nil {
		return "", err
	}
	text := review.Text(findings)
	if findings.Tree != tree {
		text = "This is about your work before its last change. You have perhaps repaired it already: then do not undo that.\n\n" + text
	}
	return text, nil
}

// diffText has the start of a large patch. The agent has the whole change in its
// repository, and the names of the files say where to look.
func diffText(diff artifact.Diff) (string, error) {
	const mostPatch, mostFiles = 100 << 10, 200
	patch, err := diff.PatchBytes()
	if err != nil {
		return "", err
	}
	files, note := diff.Files, ""
	if len(files) > mostFiles {
		files, note = files[:mostFiles], fmt.Sprintf(" and %d more", len(files)-mostFiles)
	}
	text := fmt.Sprintf("Files: %q%s\n\n", files, note)
	if len(patch) > mostPatch {
		text += fmt.Sprintf("Only the first %d of %d bytes of the patch are here. The rest is in the repository.\n\n", mostPatch, len(patch))
		patch = patch[:mostPatch]
	}
	return text + strings.ToValidUTF8(string(patch), "\uFFFD"), nil
}
