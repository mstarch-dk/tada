package python

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"tada/internal/language/code"
)

func (reader) NamesIn(content []byte) map[string]bool {
	all := map[string]bool{}
	lines, err := pythonLines(content)
	if err != nil {
		for _, word := range words.FindAllString(string(content), -1) {
			all[word] = true
		}
		return all
	}
	eachLine(lines, func(l *line) {
		code.WordsOf(code.Statement{Tokens: l.tokens}, all)
		for _, token := range l.tokens {
			if text := strings.TrimLeft(token, "rRbBfFtT"); text != token && (strings.HasPrefix(text, `"`) || strings.HasPrefix(text, "'")) { // it can have code in it
				for _, word := range words.FindAllString(text, -1) {
					all[word] = true
				}
			}
		}
	})
	return all
}

var words = regexp.MustCompile(`[\p{L}_][\p{L}\p{N}\p{M}_]*`)

func eachLine(lines []*line, do func(*line)) {
	for _, l := range lines {
		do(l)
		eachLine(l.children, do)
	}
}

func (reader) Declares(name string, content []byte) ([]code.Declared, error) {
	lines, err := pythonLines(content)
	if err != nil {
		return nil, err
	}
	var all []code.Declared
	add := func(kind, in, called string) {
		if code.IsWord(called) {
			all = append(all, code.Declared{Thing: code.Thing{Where: name, In: in, Name: called}, Kind: kind})
		}
	}
	for _, l := range lines {
		switch definition(l) {
		case "def":
			add("def", "", nameOf(l))
		case "class":
			add("class", "", nameOf(l))
			all = append(all, membersOf(name, l)...)
		default:
			for _, called := range targets(l.tokens) {
				add("value", "", called)
			}
		}
	}
	return all, nil
}

// membersOf returns what a class declares, also what its methods give to self.
func membersOf(file string, class *line) (all []code.Declared) {
	add := func(kind, called string) {
		if code.IsWord(called) {
			all = append(all, code.Declared{Thing: code.Thing{Where: file, In: nameOf(class), Name: called}, Kind: kind})
		}
	}
	for _, member := range class.children {
		switch definition(member) {
		case "def":
			add("def", nameOf(member))
			eachLine(member.children, func(inner *line) {
				if t := inner.tokens; len(t) > 3 && t[0] == "self" && t[1] == "." && (t[3] == "=" || t[3] == ":") {
					add("value", t[2])
				}
			})
		case "":
			for _, called := range fields(member.tokens) {
				add("value", called)
			}
		}
	}
	return all
}

// fields are the names that a line of a class makes, also without a value.
func fields(tokens []string) []string {
	if len(tokens) > 2 && tokens[1] == ":" && code.IsWord(tokens[0]) && !keywords[tokens[0]] {
		return tokens[:1]
	}
	return targets(tokens)
}

// pySource is one file of Python with what its names mean.
type pySource struct {
	name  string
	lines []*line
	top   *pyScope
}

// pyScope has everything that gives a name a meaning in a module, a function or
// the body of a class. A name with several meanings has none that is known.
type pyScope struct {
	source *pySource
	// around is the module, for a function or a class.
	around *pyScope
	// class is the one of a method, and self the name of its first parameter.
	class *line
	self  string
	names map[string][]pyMeaning
}

// pyMeaning of a name. It has one of these fields, or none if nobody knows.
type pyMeaning struct {
	defined *line    // a function or a class
	value   []string // what is assigned
	module  string   // an import
	member  string   // of the module
	fixture bool     // a parameter of a test or a fixture
	of      []string // its type, as written
	level   int      // the dots of a relative import
}

func newScope(s *pySource, around *pyScope, lines []*line) *pyScope {
	scope := &pyScope{source: s, around: around, names: map[string][]pyMeaning{}}
	scope.read(lines, true)
	return scope
}

func (s *pyScope) mean(name string, m pyMeaning) { s.names[name] = append(s.names[name], m) }

// read adds what lines bind. What is not sure gets a meaning that is not known,
// so that nobody takes the name for something else.
func (s *pyScope) read(lines []*line, sure bool) { //nolint:gocognit // a case for each kind of statement
	for _, l := range lines {
		first := l.tokens[0]
		switch {
		case definition(l) != "":
			m := pyMeaning{defined: l}
			if !sure {
				m = pyMeaning{}
			}
			s.mean(nameOf(l), m)
			if s.around != nil { // what is bound in there can look the same as here
				for name := range params(l.tokens) {
					s.mean(name, pyMeaning{})
				}
				s.read(l.children, false)
			}
			continue
		case first == "import" || first == "from":
			for name, m := range importsOf(l) {
				if !sure {
					m = pyMeaning{}
				}
				s.mean(name, m)
			}
			continue
		}
		names := targets(l.tokens)
		if at := slices.Index(l.tokens, "="); len(names) == 1 && at > 0 && sure {
			s.mean(names[0], pyMeaning{value: l.tokens[at+1:]})
			names = nil
		}
		for _, name := range names {
			s.mean(name, pyMeaning{})
		}
		if at := slices.Index(l.tokens, "="); at > 0 && len(targets(l.tokens)) == 0 && !slices.ContainsFunc(l.tokens[:at], func(t string) bool { return t == "(" || t == "." }) {
			for _, name := range l.tokens[:at] { // such as a, *b = c or a = b = c
				if code.IsWord(name) {
					s.mean(name, pyMeaning{})
				}
			}
		}
		for i, token := range l.tokens {
			switch {
			case token == ":=" && i > 0:
				s.mean(l.tokens[i-1], pyMeaning{})
			case token == "as" && i+1 < len(l.tokens):
				for _, name := range l.tokens[i+1:] {
					if name == ":" || name == "with" {
						break
					}
					if code.IsWord(name) {
						s.mean(name, pyMeaning{})
					}
				}
			case token == "for" || token == "lambda":
				for _, name := range l.tokens[i+1:] {
					if name == "in" || name == ":" {
						break
					}
					if code.IsWord(name) {
						s.mean(name, pyMeaning{})
					}
				}
			case token == "global" || token == "nonlocal" || token == "del" || token == "case":
				for _, name := range l.tokens[i+1:] {
					if code.IsWord(name) {
						s.mean(name, pyMeaning{})
					}
				}
			}
		}
		s.read(l.children, false)
	}
}

func importsOf(l *line) map[string]pyMeaning {
	found := map[string]pyMeaning{}
	if l.tokens[0] == "import" {
		for _, part := range parts(l.tokens[1:], ",") {
			if n := len(part); n > 2 && part[n-2] == "as" {
				found[part[n-1]] = pyMeaning{module: strings.Join(part[:n-2], "")}
			} else if n > 0 {
				found[part[0]] = pyMeaning{module: part[0]}
			}
		}
		return found
	}
	at := slices.Index(l.tokens, "import")
	if at < 1 {
		return found
	}
	from := strings.Join(l.tokens[1:at], "")
	module := strings.TrimLeft(from, ".")
	names := l.tokens[at+1:]
	if len(names) > 1 && names[0] == "(" {
		names = names[1 : len(names)-1]
	}
	for _, part := range parts(names, ",") {
		if len(part) > 0 {
			found[part[len(part)-1]] = pyMeaning{module: module, member: part[0], level: len(from) - len(module)}
		}
	}
	return found
}

// pyValue is what an expression is, if it comes from the product.
type pyValue struct {
	kind  pyKind
	file  string // of a module, a class or a function
	class string // of an instance, a class or a method
	name  string // of a function
	// inTest is a function of a test file.
	inTest *line
	scope  *pyScope
}

type pyKind int

const (
	pyUnknown pyKind = iota
	pyModule
	pyClass
	pyInstance
	pyFunction
	pyTestFunction
	pyPackage // a directory without a file of its own
)

type pyProgram struct {
	product map[string]*pySource
	tests   map[string]*pySource
	// roots are directories from which Python can load modules.
	roots []string
	steps int
	// known are the modules that moduleAt found.
	known map[string]pyValue
}

// maxLookups ends the search for the meaning of one name.
const maxLookups = 1000

// Uses follows the names of the tests by the rules of the language, without
// running anything. Python can do more than that, so a place that needs more is
// left out. The comparison then says that the test changed.
func (reader) Uses(product, tests map[string][]byte, wanted map[string]bool) []code.Use {
	p := &pyProgram{product: map[string]*pySource{}, tests: map[string]*pySource{}, known: map[string]pyValue{}}
	roots := map[string]bool{".": true, "src": true}
	for name := range product {
		if pythonSettings[path.Base(name)] || path.Base(name) == "setup.py" {
			roots[path.Dir(name)], roots[path.Join(path.Dir(name), "src")] = true, true
		}
	}
	p.roots = slices.Sorted(maps.Keys(roots))
	load := func(from map[string][]byte, to map[string]*pySource) {
		for name, content := range from {
			if !(reader{}).Source(name) {
				continue
			}
			if lines, err := pythonLines(content); err == nil {
				s := &pySource{name: name, lines: lines}
				s.top = newScope(s, nil, lines)
				to[name] = s
			}
		}
	}
	load(product, p.product)
	load(tests, p.tests)
	var all []code.Use
	for _, name := range slices.Sorted(maps.Keys(p.tests)) {
		s := p.tests[name]
		v := pyVisitor{pyProgram: p, wanted: wanted, all: &all}
		v.visit(s.lines, s.top, nil)
	}
	return all
}

type pyVisitor struct {
	*pyProgram
	wanted map[string]bool
	all    *[]code.Use
}

// visit looks at the lines of a scope, and at those of functions in it.
func (v pyVisitor) visit(lines []*line, scope *pyScope, class *line) {
	for _, l := range lines {
		v.line(l, scope)
		switch definition(l) {
		case "class":
			inner := newScope(scope.source, scope.source.top, l.children)
			v.visit(l.children, inner, l)
		case "def":
			if scope.around != nil && class == nil { // in a function: one scope for all of it
				v.visit(l.children, scope, nil)
				continue
			}
			v.visit(l.children, function(scope.source, l, class), nil)
		default:
			v.visit(l.children, scope, class)
		}
	}
}

// function returns the scope of a function of a module or a class.
func function(s *pySource, l, class *line) *pyScope {
	scope := newScope(s, s.top, l.children)
	scope.class = class
	from := slices.Index(l.tokens, "(")
	end := -1
	if from >= 0 {
		end = closing(l.tokens, from)
	}
	if end < 0 {
		return scope
	}
	for i, part := range parts(l.tokens[from+1:end], ",") {
		if len(part) == 0 || !code.IsWord(part[0]) {
			for _, token := range part {
				if code.IsWord(token) {
					scope.mean(token, pyMeaning{})
				}
			}
			continue
		}
		if i == 0 && class != nil {
			scope.self = part[0]
			continue
		}
		m := pyMeaning{fixture: len(part) == 1}
		if len(part) > 2 && part[1] == ":" {
			m = pyMeaning{fixture: true, of: part[2:]}
			if equal := slices.Index(part, "="); equal > 0 {
				m = pyMeaning{of: part[2:equal]}
			}
		}
		scope.mean(part[0], m)
	}
	return scope
}

// line finds the uses in one line.
func (v pyVisitor) line(l *line, scope *pyScope) {
	for i, token := range l.tokens {
		if !v.wanted[token] {
			continue
		}
		v.steps = 0
		var found *code.Thing
		first := l.tokens[0]
		switch {
		case first == "from":
			at := slices.Index(l.tokens, "import")
			if at > 0 && i > at && l.tokens[i-1] != "as" {
				from := strings.Join(l.tokens[1:at], "")
				module := strings.TrimLeft(from, ".")
				found = v.member(v.module(scope.source.name, module, len(from)-len(module)), token)
			}
		case first == "import":
		case i > 0 && l.tokens[i-1] == ".":
			if from := startOf(l.tokens, i-1); from >= 0 {
				found = v.member(v.value(l.tokens[from:i-1], scope), token)
			}
		case i+1 < len(l.tokens) && l.tokens[i+1] == "=" && definition(l) == "" && openerOf(l.tokens, i) > 0:
			// The name of a field in Order(total=1).
			open := openerOf(l.tokens, i)
			if from := startOf(l.tokens, open); from >= 0 && l.tokens[open] == "(" {
				if of := v.value(l.tokens[from:open], scope); of.kind == pyClass {
					if t := v.member(of, token); t != nil && v.isValue(*t) {
						found = t
					}
				}
			}
		case i > 0 && (l.tokens[i-1] == "def" || l.tokens[i-1] == "class"):
		default:
			if m, in := v.meaning(token, scope); m != nil && m.member == token {
				found = v.member(v.module(in.source.name, m.module, m.level), token)
			}
		}
		if found != nil {
			*v.all = append(*v.all, code.Use{Thing: *found, File: scope.source.name, At: l.at[i]})
		}
	}
}

func (p *pyProgram) isValue(t code.Thing) bool {
	c := p.classOf(t.Where, t.In)
	return c != nil && slices.ContainsFunc(c.children, func(member *line) bool { return slices.Contains(fields(member.tokens), t.Name) })
}

// meaning looks up a name, and says in which scope it was found. A name that has
// several meanings has none.
func (p *pyProgram) meaning(name string, scope *pyScope) (*pyMeaning, *pyScope) {
	for s := scope; s != nil; s = s.around {
		if all, ok := s.names[name]; ok {
			if len(all) == 1 {
				return &all[0], s
			}
			return nil, nil
		}
		if name == s.self {
			return nil, nil
		}
	}
	return nil, nil
}

// startOf returns where the expression begins that ends before a place, such as
// that of a.b(c) before the dot in a.b(c).d. It is negative if it is no such row
// of names, calls and dots.
func startOf(tokens []string, end int) int {
	at := end - 1
	for at >= 0 {
		if tokens[at] == ")" {
			depth := 0
			for ; at >= 0; at-- {
				switch tokens[at] {
				case ")", "]", "}":
					depth++
				case "(", "[", "{":
					depth--
				}
				if depth == 0 {
					break
				}
			}
			if at--; at < 0 || !code.IsWord(tokens[at]) {
				return -1
			}
		}
		if !code.IsWord(tokens[at]) || keywords[tokens[at]] {
			return -1
		}
		if at == 0 || tokens[at-1] != "." {
			return at
		}
		at -= 2
	}
	return -1
}

// openerOf returns the bracket around a place, or a negative number.
func openerOf(tokens []string, at int) int {
	depth := 0
	for i := at - 1; i >= 0; i-- {
		switch tokens[i] {
		case ")", "]", "}":
			depth++
		case "(", "[", "{":
			if depth == 0 {
				return i
			}
			depth--
		}
	}
	return -1
}

// value follows a row of names, calls and dots.
func (p *pyProgram) value(tokens []string, scope *pyScope) pyValue {
	if p.steps++; p.steps > maxLookups || len(tokens) == 0 || !code.IsWord(tokens[0]) || scope == nil {
		return pyValue{}
	}
	at := 1
	var is pyValue
	if tokens[0] == scope.self && scope.self != "" && len(scope.names[scope.self]) == 0 {
		if len(tokens) < 3 || tokens[1] != "." {
			return pyValue{}
		}
		is, at = p.ofSelf(tokens[2], scope), 3
	} else {
		is = p.named(tokens[0], scope)
	}
	for at < len(tokens) && is.kind != pyUnknown {
		switch {
		case tokens[at] == "." && at+1 < len(tokens):
			is = p.attribute(is, tokens[at+1])
			at += 2
		case tokens[at] == "(":
			end := closing(tokens, at)
			if end < 0 {
				return pyValue{}
			}
			is, at = p.call(is), end+1
		default:
			return pyValue{}
		}
	}
	return is
}

// ofSelf finds the only value that a class of tests gives an attribute.
func (p *pyProgram) ofSelf(name string, scope *pyScope) pyValue {
	if scope.class == nil {
		return pyValue{}
	}
	var values []pyValue
	for _, member := range scope.class.children {
		if definition(member) != "def" {
			if slices.Contains(fields(member.tokens), name) {
				values = append(values, pyValue{})
			}
			continue
		}
		inner := function(scope.source, member, scope.class)
		eachLine(member.children, func(l *line) {
			if t := l.tokens; len(t) > 4 && t[0] == inner.self && t[1] == "." && t[2] == name && t[3] == "=" {
				values = append(values, p.value(t[4:], inner))
			} else if len(t) > 3 && t[1] == "." && t[2] == name && t[0] == inner.self && slices.Contains(t, "=") && t[3] != "(" && t[3] != "." {
				values = append(values, pyValue{})
			}
		})
	}
	if len(values) == 1 {
		return values[0]
	}
	return pyValue{}
}

func (p *pyProgram) named(name string, scope *pyScope) pyValue {
	m, in := p.meaning(name, scope)
	switch {
	case m == nil:
		return pyValue{}
	case m.defined != nil:
		return p.definedAs(m.defined, in)
	case m.member != "":
		module := p.module(in.source.name, m.module, m.level)
		if is := p.attribute(module, m.member); is.kind != pyUnknown {
			return is
		}
		if module.kind == pyUnknown { // another file of the tests
			if other := p.testModule(in.source.name, m.module, m.level); other != nil {
				return p.named(m.member, other.top)
			}
		}
	case m.module != "":
		return p.module(in.source.name, m.module, 0)
	case len(m.value) > 0:
		return p.value(m.value, in)
	case len(m.of) > 0:
		if is := p.value(m.of, in.source.top); is.kind == pyClass {
			is.kind = pyInstance
			return is
		}
	case m.fixture:
		return p.fixture(name, in)
	}
	return pyValue{}
}

func (p *pyProgram) definedAs(l *line, in *pyScope) pyValue {
	_, isTest := p.tests[in.source.name]
	switch {
	case definition(l) == "class" && !isTest:
		return pyValue{kind: pyClass, file: in.source.name, class: nameOf(l)}
	case definition(l) == "def" && !isTest:
		return pyValue{kind: pyFunction, file: in.source.name, name: nameOf(l)}
	case definition(l) == "def":
		return pyValue{kind: pyTestFunction, inTest: l, scope: in}
	}
	return pyValue{}
}

// fixture returns what the nearest fixture with this name gives.
func (p *pyProgram) fixture(name string, scope *pyScope) pyValue {
	file := scope.source.name
	in := func(s *pySource, lines []*line, class *line) (pyValue, bool) {
		decorated := false
		for _, l := range lines {
			if l.tokens[0] == "@" {
				decorated = decorated || slices.Contains(l.tokens, "fixture")
				continue
			}
			if decorated && definition(l) == "def" && nameOf(l) == name {
				return p.result(l, function(s, l, class)), true
			}
			decorated = false
		}
		return pyValue{}, false
	}
	if scope.class != nil {
		if is, ok := in(scope.source, scope.class.children, scope.class); ok {
			return is
		}
	}
	if is, ok := in(scope.source, scope.source.lines, nil); ok {
		return is
	}
	for directory := path.Dir(file); ; directory = path.Dir(directory) {
		if s := p.tests[path.Join(directory, "conftest.py")]; s != nil && s.name != file {
			if is, ok := in(s, s.lines, nil); ok {
				return is
			}
		}
		if directory == "." || directory == "/" {
			return pyValue{}
		}
	}
}

// result is what a function of a test gives, if it does so in one place.
func (p *pyProgram) result(l *line, scope *pyScope) pyValue {
	var values [][]string
	eachLine(l.children, func(inner *line) {
		if first := inner.tokens[0]; first == "return" || first == "yield" {
			values = append(values, inner.tokens[1:])
		} else if slices.Contains(inner.tokens, "yield") || definition(inner) != "" {
			values = append(values, nil, nil)
		}
	})
	if len(values) != 1 {
		return pyValue{}
	}
	return p.value(values[0], scope)
}

func (p *pyProgram) call(is pyValue) pyValue {
	switch is.kind {
	case pyClass:
		is.kind = pyInstance
		return is
	case pyTestFunction:
		return p.result(is.inTest, function(is.scope.source, is.inTest, nil))
	case pyFunction:
		return p.annotated(is)
	}
	return pyValue{}
}

// annotated is what a function of the product says that it returns.
func (p *pyProgram) annotated(is pyValue) pyValue {
	s := p.product[is.file]
	lines := s.lines
	if is.class != "" {
		c := p.classOf(is.file, is.class)
		if c == nil {
			return pyValue{}
		}
		lines = c.children
	}
	for _, l := range lines {
		if definition(l) != "def" || nameOf(l) != is.name {
			continue
		}
		at := slices.Index(l.tokens, "->")
		if at < 0 || at+1 >= len(l.tokens) {
			return pyValue{}
		}
		of := slices.Clone(l.tokens[at+1 : len(l.tokens)-1])
		if len(of) == 1 {
			of[0] = strings.Trim(of[0], `"'`)
		}
		if made := p.value(of, s.top); made.kind == pyClass {
			made.kind = pyInstance
			return made
		}
		return pyValue{}
	}
	return pyValue{}
}

// attribute returns what a.name is.
func (p *pyProgram) attribute(of pyValue, name string) pyValue {
	if of.kind == pyPackage {
		return p.moduleAt(of.file + "/" + name)
	}
	t := p.member(of, name)
	if t == nil {
		if of.kind == pyModule && path.Base(of.file) == "__init__.py" {
			return p.moduleAt(path.Join(path.Dir(of.file), name))
		}
		return pyValue{}
	}
	s := p.product[t.Where]
	if t.In != "" {
		if c := p.classOf(t.Where, t.In); c != nil && !p.isValue(*t) && of.kind != pyModule {
			// A property is no function, so nobody knows what a call of it is.
			decorated := false
			for _, member := range c.children {
				if member.tokens[0] == "@" {
					decorated = decorated || !slices.Contains(member.tokens, "classmethod") && !slices.Contains(member.tokens, "staticmethod")
					continue
				}
				if definition(member) == "def" && nameOf(member) == name && !decorated {
					return pyValue{kind: pyFunction, file: t.Where, class: t.In, name: name}
				}
				decorated = false
			}
		}
		return pyValue{}
	}
	if m, in := p.meaning(name, s.top); m != nil && m.defined != nil {
		return p.definedAs(m.defined, in)
	} else if m != nil && len(m.value) > 0 {
		return p.value(m.value, in)
	}
	return pyValue{}
}

// member returns the thing that a name means in a module, a class or an instance
// of the product.
func (p *pyProgram) member(of pyValue, name string) *code.Thing {
	if p.steps++; p.steps > maxLookups {
		return nil
	}
	switch of.kind {
	case pyModule:
		m, in := p.meaning(name, p.product[of.file].top)
		switch {
		case m == nil:
		case m.member != "": // from another module of the product, perhaps with another name
			return p.member(p.module(in.source.name, m.module, m.level), m.member)
		case m.module == "" && (m.defined != nil || len(m.value) > 0):
			return &code.Thing{Where: of.file, In: "", Name: name}
		}
	case pyClass, pyInstance:
		c := p.classOf(of.file, of.class)
		if c == nil {
			return nil
		}
		if slices.ContainsFunc(membersOf(of.file, c), func(d code.Declared) bool { return d.Name == name }) {
			return &code.Thing{Where: of.file, In: of.class, Name: name}
		}
		// Then the classes above it, in their order. One from outside can have the
		// name too.
		at := slices.Index(c.tokens, "(")
		if at < 0 {
			return nil
		}
		for _, base := range parts(c.tokens[at+1:max(at+1, closing(c.tokens, at))], ",") {
			above := p.value(base, p.product[of.file].top)
			if above.kind != pyClass {
				return nil
			}
			if t := p.member(above, name); t != nil {
				return t
			}
		}
	}
	return nil
}

func (p *pyProgram) classOf(file, name string) *line {
	s := p.product[file]
	if s == nil {
		return nil
	}
	if all := s.top.names[name]; len(all) == 1 && all[0].defined != nil && definition(all[0].defined) == "class" {
		return all[0].defined
	}
	return nil
}

// module finds a module of the product.
func (p *pyProgram) module(from, name string, level int) pyValue {
	name = strings.ReplaceAll(name, ".", "/")
	if level > 0 {
		directory := path.Dir(from)
		for range level - 1 {
			directory = path.Dir(directory)
		}
		return p.moduleAt(path.Join(directory, name))
	}
	for _, root := range p.roots {
		if is := p.moduleAt(path.Join(root, name)); is.kind == pyModule || is.kind == pyPackage {
			return is
		}
	}
	return pyValue{}
}

func (p *pyProgram) moduleAt(name string) pyValue {
	is, ok := p.known[name]
	if !ok {
		is = p.find(name)
		p.known[name] = is
	}
	return is
}

func (p *pyProgram) find(name string) pyValue {
	for _, file := range []string{name + "/__init__.py", name + ".py"} {
		if p.product[file] != nil {
			return pyValue{kind: pyModule, file: file}
		}
	}
	for file := range p.product {
		if strings.HasPrefix(file, name+"/") {
			return pyValue{kind: pyPackage, file: name}
		}
	}
	return pyValue{}
}

func (p *pyProgram) testModule(from, name string, level int) *pySource {
	name = strings.ReplaceAll(name, ".", "/")
	places := append(slices.Clone(p.roots), path.Dir(from)) // pytest adds the directory of the file
	if level > 0 {
		directory := path.Dir(from)
		for range level - 1 {
			directory = path.Dir(directory)
		}
		places = []string{directory}
	}
	for _, place := range places {
		for _, file := range []string{path.Join(place, name) + ".py", path.Join(place, name, "__init__.py")} {
			if s := p.tests[file]; s != nil {
				return s
			}
		}
	}
	return nil
}

// Without puts "pass" in the place of the units. An import keeps its other names.
func (reader) Without(content []byte, units []*code.Unit, out map[*code.Unit]bool) []byte {
	kept := map[code.Span][]string{}
	for _, u := range units {
		if u.Imported && !out[u] {
			kept[u.At] = append(kept[u.At], strings.Join(u.Text.Tokens, " "))
		}
	}
	var cut []code.Replacement
	for _, u := range units {
		if out[u] {
			text := "pass"
			if len(kept[u.At]) > 0 {
				text = strings.Join(kept[u.At], "; ")
			}
			cut = append(cut, code.Replacement{Span: u.At, Text: text})
		}
	}
	// The outer one first, where one is in another.
	slices.SortStableFunc(cut, func(a, b code.Replacement) int { return b.To - a.To })
	return code.Replace(content, cut)
}
