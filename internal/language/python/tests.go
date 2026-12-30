package python

import (
	"encoding/json"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"tada/internal/language/code"
)

// reader reads the tests of pytest, also those that are written for unittest.
type reader struct{}

func (reader) Source(name string) bool { return strings.HasSuffix(name, ".py") }

func (reader) Needs(string) bool { return false }

var pythonTest = regexp.MustCompile(`(^|/)(test_[^/]*|[^/]*_test|conftest)\.py$`)

func (reader) Test(name string) bool { return pythonTest.MatchString(name) }

func isConftest(name string) bool { return path.Base(name) == "conftest.py" }

var pythonSettings = code.Set("pyproject.toml", "setup.cfg", "tox.ini", "pytest.ini", ".pytest.ini", "pytest.toml", ".pytest.toml")

func (reader) Setting(name string) bool { return pythonSettings[path.Base(name)] }

// Settings returns those of pytest. Names of new markers change no test.
func (reader) Settings(name string, content []byte) (string, error) {
	if content == nil {
		return "", nil
	}
	base := path.Base(name)
	if strings.HasSuffix(base, ".toml") {
		var all map[string]any
		if err := toml.Unmarshal(content, &all); err != nil {
			return "", err
		}
		found := all["pytest"]
		if base == "pyproject.toml" {
			tool, _ := all["tool"].(map[string]any)
			found = tool["pytest"]
		}
		if found == nil && base == "pyproject.toml" {
			return "", nil
		}
		options, _ := found.(map[string]any)
		delete(options, "markers")
		if inner, ok := options["ini_options"].(map[string]any); ok {
			delete(inner, "markers")
			if len(inner) == 0 {
				delete(options, "ini_options")
			}
		}
		if len(options) == 0 && base == "pyproject.toml" {
			return "", nil
		}
		text, err := json.Marshal(options)
		return string(text), err
	}
	section := "[pytest]"
	if base == "setup.cfg" {
		section = "[tool:pytest]"
	}
	// The file alone decides where the tests begin.
	found := ""
	if strings.HasSuffix(base, "pytest.ini") {
		found = "\n"
	}
	in, markers := false, false
	for l := range strings.Lines(strings.ReplaceAll(string(content), "\r", "\n")) {
		text := strings.TrimSpace(l)
		switch {
		case text == "" || text[0] == '#' || text[0] == ';':
			continue
		case text[0] == '[' && l[0] == '[':
			in = strings.HasPrefix(text, section)
			markers = false
			if in {
				found += text + "\n"
			}
			continue
		case l[0] != ' ' && l[0] != '\t':
			key, _, _ := strings.Cut(strings.ReplaceAll(text, ":", "="), "=")
			markers = strings.TrimSpace(key) == "markers"
		}
		if in && !markers {
			found += strings.Join(strings.Fields(text), " ") + "\n"
		}
	}
	return found, nil
}

// Sees follows names in a file, imports from another test file, and the fixtures
// of each conftest.py above.
func (reader) Sees(user, used *code.Unit, in *code.Side) bool {
	switch {
	case user.File == used.File:
		return !user.Imported // it means a name of another file
	case !user.Imported && isConftest(used.File) && code.Within(user.File, path.Dir(used.File)):
		return true
	}
	module := strings.TrimSuffix(path.Base(used.File), ".py")
	if module == "__init__" {
		module = path.Base(path.Dir(used.File))
	}
	return in.Imports[user.File][module]
}

func (reader) Hides(added, old *code.Unit) bool {
	if added.Within {
		return false
	}
	near := added.File == old.File || isConftest(added.File) && code.Within(old.File, path.Dir(added.File))
	for _, name := range added.Names {
		if near && added.Fixture && old.Params[name] || added.File == old.File && old.Bare[name] {
			return true
		}
	}
	return false
}

// hooks are names that pytest or unittest looks for in a file, and calls or
// reads for all of its tests.
var hooks = code.Set("pytestmark", "__test__", "collect_ignore", "collect_ignore_glob", "pytest_plugins", "setup_module", "teardown_module", "setup_function",
	"teardown_function", "setup", "teardown", "setUpModule", "tearDownModule", "load_tests", "__getattr__", "__path__", "__all__")

// ofClass are such names in a class.
var ofClass = code.Set("pytestmark", "__test__", "setup_method", "teardown_method", "setup_class", "teardown_class", "setup", "teardown", "setUp", "tearDown",
	"setUpClass", "tearDownClass", "asyncSetUp", "asyncTearDown", "run", "runTest", "__init__", "__new__", "__init_subclass__", "__getattr__", "__getattribute__",
	"__call__", "failureException", "assertEqual")

type pythonFile struct {
	name string
	// tables are names that only have rows to loop over.
	tables map[string]bool
	units  []*code.Unit
}

func (reader) Read(name string, content []byte) ([]*code.Unit, error) {
	lines, err := pythonLines(content)
	if err != nil {
		return nil, err
	}
	f := &pythonFile{name: name, tables: pythonTables(lines)}
	if !pythonTest.MatchString(name) || isConftest(name) {
		f.tables = nil // others can use them for something else
	}
	f.module(lines)
	for _, u := range f.units {
		u.File = name
		u.Key = name + "\x00" + u.Key
		u.Words, u.Bare = map[string]bool{}, map[string]bool{}
		if u.Params == nil {
			u.Params = map[string]bool{}
		}
		code.WordsOf(u.Text, u.Words)
		code.BareOf(u.Text, u.Bare)
		bound := map[string]bool{}
		boundIn(u.Text, bound)
		maps.DeleteFunc(u.Bare, func(word string, _ bool) bool { return bound[word] || u.Params[word] })
	}
	return f.units, nil
}

// all are the tests that a file is loaded for.
func (f *pythonFile) all() func(*code.Unit) bool {
	if isConftest(f.name) {
		return func(test *code.Unit) bool { return code.Within(test.File, path.Dir(f.name)) }
	}
	return func(test *code.Unit) bool { return test.File == f.name }
}

// place says where the units are that were made since there were n, unless they
// know it.
func (f *pythonFile) place(n, from, to int) {
	for _, u := range f.units[n:] {
		if u.At == (code.Span{}) {
			u.At = code.Span{From: from, To: to}
		}
	}
}

func (f *pythonFile) module(lines []*line) {
	var decorators [][]string
	from := -1 // where the decorators begin
	for _, l := range lines {
		first := l.tokens[0]
		if from < 0 {
			from = l.at[0].From
		}
		if first == "@" {
			decorators = append(decorators, l.tokens)
			continue
		}
		before := len(f.units)
		switch {
		case isDoc(l):
		case first == "import" || first == "from":
			f.imports(l)
		case definition(l) == "def":
			f.function(l, decorators, "", nil)
		case definition(l) == "class":
			f.class(l, decorators, "", 0)
		case first == "if" && (slices.Contains(l.tokens, "TYPE_CHECKING") && len(l.tokens) <= 5 || slices.Equal(l.tokens, []string{"if", "__name__", "==", `"__main__"`, ":"})):
			// Never true while tests run.
		default:
			made := f.statement(l)
			names := targets(l.tokens)
			for _, name := range names {
				u := &code.Unit{Key: name, Name: name, Names: []string{name}, Text: made}
				if hooks[name] || code.Mentions(made, code.Stops) {
					u.Concerns = f.all()
				}
				f.units = append(f.units, u)
			}
			if len(names) == 0 {
				f.units = append(f.units, &code.Unit{Key: strings.Join(l.tokens, " "), Text: made, Concerns: f.all()})
			}
		}
		f.place(before, from, l.end())
		decorators, from = nil, -1
	}
}

// isDoc says whether a line does nothing. A text with examples can be a test.
func isDoc(l *line) bool {
	return len(l.tokens) == 1 && (l.tokens[0] == "pass" || l.tokens[0] == "..." || strings.HasSuffix(l.tokens[0], `"`) && !strings.HasPrefix(strings.ToLower(l.tokens[0]), "f") && !strings.Contains(l.tokens[0], ">>>") ||
		strings.HasSuffix(l.tokens[0], "'") && !strings.HasPrefix(strings.ToLower(l.tokens[0]), "f") && !strings.Contains(l.tokens[0], ">>>"))
}

func definition(l *line) string {
	first := l.tokens[0]
	if first == "async" && len(l.tokens) > 1 {
		first = l.tokens[1]
	}
	if first == "def" || first == "class" {
		return first
	}
	return ""
}

func nameOf(l *line) string {
	at := 1
	if l.tokens[0] == "async" {
		at = 2
	}
	if at < len(l.tokens) {
		return l.tokens[at]
	}
	return ""
}

func (f *pythonFile) imports(l *line) {
	add := func(name string, tokens ...string) {
		u := &code.Unit{Key: name, Name: name, Names: []string{name}, Imported: true, Text: code.Statement{Tokens: tokens}}
		if name == "*" || hooks[name] {
			u.Key, u.Concerns = strings.Join(tokens, " "), f.all()
		}
		f.units = append(f.units, u)
	}
	if l.tokens[0] == "import" {
		for _, part := range parts(l.tokens[1:], ",") {
			if len(part) == 0 {
				continue
			}
			tokens := append([]string{"import"}, part...)
			if len(part) > 2 && part[len(part)-2] == "as" {
				add(part[len(part)-1], tokens...)
				continue
			}
			add(part[0], tokens...)
			if len(part) > 1 { // another module of the same package takes nothing away
				last := f.units[len(f.units)-1]
				last.Key, last.Within = strings.Join(tokens, " "), true
			}
		}
		return
	}
	at := slices.Index(l.tokens, "import")
	if at < 0 {
		return
	}
	from, names := l.tokens[:at+1], l.tokens[at+1:]
	if len(names) > 1 && names[0] == "(" {
		names = names[1 : len(names)-1]
	}
	for _, part := range parts(names, ",") {
		if len(part) > 0 {
			add(part[len(part)-1], slices.Concat(from, part)...)
		}
	}
}

// function adds a unit for a function of a module or a class. test overrides for
// which tests it counts if it is special.
func (f *pythonFile) function(l *line, decorators [][]string, in string, class func(*code.Unit) bool) {
	name := nameOf(l)
	u := &code.Unit{Key: in + name, Name: in + name, Names: []string{name}, Params: params(l.tokens)}
	u.Test = strings.HasPrefix(name, "test")
	u.Open = u.Test
	for _, d := range decorators {
		u.Fixture = u.Fixture || slices.Contains(d, "fixture")
		if slices.Contains(d, "usefixtures") {
			for _, token := range d {
				u.Params[strings.Trim(token, `"'`)] = true
			}
		}
	}
	scope, special := f.all(), hooks
	if class != nil {
		scope, special = class, ofClass
	}
	if special[name] || strings.HasPrefix(name, "pytest_") || u.Fixture && isAutouse(decorators) {
		u.Test, u.Concerns = false, scope
	}
	if u.Fixture { // a fixture can have another name
		u.Test = false
		for _, d := range decorators {
			if at := slices.Index(d, "name"); at > 0 && at+2 < len(d) && d[at+1] == "=" {
				u.Names = append(u.Names, strings.Trim(d[at+2], `"'`))
			}
		}
	}
	u.Text = f.defined(l, decorators)
	f.units = append(f.units, u)
}

func isAutouse(decorators [][]string) bool {
	return slices.ContainsFunc(decorators, func(d []string) bool {
		at := slices.Index(d, "autouse")
		return at >= 0 && (at+2 >= len(d) || d[at+2] != "False")
	})
}

// defined is a definition with its decorators.
func (f *pythonFile) defined(l *line, decorators [][]string) code.Statement {
	var made code.Statement
	for _, d := range decorators {
		one := f.head(d)
		made.Tokens, made.Blocks = append(append(made.Tokens, one.Tokens...), "\n"), append(made.Blocks, one.Blocks...)
	}
	made.Tokens = append(append(made.Tokens, l.tokens...), code.Hole)
	made.Blocks = append(made.Blocks, f.block(l.children))
	return made
}

// class adds a unit for each test of a class, and one for the rest of it.
func (f *pythonFile) class(l *line, decorators [][]string, in string, depth int) {
	name := in + nameOf(l)
	concerns := func(test *code.Unit) bool { return test.File == f.name && strings.HasPrefix(test.Name, name+"::") }
	var rest []code.Statement
	var above [][]string
	from := len(f.units)
	begins := -1
	for _, member := range l.children {
		if begins < 0 {
			begins = member.at[0].From
		}
		if member.tokens[0] == "@" {
			above = append(above, member.tokens)
			continue
		}
		before := len(f.units)
		called := nameOf(member)
		switch {
		case isDoc(member):
		case definition(member) == "def" && strings.HasPrefix(called, "test") && !slices.ContainsFunc(above, func(d []string) bool { return slices.Contains(d, "fixture") }):
			f.function(member, above, name+"::", concerns)
		case definition(member) == "class" && depth < 10:
			f.class(member, above, name+"::", depth+1)
		default:
			var one code.Statement
			if definition(member) == "" {
				one = f.statement(member)
			} else {
				one = f.defined(member, above)
				one.Adds, one.Binds = !isAutouse(above), []string{called}
			}
			one.Adds = one.Adds && !slices.ContainsFunc(one.Binds, func(name string) bool { return ofClass[name] })
			rest = append(rest, one)
		}
		f.place(before, begins, member.end())
		above, begins = nil, -1
	}
	u := &code.Unit{Key: name, Name: name, Names: []string{nameOf(l)}, Concerns: concerns, Also: map[string]bool{}}
	for _, inner := range f.units[from:] {
		code.WordsOf(inner.Text, u.Also)
	}
	for _, d := range decorators {
		u.Text.Tokens = append(append(u.Text.Tokens, d...), "\n")
	}
	u.Text.Tokens = append(append(u.Text.Tokens, l.tokens...), code.Hole)
	u.Text.Blocks = [][]code.Statement{rest}
	f.units = append(f.units, u)
}

func (f *pythonFile) block(lines []*line) []code.Statement {
	all := make([]code.Statement, 0, len(lines))
	var decorators [][]string
	for i, l := range lines {
		if l.tokens[0] == "@" {
			decorators = append(decorators, l.tokens)
			continue
		}
		if definition(l) != "" {
			one := f.defined(l, decorators)
			one.Adds, one.Binds = len(decorators) == 0, []string{nameOf(l)}
			all = append(all, one)
			decorators = nil
			continue
		}
		if l.tokens[0] != "pass" && (i > 0 || !isDoc(l)) {
			all = append(all, f.statement(l))
		}
	}
	return all
}

func (f *pythonFile) statement(l *line) code.Statement {
	made := f.head(l.tokens)
	first := l.tokens[0]
	if len(l.children) == 0 {
		switch names := targets(l.tokens); {
		case first == "assert":
			made.Adds = !slices.Contains(l.tokens, ":=")
		case first == "import" || first == "from":
			made.Adds = true
			for i, token := range l.tokens {
				if code.IsWord(token) && (i+1 == len(l.tokens) || l.tokens[i+1] == "," || l.tokens[i+1] == ")") {
					made.Binds = append(made.Binds, token)
				}
			}
			made.Adds = !slices.Contains(l.tokens, "*")
		case first == "self" && len(l.tokens) > 3 && strings.HasPrefix(l.tokens[2], "assert"):
			made.Adds = true
		case len(names) > 0:
			made.Adds, made.Binds = !slices.Contains(l.tokens, ":="), names
		}
		return made
	}
	inner := f.block(l.children)
	made.Tokens, made.Blocks = append(made.Tokens, code.Hole), append(made.Blocks, inner)
	switch {
	case slices.Contains(l.tokens, ":="):
	case first == "with":
		// The only thing in it is what must fail.
		made.Adds = slices.Equal(l.tokens[1:min(5, len(l.tokens))], []string{"pytest", ".", "raises", "("}) && len(inner) == 1
		if at := slices.Index(l.tokens, "as"); at > 0 {
			made.Binds = append(made.Binds, l.tokens[at+1])
		}
	case first == "if":
		made.Adds = code.AllAdd(inner)
	case first == "for":
		made.Adds = code.AllAdd(inner)
		for _, token := range l.tokens[1:max(1, slices.Index(l.tokens, "in"))] {
			if code.IsWord(token) {
				made.Binds = append(made.Binds, token)
			}
		}
	}
	if made.Adds {
		for _, s := range inner {
			made.Binds = append(made.Binds, s.Binds...)
		}
	}
	return made
}

// targets returns the names that a line gives a value, if it does nothing else.
func targets(tokens []string) []string {
	at := slices.Index(tokens, "=")
	if colon := slices.Index(tokens, ":"); colon == 1 { // with a type
		if at < 0 {
			at = len(tokens)
		}
		tokens, at = slices.Concat(tokens[:1], tokens[at:]), 1
	}
	if at < 1 {
		return nil
	}
	var names []string
	for i, token := range tokens[:at] {
		switch {
		case i%2 == 0 && code.IsWord(token) && !keywords[token]:
			names = append(names, token)
		case i%2 == 1 && token == ",":
		default:
			return nil
		}
	}
	// In a = b = c there are more of them.
	if len(parts(tokens[at:], "=")) > 2 {
		return nil
	}
	return names
}

func params(tokens []string) map[string]bool {
	found := map[string]bool{}
	from := slices.Index(tokens, "(")
	if from < 0 {
		return found
	}
	end := closing(tokens, from)
	if end < 0 {
		return found
	}
	for _, part := range parts(tokens[from+1:end], ",") {
		for _, token := range part {
			if code.IsWord(token) {
				found[token] = true
				break
			}
		}
	}
	return found
}

// boundIn adds the names that a text binds itself, as far as it shows.
func boundIn(s code.Statement, bound map[string]bool) {
	for i, token := range s.Tokens {
		if !code.IsWord(token) {
			continue
		}
		next := ""
		if i+1 < len(s.Tokens) {
			next = s.Tokens[i+1]
		}
		if next == "=" || next == ":=" || i > 0 && s.Tokens[i-1] == "as" {
			bound[token] = true
		}
	}
	for i, token := range s.Tokens {
		if token == "for" {
			for _, name := range s.Tokens[i+1:] {
				if name == "in" {
					break
				}
				bound[name] = true
			}
		}
	}
	for _, name := range s.Binds {
		bound[name] = true
	}
	for _, block := range s.Blocks {
		for _, inner := range block {
			boundIn(inner, bound)
		}
	}
}

// head makes a statement of tokens, with a block for the rows of each table.
func (f *pythonFile) head(tokens []string) code.Statement {
	var made code.Statement
	from := 0
	rows := func(open int) {
		end := closing(tokens, open)
		if end < 0 || open < from {
			return
		}
		inner := []code.Statement{}
		for _, row := range parts(tokens[open+1:end], ",") {
			if len(row) > 0 {
				inner = append(inner, code.Statement{Tokens: row, Adds: row[0] != "*" && !slices.Contains(row, "for")})
			}
		}
		made.Tokens = append(append(made.Tokens, tokens[from:open+1]...), code.Hole)
		made.Blocks = append(made.Blocks, inner)
		from = end
	}
	if tokens[0] == "for" {
		if at := slices.Index(tokens, "in"); at > 0 && isTableAt(tokens, at+1) && closing(tokens, at+1) == len(tokens)-2 {
			rows(at + 1)
		}
	}
	if at := slices.Index(tokens, "="); at > 0 && f.tables[tokens[0]] && isTableAt(tokens, at+1) && closing(tokens, at+1) == len(tokens)-1 {
		rows(at + 1)
	}
	for i, token := range tokens {
		if token != "parametrize" || i+1 >= len(tokens) || tokens[i+1] != "(" {
			continue
		}
		at := i + 2
		end := closing(tokens, i+1)
		if end < 0 {
			break
		}
		for n, part := range parts(tokens[at:end], ",") {
			if n == 1 && isTableAt(part, 0) && closing(part, 0) == len(part)-1 {
				rows(at)
			}
			if len(part) > 2 && part[1] == "=" && (part[0] == "argvalues" || part[0] == "ids") && isTableAt(part, 2) && closing(part, 2) == len(part)-1 {
				rows(at + 2)
			}
			at += len(part) + 1
		}
	}
	made.Tokens = append(made.Tokens, tokens[from:]...)
	return made
}

func isTableAt(tokens []string, at int) bool {
	return at < len(tokens) && (tokens[at] == "[" || tokens[at] == "(")
}

// pythonTables finds the names of a file that are given rows once, and then only
// used to loop over them or for the parameters of a test.
func pythonTables(lines []*line) map[string]bool {
	defined, uses, loops := map[string]int{}, map[string]int{}, map[string]int{}
	var look func([]*line)
	look = func(lines []*line) {
		for _, l := range lines {
			for i, token := range l.tokens {
				if code.IsWord(token) && (i == 0 || l.tokens[i-1] != ".") {
					uses[token]++
				}
				if token == "parametrize" && i+1 < len(l.tokens) {
					if end := closing(l.tokens, i+1); end > 0 {
						if all := parts(l.tokens[i+2:end], ","); len(all) > 1 && len(all[1]) == 1 {
							loops[all[1][0]]++
						}
					}
				}
			}
			if n := len(l.tokens); l.tokens[0] == "for" && n > 4 && l.tokens[n-3] == "in" {
				loops[l.tokens[n-2]]++
			}
			if names := targets(l.tokens); len(names) == 1 {
				defined[names[0]]++
			}
			look(l.children)
		}
	}
	look(lines)
	found := map[string]bool{}
	for name, n := range loops {
		found[name] = defined[name] == 1 && uses[name] == n+1
	}
	return found
}
