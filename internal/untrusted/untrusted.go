// Package untrusted handles texts that somebody outside tada, or an agent, can
// have written: it marks them for a model, and shows them to a person.
package untrusted

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode"
)

// Mark puts a text between tags, so that a model can tell it from the words of
// tada. The name of the tag contains the hash of the text, so the text cannot
// contain its own end. It is the same at each call, which the mode replay needs.
func Mark(kind, text string) string {
	sum := sha256.Sum256([]byte(kind + "\n" + text))
	tag := kind + "-" + hex.EncodeToString(sum[:8])
	return fmt.Sprintf("<%s>\n%s\n</%s>", tag, strings.TrimSpace(text), tag)
}

// Reveal shows the characters that a person would not see, or that would
// control a terminal, such as <U+202E>. It keeps lines and tabs.
func Reveal(text string) string {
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

// Line is Reveal on one line: for a title or the name of a file, which could
// otherwise look like several entries of a list.
func Line(text string) string {
	return strings.NewReplacer("\n", "<U+000A>", "\t", "<U+0009>").Replace(Reveal(text))
}

// Shorten keeps the start of a text, with at most this many characters.
func Shorten(text string, most int) string {
	runes := []rune(text)
	switch {
	case len(runes) <= most:
		return text
	case most < 1:
		return ""
	}
	return string(runes[:most-1]) + "…"
}
