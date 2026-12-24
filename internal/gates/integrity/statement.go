package integrity

import (
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// statement in the code of a test, in any language.
type statement struct {
	// tokens without those of the blocks. Comments and the layout are left out.
	tokens []string
	blocks [][]statement
	// adds: the statement can come between others without weakening them, if
	// nothing before used the names that it binds. An assertion does.
	adds  bool
	binds []string
}

// hole is in the tokens where a block was.
const hole = "\x00block"

// stops are words that end or leave out a test.
var stops = set("skip", "Skip", "Skipf", "SkipNow", "skipif", "skipIf", "skipUnless", "SkipTest", "importorskip", "xfail", "expectedFailure",
	"exit", "_exit", "Exit", "Goexit", "quit", "abort", "kill", "SystemExit", "KeyboardInterrupt")

// replaces are words that change what comes after them.
var replaces = set("monkeypatch", "mock", "mocker", "Mock", "MagicMock", "patch", "setattr", "delattr", "setitem", "setenv", "Setenv", "Chdir",
	"exec", "eval", "globals", "locals", "vars", "__setattr__", "__dict__", "sys")

// later are words of a test in which something runs after its last statement.
var later = set("Parallel", "Cleanup", "defer", "go", "addCleanup", "addfinalizer", "yield")

// maxSteps limits the comparison of one unit. Without it, two long texts would
// take hours. A unit over it counts as changed.
const maxSteps = 5_000_000

type comparison struct {
	known map[string]bool // words of the old text
	steps int
}

// extends says whether a unit has everything that the old one had, and nothing
// between that could weaken it.
func extends(old, now *unit) bool {
	c := comparison{known: maps.Clone(old.words)}
	maps.Copy(c.known, old.also)
	last := old.open
	for word := range later {
		last = last && !old.words[word]
	}
	if !slices.Equal(old.text.tokens, now.text.tokens) || len(old.text.blocks) != len(now.text.blocks) {
		return false
	}
	for i := range old.text.blocks {
		if !c.extends(old.text.blocks[i], now.text.blocks[i], last && i == len(old.text.blocks)-1) {
			return false
		}
	}
	return true
}

// extends says whether the old statements are all in the new ones, in order.
func (c *comparison) extends(old, now []statement, last bool) bool {
	for len(old) > 0 && len(now) > 0 && c.equal(old[0], now[0]) {
		old, now = old[1:], now[1:]
	}
	if len(old) == 0 && len(now) == 0 {
		return true
	}
	// good[j]: old[i:] is in now[j:].
	good := make([]bool, len(now)+1)
	good[len(now)] = true
	for j := len(now) - 1; j >= 0; j-- {
		good[j] = good[j+1] && (c.harmless(now[j]) || last && !mentions(now[j], stops))
	}
	for i := len(old) - 1; i >= 0; i-- {
		next := make([]bool, len(now)+1)
		for j := len(now) - 1; j >= 0; j-- {
			if c.steps++; c.steps > maxSteps {
				return false
			}
			next[j] = good[j+1] && c.matches(old[i], now[j]) || next[j+1] && c.harmless(now[j])
		}
		good = next
	}
	return good[0]
}

func (c *comparison) matches(old, now statement) bool {
	c.steps += len(old.tokens) / 8
	if len(old.blocks) != len(now.blocks) || !slices.Equal(old.tokens, now.tokens) {
		return false
	}
	for i := range old.blocks {
		if !c.extends(old.blocks[i], now.blocks[i], false) {
			return false
		}
	}
	return true
}

func (c *comparison) equal(old, now statement) bool {
	return slices.Equal(old.tokens, now.tokens) && slices.EqualFunc(old.blocks, now.blocks, func(a, b []statement) bool {
		return slices.EqualFunc(a, b, c.equal)
	})
}

func (c *comparison) harmless(s statement) bool {
	return s.adds && !mentions(s, stops) && !mentions(s, replaces) &&
		!slices.ContainsFunc(s.binds, func(name string) bool { return c.known[name] })
}

func mentions(s statement, words map[string]bool) bool {
	return slices.ContainsFunc(s.tokens, func(token string) bool { return words[token] }) ||
		slices.ContainsFunc(s.blocks, func(block []statement) bool {
			return slices.ContainsFunc(block, func(s statement) bool { return mentions(s, words) })
		})
}

// wordsOf adds the words of a statement. A text that looks like one counts,
// because some tools look things up by it.
func wordsOf(s statement, words map[string]bool) {
	for _, token := range s.tokens {
		if text := strings.Trim(token, "\"'`"); isWord(text) {
			words[text] = true
		}
	}
	for _, block := range s.blocks {
		for _, inner := range block {
			wordsOf(inner, words)
		}
	}
}

// bareOf adds the words that are no part of another one, as b is in a.b.
func bareOf(s statement, words map[string]bool) {
	for i, token := range s.tokens {
		if isWord(token) && (i == 0 || s.tokens[i-1] != ".") {
			words[token] = true
		}
	}
	for _, block := range s.blocks {
		for _, inner := range block {
			bareOf(inner, words)
		}
	}
}

func isWord(text string) bool {
	first, _ := utf8.DecodeRuneInString(text)
	return (first == '_' || unicode.IsLetter(first)) &&
		!strings.ContainsFunc(text, func(r rune) bool {
			return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
		})
}

// allAdd says whether a block only has statements that add something.
func allAdd(block []statement) bool {
	return len(block) > 0 && !slices.ContainsFunc(block, func(s statement) bool { return !s.adds })
}
