package code

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Statement in the code of a test, in any language.
type Statement struct {
	// Tokens without those of the blocks. Comments and the layout are left out.
	Tokens []string
	Blocks [][]Statement
	// Adds: the statement can come between others without weakening them, if
	// nothing before used the names that it binds. An assertion does.
	Adds  bool
	Binds []string
}

// Hole is in the tokens where a block was.
const Hole = "\x00block"

// Stops are words that end or leave out a test.
var Stops = Set("skip", "Skip", "Skipf", "SkipNow", "skipif", "skipIf", "skipUnless", "SkipTest", "importorskip", "xfail", "expectedFailure",
	"exit", "_exit", "Exit", "Goexit", "quit", "abort", "kill", "SystemExit", "KeyboardInterrupt")

// Replaces are words that change what comes after them.
var Replaces = Set("monkeypatch", "mock", "mocker", "Mock", "MagicMock", "patch", "setattr", "delattr", "setitem", "setenv", "Setenv", "Chdir",
	"exec", "eval", "globals", "locals", "vars", "__setattr__", "__dict__", "sys")

// Later are words of a test in which something runs after its last statement.
var Later = Set("Parallel", "Cleanup", "defer", "go", "addCleanup", "addfinalizer", "yield")

func Mentions(s Statement, words map[string]bool) bool {
	return slices.ContainsFunc(s.Tokens, func(token string) bool { return words[token] }) ||
		slices.ContainsFunc(s.Blocks, func(block []Statement) bool {
			return slices.ContainsFunc(block, func(s Statement) bool { return Mentions(s, words) })
		})
}

// WordsOf adds the words of a statement. A text that looks like one counts,
// because some tools look things up by it.
func WordsOf(s Statement, words map[string]bool) {
	for _, token := range s.Tokens {
		if text := strings.Trim(token, "\"'`"); IsWord(text) {
			words[text] = true
		}
	}
	for _, block := range s.Blocks {
		for _, inner := range block {
			WordsOf(inner, words)
		}
	}
}

// BareOf adds the words that are no part of another one, as b is in a.b.
func BareOf(s Statement, words map[string]bool) {
	for i, token := range s.Tokens {
		if IsWord(token) && (i == 0 || s.Tokens[i-1] != ".") {
			words[token] = true
		}
	}
	for _, block := range s.Blocks {
		for _, inner := range block {
			BareOf(inner, words)
		}
	}
}

func IsWord(text string) bool {
	first, _ := utf8.DecodeRuneInString(text)
	return (first == '_' || unicode.IsLetter(first)) &&
		!strings.ContainsFunc(text, func(r rune) bool {
			return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
		})
}

// AllAdd says whether a block only has statements that add something.
func AllAdd(block []Statement) bool {
	return len(block) > 0 && !slices.ContainsFunc(block, func(s Statement) bool { return !s.Adds })
}
