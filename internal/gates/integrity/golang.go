package integrity

import (
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// golang reads the tests of Go with the parser of Go itself.
type golang struct{}

func (golang) source(name string) bool { return strings.HasSuffix(name, ".go") }

func (golang) test(name string) bool { return strings.HasSuffix(name, "_test.go") }

// A module in a directory takes its tests out of those of the module around it.
func (golang) setting(name string) bool { return strings.HasSuffix(name, "/go.mod") }

func (golang) settings(_ string, content []byte) (string, error) {
	if content == nil {
		return "", nil
	}
	return "a module of its own", nil
}

// sees: the tests of a directory make one program.
func (golang) sees(user, used *unit, _ *side) bool { return path.Dir(user.file) == path.Dir(used.file) }

// hides: a new name in a package can only cover one of the language.
func (golang) hides(added, old *unit) bool {
	return path.Dir(added.file) == path.Dir(old.file) &&
		slices.ContainsFunc(added.names, func(name string) bool { return types.Universe.Lookup(name) != nil && old.bare[name] })
}

// goFile is a file while it is read.
type goFile struct {
	*token.FileSet
	name    string
	parsed  *ast.File
	tokens  []string
	offsets []int
	base    int
	// condition says when the file is a part of the package.
	condition string
	imports   map[string]string // paths by name
	around    string            // imports that have no name
}

// systems are the endings of file names that make a file belong to some systems.
var systems = set("aix", "android", "darwin", "dragonfly", "freebsd", "hurd", "illumos", "ios", "js", "linux", "nacl", "netbsd", "openbsd", "plan9",
	"solaris", "wasip1", "windows", "zos", "386", "amd64", "arm", "arm64", "loong64", "mips", "mips64", "mips64le", "mipsle", "ppc64", "ppc64le", "riscv64",
	"s390x", "wasm", "amd64p32", "armbe", "arm64be", "ppc", "riscv", "s390", "sparc", "sparc64")

var version = regexp.MustCompile(`[/.]v[0-9]+$`)

func (golang) read(name string, content []byte) ([]*unit, error) {
	if !utf8.Valid(content) {
		return nil, fmt.Errorf("%s is not UTF-8", name)
	}
	f := &goFile{FileSet: token.NewFileSet(), name: name, imports: map[string]string{}}
	var err error
	if f.parsed, err = parser.ParseFile(f.FileSet, name, content, parser.ParseComments|parser.SkipObjectResolution); err != nil {
		return nil, err
	}
	f.base = f.File(f.parsed.FileStart).Base()
	f.scan(content)
	f.conditions()
	for _, i := range f.parsed.Imports {
		target, _ := strconv.Unquote(i.Path.Value)
		if i.Name != nil && (i.Name.Name == "." || i.Name.Name == "_") {
			f.around += i.Name.Name + target + "\n"
		}
		for _, name := range namesOfImport(i) {
			f.imports[name] = target
		}
	}
	var units []*unit
	for _, declaration := range f.parsed.Decls {
		switch d := declaration.(type) {
		case *ast.FuncDecl:
			units = append(units, f.function(d))
		case *ast.GenDecl:
			units = append(units, f.general(d)...)
		}
	}
	for _, u := range units {
		u.file = name
		u.key = path.Dir(name) + "\x00" + f.parsed.Name.Name + "\x00" + u.key
		u.words, u.bare = map[string]bool{}, map[string]bool{}
		wordsOf(u.text, u.words)
		bareOf(u.text, u.bare)
		// What a name means depends on the imports of the file.
		used := []string{f.condition, f.around}
		for word := range u.words {
			if target, ok := f.imports[word]; ok {
				used = append(used, word+"="+target)
			}
		}
		slices.Sort(used)
		u.text.tokens = append(u.text.tokens, used...)
	}
	return units, nil
}

// namesOfImport are those by which a file can use an import.
func namesOfImport(i *ast.ImportSpec) []string {
	switch {
	case i.Name == nil:
		// The name of a package is in the package. These are what it can be.
		target, _ := strconv.Unquote(i.Path.Value)
		return strings.FieldsFunc(path.Base(version.ReplaceAllString(target, "")), func(r rune) bool { return r == '.' || r == '-' })
	case i.Name.Name == "." || i.Name.Name == "_":
		return nil
	}
	return []string{i.Name.Name}
}

// scan makes the tokens, without what gofmt can add or remove.
func (f *goFile) scan(content []byte) {
	var s scanner.Scanner
	file := token.NewFileSet().AddFile("", 1, len(content))
	s.Init(file, content, func(token.Position, string) {}, 0)
	for {
		at, kind, text := s.Scan()
		if kind == token.EOF {
			return
		}
		if text == "" || kind == token.SEMICOLON {
			text = kind.String()
		}
		if last := len(f.tokens) - 1; last >= 0 && (kind == token.RPAREN || kind == token.RBRACK || kind == token.RBRACE) && (f.tokens[last] == "," || f.tokens[last] == ";") {
			f.tokens, f.offsets = f.tokens[:last], f.offsets[:last]
		}
		f.tokens, f.offsets = append(f.tokens, text), append(f.offsets, int(at)-1)
	}
}

func (f *goFile) conditions() {
	for _, group := range f.parsed.Comments {
		for _, comment := range group.List {
			if constraint.IsGoBuild(comment.Text) || constraint.IsPlusBuild(comment.Text) {
				f.condition += strings.Join(strings.Fields(comment.Text), " ") + "\n"
			}
		}
		if group.End() > f.parsed.Package {
			break
		}
	}
	parts := strings.Split(strings.TrimSuffix(path.Base(f.name), "_test.go"), "_")
	for _, part := range parts[1:] {
		if systems[part] {
			f.condition += part + "\n"
		}
	}
	// The tool of Go does not look at these at all.
	for part := range strings.SplitSeq(f.name, "/") {
		if strings.HasPrefix(part, "_") || strings.HasPrefix(part, ".") {
			f.condition += "never\n"
		}
	}
}

// between returns the tokens of a range.
func (f *goFile) between(from, to token.Pos) []string {
	first, _ := slices.BinarySearch(f.offsets, int(from)-f.base)
	last, _ := slices.BinarySearch(f.offsets, int(to)-f.base)
	if last < first {
		last = first
	}
	return f.tokens[first:last]
}

func (f *goFile) function(d *ast.FuncDecl) *unit {
	u := &unit{key: d.Name.Name, name: d.Name.Name, names: []string{d.Name.Name}}
	name := d.Name.Name
	if d.Recv != nil && len(d.Recv.List) > 0 {
		if of := receiver(d); of != "" { // who has a value of the type has named it, or what gave it
			u.name, u.names = of+"."+name, []string{of}
		}
		u.key = u.name
	}
	u.test = isGoTest(name)
	u.open = u.test
	if d.Recv == nil && (name == "init" || name == "TestMain") {
		u.test, u.open, u.names = false, false, nil
		u.concerns = f.neighbours()
	}
	end := d.End()
	if d.Body != nil {
		end = d.Body.Lbrace
		u.text.blocks = [][]statement{f.statements(d.Body.List, tables(d.Body))}
	}
	u.text.tokens = slices.Clone(f.between(d.Pos(), end))
	u.text.tokens = append(u.text.tokens, directives(d.Doc)...)
	u.at = f.span(d.Doc, d)
	if strings.HasPrefix(name, "Example") {
		u.text.tokens = append(u.text.tokens, f.output(d))
	}
	return u
}

// span of a declaration with its comment.
func (f *goFile) span(doc *ast.CommentGroup, d ast.Node) span {
	from := d.Pos()
	if doc != nil {
		from = doc.Pos()
	}
	return span{int(from) - f.base, int(d.End()) - f.base}
}

func isGoTest(name string) bool {
	for _, prefix := range []string{"Test", "Fuzz", "Example"} {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			first, _ := utf8.DecodeRuneInString(rest)
			return rest == "" || !unicode.IsLower(first)
		}
	}
	return false
}

// neighbours are all tests of the directory.
func (f *goFile) neighbours() func(*unit) bool {
	directory := path.Dir(f.name)
	return func(test *unit) bool { return path.Dir(test.file) == directory }
}

var output = regexp.MustCompile(`(?i)^\s*(unordered )?output:`)

// output is what an example must print.
func (f *goFile) output(d *ast.FuncDecl) string {
	last := ""
	for _, group := range f.parsed.Comments {
		if group.Pos() > d.Pos() && group.End() < d.End() {
			last = group.Text()
		}
	}
	if !output.MatchString(last) {
		return "no output"
	}
	return last
}

func directives(doc *ast.CommentGroup) []string {
	var all []string
	if doc != nil {
		for _, comment := range doc.List {
			if strings.HasPrefix(comment.Text, "//go:") {
				all = append(all, comment.Text)
			}
		}
	}
	return all
}

func (f *goFile) general(d *ast.GenDecl) []*unit {
	if d.Tok == token.IMPORT {
		return nil
	}
	var units []*unit
	for _, spec := range d.Specs {
		u := &unit{}
		doc := d.Doc
		var names []*ast.Ident
		switch s := spec.(type) {
		case *ast.TypeSpec:
			names = []*ast.Ident{s.Name}
			if s.Doc != nil {
				doc = s.Doc
			}
			u.text = f.whole(s, nil)
			if t, ok := s.Type.(*ast.StructType); ok { // a new field changes nothing for the others
				u.text = statement{tokens: slices.Concat(f.between(s.Pos(), t.Fields.Opening), f.between(t.Fields.Closing, s.End()))}
				var fields []statement
				for _, field := range t.Fields.List {
					one := f.whole(field, nil)
					one.adds = len(field.Names) > 0
					for _, name := range field.Names {
						one.binds = append(one.binds, name.Name)
					}
					fields = append(fields, one)
				}
				u.text.blocks = [][]statement{fields}
			}
		case *ast.ValueSpec:
			names = s.Names
			if s.Doc != nil {
				doc = s.Doc
			}
			u.text = f.whole(s, nil)
			if d.Tok == token.CONST && len(d.Specs) > 1 { // the others can say what its value is
				u.text = f.whole(d, nil)
			}
			if startsWork(s) {
				u.concerns = f.neighbours()
			}
		}
		u.text.tokens = slices.Concat([]string{d.Tok.String()}, u.text.tokens, directives(doc))
		if u.at = f.span(doc, spec); !d.Lparen.IsValid() {
			u.at = f.span(d.Doc, d)
		} else if doc == d.Doc { // the comment is that of the group
			u.at = f.span(nil, spec)
		}
		for _, name := range names {
			one := *u
			one.name, one.key, one.names = name.Name, name.Name, []string{name.Name}
			if name.Name == "_" { // nobody can use it, but its value is made
				one.names = nil
			}
			units = append(units, &one)
		}
	}
	return units
}

// startsWork says whether the value of a variable does more than to be there.
func startsWork(s *ast.ValueSpec) bool {
	found := false
	for _, value := range s.Values {
		ast.Inspect(value, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if _, ok := n.Fun.(*ast.FuncLit); ok {
					found = true
				}
			case *ast.Ident:
				found = found || stops[n.Name]
			}
			return !found
		})
	}
	return found
}

// tables are the variables of a function that only have rows to loop over.
func tables(body *ast.BlockStmt) map[string]bool {
	defined, uses, loops := map[string]int{}, map[string]int{}, map[string]int{}
	define := func(name *ast.Ident, value ast.Expr) {
		if isTable(value) {
			defined[name.Name]++
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			uses[n.Name]++
		case *ast.AssignStmt:
			if name, ok := n.Lhs[0].(*ast.Ident); ok && n.Tok == token.DEFINE && len(n.Lhs) == 1 && len(n.Rhs) == 1 {
				define(name, n.Rhs[0])
			}
		case *ast.ValueSpec:
			if len(n.Names) == 1 && len(n.Values) == 1 {
				define(n.Names[0], n.Values[0])
			}
		case *ast.RangeStmt:
			if name, ok := n.X.(*ast.Ident); ok {
				loops[name.Name]++
			}
		}
		return true
	})
	found := map[string]bool{}
	for name, n := range defined {
		found[name] = loops[name] > 0 && uses[name] == n+loops[name]
	}
	return found
}

func isTable(value ast.Expr) bool {
	literal, ok := value.(*ast.CompositeLit)
	if !ok {
		return false
	}
	switch literal.Type.(type) {
	case *ast.ArrayType, *ast.MapType:
		return true
	}
	return false
}

func (f *goFile) statements(list []ast.Stmt, tables map[string]bool) []statement {
	all := make([]statement, 0, len(list))
	for _, s := range list {
		if _, empty := s.(*ast.EmptyStmt); !empty {
			all = append(all, f.statement(s, tables))
		}
	}
	return all
}

func (f *goFile) statement(s ast.Stmt, tables map[string]bool) statement {
	made := f.whole(s, tables)
	switch s := s.(type) {
	case *ast.IfStmt:
		made.adds = s.Else == nil && startsScope(s.Init) && complains(s.Body) || allBlocksAdd(made) && s.Else == nil && startsScope(s.Init)
	case *ast.RangeStmt:
		made.adds = s.Tok != token.ASSIGN && allBlocksAdd(made)
	case *ast.BlockStmt:
		made.adds = allBlocksAdd(made)
	case *ast.ExprStmt:
		made.adds = isAssertion(s.X)
	case *ast.AssignStmt:
		made.adds = s.Tok == token.DEFINE
		for _, left := range s.Lhs {
			if name, ok := left.(*ast.Ident); ok && name.Name != "_" {
				made.binds = append(made.binds, name.Name)
			}
		}
	case *ast.DeclStmt:
		if d, ok := s.Decl.(*ast.GenDecl); ok && d.Tok != token.IMPORT {
			made.adds = true
			for _, spec := range d.Specs {
				switch spec := spec.(type) {
				case *ast.ValueSpec:
					for _, name := range spec.Names {
						made.binds = append(made.binds, name.Name)
					}
				case *ast.TypeSpec:
					made.binds = append(made.binds, spec.Name.Name)
				}
			}
		}
	}
	return made
}

func startsScope(init ast.Stmt) bool {
	if init == nil {
		return true
	}
	a, ok := init.(*ast.AssignStmt)
	return ok && a.Tok == token.DEFINE
}

func allBlocksAdd(s statement) bool {
	return len(s.blocks) > 0 && !slices.ContainsFunc(s.blocks, func(block []statement) bool { return !allAdd(block) })
}

// complains says whether a block only reports a failure.
func complains(body *ast.BlockStmt) bool {
	fails := false
	for _, s := range body.List {
		e, ok := s.(*ast.ExprStmt)
		if !ok {
			return false
		}
		call, ok := e.X.(*ast.CallExpr)
		if !ok {
			return false
		}
		method, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		switch method.Sel.Name {
		case "Error", "Errorf", "Fatal", "Fatalf", "Fail", "FailNow":
			fails = true
		case "Log", "Logf":
		default:
			return false
		}
	}
	return fails
}

func isAssertion(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	method, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	of, ok := method.X.(*ast.Ident)
	return ok && (of.Name == "assert" || of.Name == "require")
}

// whole makes a statement of a node, with a block for each one in it.
func (f *goFile) whole(node ast.Node, tables map[string]bool) statement {
	var made statement
	from := node.Pos()
	block := func(first, end token.Pos, inner []statement) {
		made.tokens = append(append(made.tokens, f.between(from, first)...), hole)
		made.blocks = append(made.blocks, inner)
		from = end
	}
	rows := func(literal ast.Expr) {
		l := literal.(*ast.CompositeLit)
		inner := make([]statement, 0, len(l.Elts))
		for _, row := range l.Elts {
			one := f.whole(row, tables)
			one.adds = true
			inner = append(inner, one)
		}
		block(l.Lbrace+1, l.Rbrace, inner)
	}
	table := map[ast.Expr]bool{}
	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BlockStmt:
			block(n.Lbrace+1, n.Rbrace, f.statements(n.List, tables))
			return false
		case *ast.CaseClause:
			block(n.Colon+1, n.End(), f.statements(n.Body, tables))
			return false
		case *ast.CommClause:
			block(n.Colon+1, n.End(), f.statements(n.Body, tables))
			return false
		case *ast.RangeStmt:
			table[n.X] = isTable(n.X)
		case *ast.AssignStmt:
			if name, ok := n.Lhs[0].(*ast.Ident); ok && len(n.Rhs) == 1 && tables[name.Name] {
				table[n.Rhs[0]] = isTable(n.Rhs[0])
			}
		case *ast.ValueSpec:
			if len(n.Values) == 1 && tables[n.Names[0].Name] {
				table[n.Values[0]] = isTable(n.Values[0])
			}
		case *ast.CompositeLit:
			if table[n] {
				rows(n)
				return false
			}
		}
		return true
	})
	made.tokens = append(made.tokens, f.between(from, node.End())...)
	return made
}
