package integrity

import (
	"encoding/json"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// python reads the tests of pytest, also those that are written for unittest.
type python struct{}

func (python) source(name string) bool { return strings.HasSuffix(name, ".py") }

var pythonTest = regexp.MustCompile(`(^|/)(test_[^/]*|[^/]*_test|conftest)\.py$`)

func (python) test(name string) bool { return pythonTest.MatchString(name) }

func isConftest(name string) bool { return path.Base(name) == "conftest.py" }

var pythonSettings = set("pyproject.toml", "setup.cfg", "tox.ini", "pytest.ini", ".pytest.ini", "pytest.toml", ".pytest.toml")

func (python) setting(name string) bool { return pythonSettings[path.Base(name)] }

// settings returns those of pytest. Names of new markers change no test.
func (python) settings(name string, content []byte) (string, error) {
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

// sees follows names in a file, imports from another test file, and the fixtures
// of each conftest.py above.
func (python) sees(user, used *unit, in *side) bool {
	switch {
	case user.file == used.file:
		return !user.imported // it means a name of another file
	case !user.imported && isConftest(used.file) && within(user.file, path.Dir(used.file)):
		return true
	}
	module := strings.TrimSuffix(path.Base(used.file), ".py")
	if module == "__init__" {
		module = path.Base(path.Dir(used.file))
	}
	return in.imports[user.file][module]
}

func (python) hides(added, old *unit) bool {
	if added.within {
		return false
	}
	near := added.file == old.file || isConftest(added.file) && within(old.file, path.Dir(added.file))
	for _, name := range added.names {
		if near && added.fixture && old.params[name] || added.file == old.file && old.bare[name] {
			return true
		}
	}
	return false
}

// hooks are names that pytest or unittest looks for in a file, and calls or
// reads for all of its tests.
var hooks = set("pytestmark", "__test__", "collect_ignore", "collect_ignore_glob", "pytest_plugins", "setup_module", "teardown_module", "setup_function",
	"teardown_function", "setup", "teardown", "setUpModule", "tearDownModule", "load_tests", "__getattr__", "__path__", "__all__")

// ofClass are such names in a class.
var ofClass = set("pytestmark", "__test__", "setup_method", "teardown_method", "setup_class", "teardown_class", "setup", "teardown", "setUp", "tearDown",
	"setUpClass", "tearDownClass", "asyncSetUp", "asyncTearDown", "run", "runTest", "__init__", "__new__", "__init_subclass__", "__getattr__", "__getattribute__",
	"__call__", "failureException", "assertEqual")

type pythonFile struct {
	name string
	// tables are names that only have rows to loop over.
	tables map[string]bool
	units  []*unit
}

func (python) read(name string, content []byte) ([]*unit, error) {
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
		u.file = name
		u.key = name + "\x00" + u.key
		u.words, u.bare = map[string]bool{}, map[string]bool{}
		if u.params == nil {
			u.params = map[string]bool{}
		}
		wordsOf(u.text, u.words)
		bareOf(u.text, u.bare)
		bound := map[string]bool{}
		boundIn(u.text, bound)
		maps.DeleteFunc(u.bare, func(word string, _ bool) bool { return bound[word] || u.params[word] })
	}
	return f.units, nil
}

// all are the tests that a file is loaded for.
func (f *pythonFile) all() func(*unit) bool {
	if isConftest(f.name) {
		return func(test *unit) bool { return within(test.file, path.Dir(f.name)) }
	}
	return func(test *unit) bool { return test.file == f.name }
}

// place says where the units are that were made since there were n, unless they
// know it.
func (f *pythonFile) place(n, from, to int) {
	for _, u := range f.units[n:] {
		if u.at == (span{}) {
			u.at = span{from, to}
		}
	}
}

func (f *pythonFile) module(lines []*line) {
	var decorators [][]string
	from := -1 // where the decorators begin
	for _, l := range lines {
		first := l.tokens[0]
		if from < 0 {
			from = l.at[0].from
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
				u := &unit{key: name, name: name, names: []string{name}, text: made}
				if hooks[name] || mentions(made, stops) {
					u.concerns = f.all()
				}
				f.units = append(f.units, u)
			}
			if len(names) == 0 {
				f.units = append(f.units, &unit{key: strings.Join(l.tokens, " "), text: made, concerns: f.all()})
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
		u := &unit{key: name, name: name, names: []string{name}, imported: true, text: statement{tokens: tokens}}
		if name == "*" || hooks[name] {
			u.key, u.concerns = strings.Join(tokens, " "), f.all()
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
				last.key, last.within = strings.Join(tokens, " "), true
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
func (f *pythonFile) function(l *line, decorators [][]string, in string, class func(*unit) bool) {
	name := nameOf(l)
	u := &unit{key: in + name, name: in + name, names: []string{name}, params: params(l.tokens)}
	u.test = strings.HasPrefix(name, "test")
	u.open = u.test
	for _, d := range decorators {
		u.fixture = u.fixture || slices.Contains(d, "fixture")
		if slices.Contains(d, "usefixtures") {
			for _, token := range d {
				u.params[strings.Trim(token, `"'`)] = true
			}
		}
	}
	scope, special := f.all(), hooks
	if class != nil {
		scope, special = class, ofClass
	}
	if special[name] || strings.HasPrefix(name, "pytest_") || u.fixture && isAutouse(decorators) {
		u.test, u.concerns = false, scope
	}
	if u.fixture { // a fixture can have another name
		u.test = false
		for _, d := range decorators {
			if at := slices.Index(d, "name"); at > 0 && at+2 < len(d) && d[at+1] == "=" {
				u.names = append(u.names, strings.Trim(d[at+2], `"'`))
			}
		}
	}
	u.text = f.defined(l, decorators)
	f.units = append(f.units, u)
}

func isAutouse(decorators [][]string) bool {
	return slices.ContainsFunc(decorators, func(d []string) bool {
		at := slices.Index(d, "autouse")
		return at >= 0 && (at+2 >= len(d) || d[at+2] != "False")
	})
}

// defined is a definition with its decorators.
func (f *pythonFile) defined(l *line, decorators [][]string) statement {
	var made statement
	for _, d := range decorators {
		one := f.head(d)
		made.tokens, made.blocks = append(append(made.tokens, one.tokens...), "\n"), append(made.blocks, one.blocks...)
	}
	made.tokens = append(append(made.tokens, l.tokens...), hole)
	made.blocks = append(made.blocks, f.block(l.children))
	return made
}

// class adds a unit for each test of a class, and one for the rest of it.
func (f *pythonFile) class(l *line, decorators [][]string, in string, depth int) {
	name := in + nameOf(l)
	concerns := func(test *unit) bool { return test.file == f.name && strings.HasPrefix(test.name, name+"::") }
	var rest []statement
	var above [][]string
	from := len(f.units)
	begins := -1
	for _, member := range l.children {
		if begins < 0 {
			begins = member.at[0].from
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
			var one statement
			if definition(member) == "" {
				one = f.statement(member)
			} else {
				one = f.defined(member, above)
				one.adds, one.binds = !isAutouse(above), []string{called}
			}
			one.adds = one.adds && !slices.ContainsFunc(one.binds, func(name string) bool { return ofClass[name] })
			rest = append(rest, one)
		}
		f.place(before, begins, member.end())
		above, begins = nil, -1
	}
	u := &unit{key: name, name: name, names: []string{nameOf(l)}, concerns: concerns, also: map[string]bool{}}
	for _, inner := range f.units[from:] {
		wordsOf(inner.text, u.also)
	}
	for _, d := range decorators {
		u.text.tokens = append(append(u.text.tokens, d...), "\n")
	}
	u.text.tokens = append(append(u.text.tokens, l.tokens...), hole)
	u.text.blocks = [][]statement{rest}
	f.units = append(f.units, u)
}

func (f *pythonFile) block(lines []*line) []statement {
	all := make([]statement, 0, len(lines))
	var decorators [][]string
	for i, l := range lines {
		if l.tokens[0] == "@" {
			decorators = append(decorators, l.tokens)
			continue
		}
		if definition(l) != "" {
			one := f.defined(l, decorators)
			one.adds, one.binds = len(decorators) == 0, []string{nameOf(l)}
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

func (f *pythonFile) statement(l *line) statement {
	made := f.head(l.tokens)
	first := l.tokens[0]
	if len(l.children) == 0 {
		switch names := targets(l.tokens); {
		case first == "assert":
			made.adds = !slices.Contains(l.tokens, ":=")
		case first == "import" || first == "from":
			made.adds = true
			for i, token := range l.tokens {
				if isWord(token) && (i+1 == len(l.tokens) || l.tokens[i+1] == "," || l.tokens[i+1] == ")") {
					made.binds = append(made.binds, token)
				}
			}
			made.adds = !slices.Contains(l.tokens, "*")
		case first == "self" && len(l.tokens) > 3 && strings.HasPrefix(l.tokens[2], "assert"):
			made.adds = true
		case len(names) > 0:
			made.adds, made.binds = !slices.Contains(l.tokens, ":="), names
		}
		return made
	}
	inner := f.block(l.children)
	made.tokens, made.blocks = append(made.tokens, hole), append(made.blocks, inner)
	switch {
	case slices.Contains(l.tokens, ":="):
	case first == "with":
		// The only thing in it is what must fail.
		made.adds = slices.Equal(l.tokens[1:min(5, len(l.tokens))], []string{"pytest", ".", "raises", "("}) && len(inner) == 1
		if at := slices.Index(l.tokens, "as"); at > 0 {
			made.binds = append(made.binds, l.tokens[at+1])
		}
	case first == "if":
		made.adds = allAdd(inner)
	case first == "for":
		made.adds = allAdd(inner)
		for _, token := range l.tokens[1:max(1, slices.Index(l.tokens, "in"))] {
			if isWord(token) {
				made.binds = append(made.binds, token)
			}
		}
	}
	if made.adds {
		for _, s := range inner {
			made.binds = append(made.binds, s.binds...)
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
		case i%2 == 0 && isWord(token) && !keywords[token]:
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
			if isWord(token) {
				found[token] = true
				break
			}
		}
	}
	return found
}

// boundIn adds the names that a text binds itself, as far as it shows.
func boundIn(s statement, bound map[string]bool) {
	for i, token := range s.tokens {
		if !isWord(token) {
			continue
		}
		next := ""
		if i+1 < len(s.tokens) {
			next = s.tokens[i+1]
		}
		if next == "=" || next == ":=" || i > 0 && s.tokens[i-1] == "as" {
			bound[token] = true
		}
	}
	for i, token := range s.tokens {
		if token == "for" {
			for _, name := range s.tokens[i+1:] {
				if name == "in" {
					break
				}
				bound[name] = true
			}
		}
	}
	for _, name := range s.binds {
		bound[name] = true
	}
	for _, block := range s.blocks {
		for _, inner := range block {
			boundIn(inner, bound)
		}
	}
}

// head makes a statement of tokens, with a block for the rows of each table.
func (f *pythonFile) head(tokens []string) statement {
	var made statement
	from := 0
	rows := func(open int) {
		end := closing(tokens, open)
		if end < 0 || open < from {
			return
		}
		inner := []statement{}
		for _, row := range parts(tokens[open+1:end], ",") {
			if len(row) > 0 {
				inner = append(inner, statement{tokens: row, adds: row[0] != "*" && !slices.Contains(row, "for")})
			}
		}
		made.tokens = append(append(made.tokens, tokens[from:open+1]...), hole)
		made.blocks = append(made.blocks, inner)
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
	made.tokens = append(made.tokens, tokens[from:]...)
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
				if isWord(token) && (i == 0 || l.tokens[i-1] != ".") {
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
