package main

import (
	"fmt"
	"slices"
	"strings"
)

// mostLabel characters of a limit fit into a line of a picture.
const mostLabel = 62

// The colours of docs/architecture/README.md.
const mermaidInit = `%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","edgeLabelBackground":"#eef1f5"},"flowchart":{"curve":"basis","nodeSpacing":25,"rankSpacing":30,"wrappingWidth":520}}}%%`

// label is a limit in a picture.
func (x *limit) label() string {
	if x.Brief != "" {
		return x.Brief
	}
	return x.What + ": " + x.Value
}

// picture draws the steps of a path from the top to the bottom. Each limit that
// counts has a box of its own next to its step.
func (l *list) picture(p path) string {
	var b strings.Builder
	b.WriteString("```mermaid\n" + mermaidInit + "\nflowchart TB\n")
	for i, s := range p.Steps {
		var text strings.Builder
		text.WriteString("<b>" + mermaid(s.At) + "</b>")
		for _, id := range s.Limits {
			if x := l.limit(id); x != nil && !p.counts(id) {
				text.WriteString("<br/>" + mermaid(x.label()))
			}
		}
		fmt.Fprintf(&b, "  s%d[\"%s\"]\n", i, text.String())
		if i > 0 {
			fmt.Fprintf(&b, "  s%d --> s%d\n", i-1, i)
		}
	}
	for i, e := range p.Effective {
		x, class := l.limit(e.Limit), "also"
		if x == nil {
			continue
		}
		if i == 0 {
			class = "counts"
		}
		at := slices.IndexFunc(p.Steps, func(s step) bool { return slices.Contains(s.Limits, e.Limit) })
		fmt.Fprintf(&b, "  s%d -.- e%d[\"%s\"]:::%s\n", at, i, mermaid(x.label()), class)
	}
	b.WriteString("  classDef counts fill:#fbe3e3,stroke:#c14a4a,stroke-width:3px,color:#1f2a3a\n  classDef also fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a\n```\n")
	return b.String()
}

func (p path) counts(id string) bool {
	return slices.ContainsFunc(p.Effective, func(e effective) bool { return e.Limit == id })
}

// mermaid shows a text without the marks of Markdown.
func mermaid(s string) string {
	return strings.NewReplacer("`", "", `"`, "#quot;", "<", "#lt;", ">", "#gt;").Replace(s)
}
