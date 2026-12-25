package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode/utf8"
)

// mostAnswer is how many characters of JSON an answer of a tool has. Claude Code
// takes an answer over 50,000 out of the conversation and into a file, where the
// assistant has to look for it, and other clients can drop the end without a
// word. The rest is for the mark and what stands above it.
const mostAnswer = 48_000

const leastText = 400 // characters that stay of a long text before lists lose entries

// fitted returns the JSON of an answer with visible characters only, and cuts
// it if it is longer than most. The JSON stays whole. The longest texts lose their
// middle first, because the end of an output often has the error, and short
// fields such as a status or the result of a gate stay. Only if that is not
// enough do lists lose their end. Each place says so.
func fitted(answer string, most int) (text string, cut bool, err error) {
	if text = escaped(answer); utf8.RuneCountInString(text) <= most {
		return text, false, nil
	}
	var whole any
	d := json.NewDecoder(strings.NewReader(answer))
	d.UseNumber() // as it is
	if err := d.Decode(&whole); err != nil {
		return "", false, err
	}
	try := func(ofText, ofList int) bool {
		var out bytes.Buffer
		e := json.NewEncoder(&out)
		e.SetEscapeHTML(false)
		if err = e.Encode(cutTo(whole, ofText, ofList)); err != nil {
			return true // ends the search
		}
		text = escaped(strings.TrimSpace(out.String()))
		return utf8.RuneCountInString(text) <= most
	}
	// Search finds the first that is too long, so the one before it fits.
	if n := sort.Search(most-leastText, func(n int) bool { return !try(leastText+n, math.MaxInt) }); n > 0 && try(leastText+n-1, math.MaxInt) {
		return text, true, err
	}
	const longest = 1000 // no list with more entries fits
	if n := sort.Search(longest, func(n int) bool { return !try(leastText, n) }); n > 0 && try(leastText, n-1) {
		return text, true, err
	}
	return "", false, errors.New("the answer is too long to show, also when it is cut. Your person can see it on the pages of tada")
}

func cutTo(value any, ofText, ofList int) any {
	switch v := value.(type) {
	case string:
		length := utf8.RuneCountInString(v)
		if length <= ofText {
			return v
		}
		letters := []rune(v)
		head, tail := ofText-ofText/2, ofText/2
		return fmt.Sprintf("%s … [tada cut %d of %d characters here] … %s", string(letters[:head]), length-ofText, length, string(letters[length-tail:]))
	case []any:
		kept := make([]any, 0, min(len(v), ofList)+1)
		for i, one := range v {
			if i == ofList {
				return append(kept, fmt.Sprintf("… [tada cut %d of %d entries here]", len(v)-i, len(v)))
			}
			kept = append(kept, cutTo(one, ofText, ofList))
		}
		return kept
	case map[string]any:
		kept := make(map[string]any, len(v))
		for name, one := range v {
			kept[name] = cutTo(one, ofText, ofList)
		}
		return kept
	}
	return value
}
