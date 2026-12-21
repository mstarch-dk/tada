package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"
)

// stdout and stderr are where every command writes. Nothing reaches the
// terminal that could control it, whatever a field from the server holds:
// texts of agents and repositories go through revealed as well, which also
// marks what a person would not see.
var (
	stdout io.Writer = terminal{os.Stdout}
	stderr io.Writer = terminal{os.Stderr}
)

// terminal shows control characters, and bytes that are not UTF-8, as text.
// Each write is a whole text, so a character is never split between two.
type terminal struct{ to io.Writer }

func (t terminal) Write(p []byte) (int, error) {
	if _, err := io.WriteString(t.to, safe(p)); err != nil {
		return 0, err
	}
	return len(p), nil
}

// safe keeps lines and tabs, and nothing else that a terminal would act on:
// C0, DEL and C1, which some terminals read in UTF-8 too, and the controls of
// the direction of text.
func safe(p []byte) string {
	var b strings.Builder
	for len(p) > 0 {
		c, size := utf8.DecodeRune(p)
		switch {
		case c == utf8.RuneError && size == 1:
			fmt.Fprintf(&b, "<0x%02X>", p[0])
		case c != '\n' && c != '\t' && (unicode.IsControl(c) || unicode.Is(unicode.Bidi_Control, c)):
			fmt.Fprintf(&b, "<U+%04X>", c)
		default:
			b.Write(p[:size])
		}
		p = p[size:]
	}
	return b.String()
}

// revealed shows the characters that a person would not see, or that would
// control the terminal. An approver must know that they are there. Every text
// from an agent, a repository or a person goes through it.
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

// oneLine is revealed, on one line: for a name or a reason in a list.
func oneLine(text string) string {
	return strings.NewReplacer("\n", "<U+000A>", "\t", "<U+0009>").Replace(revealed(text))
}

// name keeps the name of a file on one line.
func name(path string) string { return oneLine(path) }

func indent(text string) string {
	return "  " + strings.ReplaceAll(strings.TrimRight(text, "\n"), "\n", "\n  ")
}

func euro(microeuro int64) string { return fmt.Sprintf("%.4f EUR", float64(microeuro)/1e6) }

func say(format string, args ...any) { _, _ = fmt.Fprintf(stdout, format+"\n", args...) }

// printf and printLine write to stdout, where a failure is not worth a word.
func printf(format string, args ...any) { _, _ = fmt.Fprintf(stdout, format, args...) }

func printLine(args ...any) { _, _ = fmt.Fprintln(stdout, args...) }
