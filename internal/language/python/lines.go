package python

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"tada/internal/language/code"
)

// line of Python with everything that belongs to it, and what is indented below.
type line struct {
	tokens   []string
	at       []code.Span // of each token
	children []*line
}

func (l *line) end() int {
	if n := len(l.children); n > 0 {
		return l.children[n-1].end()
	}
	return l.at[len(l.at)-1].To
}

var (
	coding    = regexp.MustCompile(`^[ \t\f]*#.*?coding[:=][ \t]*([-\w.]+)`)
	number    = regexp.MustCompile(`^(?:0[xXoObB][0-9a-fA-F_]+|(?:[0-9][0-9_]*)?\.?[0-9_]*(?:[eE][+-]?[0-9_]+)?[jJ]?)`)
	operators = []string{"**=", "//=", ">>=", "<<=", "...", "**", "//", ">>", "<<", "<=", ">=", "==", "!=", "->", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "@=", ":="}
	keywords  = code.Set("False", "None", "True", "and", "as", "assert", "async", "await", "break", "class", "continue", "def", "del", "elif", "else", "except", "finally",
		"for", "from", "global", "if", "import", "in", "is", "lambda", "nonlocal", "not", "or", "pass", "raise", "return", "try", "while", "with", "yield", "match", "case")
	compounds = code.Set("if", "elif", "else", "while", "for", "try", "except", "finally", "with", "def", "class", "async")
)

// maxDepth of blocks and of brackets. Python itself ends at 100 and 200.
const maxDepth = 200

// indented is a line before the blocks are known. The two widths count a tab as
// up to eight and as one, as Python does.
type indented struct {
	wide, narrow int
	tokens       []string
	at           []code.Span
}

func (l *indented) add(token string, from, to int) {
	l.tokens, l.at = append(l.tokens, token), append(l.at, code.Span{From: from, To: to})
}

// pythonLines reads a file as Python does, without its meaning. An error says
// that Python would refuse the file, or that this reader does not know better.
func pythonLines(content []byte) ([]*line, error) {
	if !utf8.Valid(content) || slices.Contains(content, 0) {
		return nil, errors.New("it is not UTF-8")
	}
	text := strings.TrimPrefix(string(content), "\ufeff")
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	for i, first := range strings.SplitN(text, "\n", 3) {
		if i == 2 {
			break
		}
		// In another encoding, the bytes can be another program.
		if found := coding.FindStringSubmatch(first); found != nil && !slices.Contains([]string{"utf-8", "utf8", "utf_8", "ascii", "us-ascii"}, strings.ToLower(found[1])) {
			return nil, fmt.Errorf("it has the encoding %s", found[1])
		}
	}
	r := pythonReader{text: text, places: placesOf(content, text)}
	for r.at < len(r.text) {
		if err := r.line(); err != nil {
			return nil, err
		}
	}
	position := 0
	all, err := blocksOf(r.lines, &position, 0)
	if err == nil && position < len(r.lines) {
		err = errors.New("its indentation is wrong")
	}
	return all, err
}

type pythonReader struct {
	text string
	// places of the bytes of text in the file. Nil: they are the same.
	places []int
	at     int
	lines  []indented
}

// placesOf says where in a file the bytes of its text are, which has one kind of
// line end and no mark at its start.
func placesOf(content []byte, text string) []int {
	if len(content) == len(text) {
		return nil
	}
	places := make([]int, 0, len(text)+1)
	at := 0
	if bytes.HasPrefix(content, []byte("\ufeff")) {
		at = len("\ufeff")
	}
	for range len(text) {
		if content[at] == '\r' && at+1 < len(content) && content[at+1] == '\n' {
			at++
		}
		places = append(places, at)
		at++
	}
	return append(places, len(content))
}

func (r *pythonReader) place(at int) int {
	if r.places == nil {
		return at
	}
	return r.places[at]
}

// opened is a bracket that is not closed yet.
type opened struct {
	bracket string
	commas  int
	// follows a value: a call, a definition or an index.
	follows bool
}

func (r *pythonReader) line() error { //nolint:gocognit // a case for each kind of character
	var made indented
	for ; r.at < len(r.text); r.at++ {
		switch r.text[r.at] {
		case ' ':
			made.wide, made.narrow = made.wide+1, made.narrow+1
			continue
		case '\t':
			made.wide, made.narrow = (made.wide/8+1)*8, made.narrow+1
			continue
		case '\f':
			made.wide, made.narrow = 0, 0
			continue
		}
		break
	}
	var open []opened
	add := func(token string, from int) { made.add(token, r.place(from), r.place(r.at)) }
	for r.at < len(r.text) {
		from := r.at
		rest := r.text[r.at:]
		c, size := utf8.DecodeRuneInString(rest)
		last := ""
		if len(made.tokens) > 0 {
			last = made.tokens[len(made.tokens)-1]
		}
		switch {
		case c == '\n':
			r.at++
			if len(open) > 0 {
				continue
			}
			if len(made.tokens) > 0 {
				r.lines = append(r.lines, made)
			}
			return nil
		case c == ' ' || c == '\t' || c == '\f':
			r.at++
		case c == '#':
			if end := strings.IndexByte(rest, '\n'); end >= 0 {
				r.at += end
			} else {
				r.at = len(r.text)
			}
		case strings.HasPrefix(rest, "\\\n"):
			r.at += 2
		case c == '"' || c == '\'':
			token, err := pythonString(rest, "")
			if err != nil {
				return err
			}
			r.at += len(token)
			add(sameQuotes(token), from)
		case c == '_' || unicode.IsLetter(c) || unicode.Is(unicode.Other_ID_Start, c) || unicode.Is(unicode.Nl, c):
			end := strings.IndexFunc(rest, func(c rune) bool {
				return c != '_' && !unicode.In(c, unicode.Letter, unicode.Nd, unicode.Mn, unicode.Mc, unicode.Nl, unicode.Pc, unicode.Other_ID_Start, unicode.Other_ID_Continue)
			})
			if end < 0 {
				end = len(rest)
			}
			word := rest[:end]
			if end < len(rest) && (rest[end] == '"' || rest[end] == '\'') && isPrefix(word) {
				token, err := pythonString(rest[end:], strings.ToLower(word))
				if err != nil {
					return err
				}
				r.at += end + len(token)
				add(strings.ToLower(word)+token, from)
				continue
			}
			r.at += end
			add(norm.NFKC.String(word), from) // as Python compares names
		case c >= '0' && c <= '9' || c == '.' && len(rest) > 1 && rest[1] >= '0' && rest[1] <= '9':
			token := number.FindString(rest)
			if token == "" {
				return errors.New("it has a number that cannot be read")
			}
			r.at += len(token)
			add(token, from)
		default:
			token := rest[:size]
			for _, operator := range operators {
				if strings.HasPrefix(rest, operator) {
					token = operator
					break
				}
			}
			if !strings.Contains("()[]{}:,;.@=+-*/%&|^~<>", token) && !slices.Contains(operators, token) && token != "!" {
				return fmt.Errorf("it has %q in its code", token)
			}
			r.at += len(token)
			switch token {
			case "(", "[", "{":
				if len(open) > maxDepth {
					return errors.New("it has too many brackets in each other")
				}
				open = append(open, opened{bracket: token, follows: last == ")" || last == "]" || last == "}" || code.IsWord(last) && !keywords[last]})
			case ",":
				if len(open) > 0 {
					open[len(open)-1].commas++
				}
			case ")", "]", "}":
				if len(open) == 0 || !slices.Contains([]string{"()", "[]", "{}"}, open[len(open)-1].bracket+token) {
					return errors.New("its brackets do not match")
				}
				o := open[len(open)-1]
				open = open[:len(open)-1]
				// A formatter adds and removes the last comma. In (a,) and x[a,] it
				// makes a tuple.
				if last == "," && (o.commas > 1 || o.bracket == "{" || o.bracket == "[" && !o.follows || o.bracket == "(" && o.follows) {
					made.tokens, made.at = made.tokens[:len(made.tokens)-1], made.at[:len(made.at)-1]
				}
			}
			add(token, from)
		}
	}
	if len(open) > 0 {
		return errors.New("its brackets do not match")
	}
	if len(made.tokens) > 0 {
		r.lines = append(r.lines, made)
	}
	return nil
}

func isPrefix(word string) bool {
	return slices.Contains([]string{"r", "b", "u", "f", "t", "br", "rb", "fr", "rf", "tr", "rt"}, strings.ToLower(word))
}

// pythonString returns the text at the start with its quotes. In an f-string,
// code in braces can have texts of its own.
func pythonString(text, prefix string) (string, error) {
	return pythonStringIn(text, prefix, 0)
}

func pythonStringIn(text, prefix string, depth int) (string, error) {
	unended := errors.New("it has a text without an end")
	if depth > 10 {
		return "", errors.New("it has too many texts in each other")
	}
	quote := text[:1]
	if strings.HasPrefix(text, strings.Repeat(quote, 3)) {
		quote = text[:3]
	}
	formatted := strings.ContainsAny(prefix, "ft")
	// kinds of the brackets of an f-string: code, or the format after a colon.
	var inside []byte
	for at := len(quote); at < len(text); {
		code := len(inside) > 0 && inside[len(inside)-1] != ':'
		switch c := text[at]; {
		case !code && strings.HasPrefix(text[at:], quote):
			if len(inside) > 0 {
				return "", unended
			}
			return text[:at+len(quote)], nil
		case !code && c == '\\' && at+1 < len(text):
			at += 2
			continue
		case c == '\n' && len(quote) == 1 && !code:
			return "", unended
		case !formatted:
		case !code && c == '{':
			if len(inside) == 0 && strings.HasPrefix(text[at:], "{{") {
				at++
			} else {
				inside = append(inside, '{')
			}
		case !code && c == '}':
			if len(inside) > 0 { // the format and the code before it
				inside = inside[:len(inside)-2]
			}
		case !code:
		case c == '#':
			return "", errors.New("it has a comment in a text")
		case c == '"' || c == '\'':
			start := at
			for start > 0 && (text[start-1] == '_' || unicode.IsLetter(rune(text[start-1])) || unicode.IsDigit(rune(text[start-1]))) {
				start--
			}
			inner := ""
			if isPrefix(text[start:at]) {
				inner = strings.ToLower(text[start:at])
			}
			token, err := pythonStringIn(text[at:], inner, depth+1)
			if err != nil {
				return "", err
			}
			at += len(token)
			continue
		case c == '(' || c == '[' || c == '{':
			inside = append(inside, '(')
		case c == ')' || c == ']' || c == '}':
			inside = inside[:len(inside)-1]
		case c == ':' && inside[len(inside)-1] == '{':
			inside = append(inside, ':')
		}
		at++
		if len(inside) > maxDepth {
			return "", errors.New("it has too many brackets in each other")
		}
	}
	return "", unended
}

// sameQuotes writes a simple text with double quotes, as a formatter does.
func sameQuotes(token string) string {
	inner := token[1 : len(token)-1]
	if token[0] == '\'' && !strings.HasPrefix(token, "'''") && !strings.ContainsAny(inner, "\"\\") {
		return `"` + inner + `"`
	}
	return token
}

// blocksOf makes the lines of one block, and those below them.
func blocksOf(lines []indented, at *int, depth int) ([]*line, error) {
	wrong := errors.New("its indentation is wrong")
	if depth > maxDepth {
		return nil, errors.New("it has too many blocks in each other")
	}
	if *at >= len(lines) {
		return nil, nil
	}
	first := lines[*at]
	if depth == 0 && first.wide != 0 {
		return nil, wrong
	}
	var all []*line
	for *at < len(lines) {
		now := lines[*at]
		if (now.wide > first.wide) != (now.narrow > first.narrow) || (now.wide < first.wide) != (now.narrow < first.narrow) {
			return nil, wrong
		}
		switch {
		case now.wide < first.wide:
			return all, nil
		case now.wide > first.wide:
			if len(all) == 0 {
				return nil, wrong
			}
			above := all[len(all)-1]
			if len(above.children) > 0 || above.tokens[len(above.tokens)-1] != ":" {
				return nil, wrong
			}
			below, err := blocksOf(lines, at, depth+1)
			if err != nil {
				return nil, err
			}
			above.children = below
			if *at < len(lines) && lines[*at].wide > first.wide {
				return nil, wrong
			}
		default:
			*at++
			all = append(all, simple(now.tokens, now.at)...)
		}
	}
	return all, nil
}

// simple splits a line such as "a; b" or "if x: a; b".
func simple(tokens []string, at []code.Span) []*line {
	if compounds[tokens[0]] {
		if colon := headEnd(tokens); colon >= 0 {
			made := &line{tokens: tokens[:colon+1], at: at[:colon+1]}
			if rest := tokens[colon+1:]; len(rest) > 0 {
				made.children = split(rest, at[colon+1:])
			}
			return []*line{made}
		}
	}
	return split(tokens, at)
}

func split(tokens []string, at []code.Span) []*line {
	var all []*line
	from := 0
	for _, part := range parts(tokens, ";") {
		if len(part) > 0 {
			all = append(all, &line{tokens: part, at: at[from : from+len(part)]})
		}
		from += len(part) + 1
	}
	return all
}

// headEnd finds the colon after which the block of a statement begins.
func headEnd(tokens []string) int {
	depth, lambdas := 0, 0
	for i, token := range tokens {
		switch token {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
		case "lambda":
			if depth == 0 {
				lambdas++
			}
		case ":":
			if depth > 0 {
				continue
			}
			if lambdas == 0 {
				return i
			}
			lambdas--
		}
	}
	return -1
}

// parts splits tokens at a separator that is in no bracket.
func parts(tokens []string, separator string) [][]string {
	var all [][]string
	depth, from := 0, 0
	for i, token := range tokens {
		switch token {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
		case separator:
			if depth == 0 {
				all = append(all, tokens[from:i])
				from = i + 1
			}
		}
	}
	return append(all, tokens[from:])
}

// closing returns the place of the bracket that ends the one at a place.
func closing(tokens []string, at int) int {
	depth := 0
	for i := at; i < len(tokens); i++ {
		switch tokens[i] {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}
