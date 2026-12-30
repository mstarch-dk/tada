package golang

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"

	"tada/internal/language/code"
)

func (reader) Declares(name string, content []byte) ([]code.Declared, error) {
	files := token.NewFileSet()
	parsed, err := parser.ParseFile(files, name, content, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var all []code.Declared
	add := func(kind, in string, names ...*ast.Ident) {
		for _, n := range names {
			if n.Name != "_" {
				all = append(all, code.Declared{Thing: code.Thing{Where: path.Dir(name) + "\x00" + parsed.Name.Name, In: in, Name: n.Name}, Kind: kind, At: files.Position(n.Pos()).Offset})
			}
		}
	}
	for _, d := range parsed.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				add("func", "", d.Name)
			} else if len(d.Recv.List) > 0 {
				add("method", receiver(d), d.Name)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.ValueSpec:
					add(d.Tok.String(), "", s.Names...)
				case *ast.TypeSpec:
					add("type", "", s.Name)
					switch t := s.Type.(type) {
					case *ast.StructType:
						for _, field := range t.Fields.List {
							add("field", s.Name.Name, field.Names...)
						}
					case *ast.InterfaceType:
						for _, method := range t.Methods.List {
							add("method", s.Name.Name, method.Names...)
						}
					}
				}
			}
		}
	}
	return all, nil
}

func (reader) NamesIn(content []byte) map[string]bool {
	f := &goFile{}
	f.scan(content)
	all := map[string]bool{}
	code.WordsOf(code.Statement{Tokens: f.tokens}, all)
	return all
}

// receiver is the name of the type of a method.
func receiver(d *ast.FuncDecl) string {
	of := d.Recv.List[0].Type
	for {
		switch t := of.(type) {
		case *ast.StarExpr:
			of = t.X
		case *ast.IndexExpr:
			of = t.X
		case *ast.IndexListExpr:
			of = t.X
		case *ast.ParenExpr:
			of = t.X
		case *ast.Ident:
			return t.Name
		default:
			return ""
		}
	}
}

// goProgram has the types of a repository, as far as its own files show them. A
// package from outside has none, so nothing that comes from there is known.
type goProgram struct {
	*token.FileSet
	files   map[string][]byte   // of the product
	paths   map[string][]string // of its files, by directory
	modules map[string]string   // directories by path
	parsed  map[string]*ast.File
	made    map[string]*types.Package // by directory
}

// Uses asks the type checker of Go what each name means. It runs no code.
func (g reader) Uses(product, tests map[string][]byte, wanted map[string]bool) (all []code.Use) {
	// It reads files of main, which an agent did not write in this change. If it
	// cannot cope with them, no name counts.
	defer func() {
		if recover() != nil {
			all = nil
		}
	}()
	p := &goProgram{
		FileSet: token.NewFileSet(), files: product, paths: map[string][]string{}, modules: map[string]string{},
		parsed: map[string]*ast.File{}, made: map[string]*types.Package{},
	}
	things := map[string]map[int]code.Thing{}
	for _, name := range slices.Sorted(maps.Keys(product)) {
		if path.Base(name) == "go.mod" {
			if module := modfile.ModulePath(product[name]); module != "" {
				p.modules[module] = path.Dir(name)
			}
		}
		if g.Source(name) {
			p.paths[path.Dir(name)] = append(p.paths[path.Dir(name)], name)
		}
	}
	directories := map[string][]string{}
	for _, name := range slices.Sorted(maps.Keys(tests)) {
		directories[path.Dir(name)] = append(directories[path.Dir(name)], name)
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}}
	var parsed []*ast.File
	for _, directory := range slices.Sorted(maps.Keys(directories)) {
		byPackage := map[string][]*ast.File{}
		for _, name := range directories[directory] {
			if file, err := parser.ParseFile(p.FileSet, name, tests[name], parser.SkipObjectResolution); err == nil {
				byPackage[file.Name.Name] = append(byPackage[file.Name.Name], file)
				parsed = append(parsed, file)
			}
		}
		own := p.product(directory)
		// First the tests inside of the package. Those outside can use what they add.
		inside := own
		if name := nameOfPackage(own); name != "" {
			inside = append(slices.Clone(own), byPackage[name]...)
			delete(byPackage, name)
		}
		around := p.check(directory, inside, info, nil)
		for _, name := range slices.Sorted(maps.Keys(byPackage)) {
			p.check(directory+"_test", byPackage[name], info, map[string]*types.Package{directory: around})
		}
	}
	for _, file := range parsed {
		ast.Inspect(file, func(n ast.Node) bool {
			name, ok := n.(*ast.Ident)
			if !ok || !wanted[name.Name] {
				return true
			}
			object := info.Uses[name]
			if object == nil || !object.Pos().IsValid() {
				return true
			}
			at := p.PositionFor(object.Pos(), false)
			if _, ok := product[at.Filename]; !ok {
				return true
			}
			if things[at.Filename] == nil {
				things[at.Filename] = map[int]code.Thing{}
				found, _ := g.Declares(at.Filename, product[at.Filename])
				for _, d := range found {
					things[at.Filename][d.At] = d.Thing
				}
			}
			if t, ok := things[at.Filename][at.Offset]; ok && t.Name == name.Name {
				from := p.PositionFor(name.Pos(), false)
				all = append(all, code.Use{Thing: t, File: from.Filename, At: code.Span{From: from.Offset, To: from.Offset + len(name.Name)}})
			}
			return true
		})
	}
	return all
}

// product returns the files of the package in a directory, without the bodies of
// its functions. If there are several, such as an example with a main, it is the
// one with the most files.
func (p *goProgram) product(directory string) []*ast.File {
	packages := map[string][]*ast.File{}
	for _, name := range p.paths[directory] {
		file, ok := p.parsed[name]
		if !ok {
			var err error
			if file, err = parser.ParseFile(p.FileSet, name, p.files[name], parser.SkipObjectResolution); err != nil {
				file = nil
			}
			p.parsed[name] = file
			if file != nil {
				for _, d := range file.Decls {
					if f, ok := d.(*ast.FuncDecl); ok {
						f.Body = nil
					}
				}
			}
		}
		if file != nil {
			packages[file.Name.Name] = append(packages[file.Name.Name], file)
		}
	}
	var most []*ast.File
	for _, name := range slices.Sorted(maps.Keys(packages)) {
		if len(packages[name]) > len(most) {
			most = packages[name]
		}
	}
	return most
}

func nameOfPackage(files []*ast.File) string {
	if len(files) == 0 {
		return ""
	}
	return files[0].Name.Name
}

func (p *goProgram) check(name string, files []*ast.File, info *types.Info, instead map[string]*types.Package) *types.Package {
	config := types.Config{Importer: goImporter{p, instead}, Error: func(error) {}, FakeImportC: true}
	made, _ := config.Check(name, p.FileSet, files, info) // it goes on after an error
	return made
}

type goImporter struct {
	*goProgram
	instead map[string]*types.Package // by directory
}

var errOutside = errors.New("not in this repository")

// Import finds the packages of the repository.
func (p goImporter) Import(name string) (*types.Package, error) {
	directory, longest := "", -1
	for module, root := range p.modules {
		if rest, ok := strings.CutPrefix(name+"/", module+"/"); ok && len(module) > longest {
			directory, longest = path.Join(root, rest), len(module)
		}
	}
	if longest < 0 || len(p.paths[directory]) == 0 {
		return nil, errOutside
	}
	if made := p.instead[directory]; made != nil {
		return made, nil
	}
	made, begun := p.made[directory]
	if !begun {
		p.made[directory] = nil // for packages that import each other
		made = p.check(directory, p.product(directory), nil, nil)
		p.made[directory] = made
	}
	if made == nil {
		return nil, errOutside
	}
	return made, nil
}

// Without removes the units, and the names of imports that only they used.
func (reader) Without(content []byte, units []*code.Unit, out map[*code.Unit]bool) []byte {
	var cut []code.Replacement
	for _, u := range units {
		if out[u] {
			cut = append(cut, code.Replacement{Span: u.At, Text: ""})
		}
	}
	left := code.Replace(content, cut)
	used := func(content []byte) (*token.FileSet, *ast.File, map[string]bool) {
		files := token.NewFileSet()
		parsed, err := parser.ParseFile(files, "", content, parser.SkipObjectResolution)
		if err != nil {
			return files, nil, nil
		}
		words := map[string]bool{}
		ast.Inspect(parsed, func(n ast.Node) bool {
			if s, ok := n.(*ast.SelectorExpr); ok {
				if of, ok := s.X.(*ast.Ident); ok {
					words[of.Name] = true
				}
			}
			return true
		})
		return files, parsed, words
	}
	_, _, before := used(content)
	files, parsed, after := used(left)
	if parsed == nil {
		return left
	}
	cut = nil
	for _, i := range parsed.Imports {
		names := namesOfImport(i)
		is := func(words map[string]bool) bool {
			return slices.ContainsFunc(names, func(name string) bool { return words[name] })
		}
		if is(before) && !is(after) {
			at := files.Position(i.Pos()).Offset
			cut = append(cut, code.Replacement{Span: code.Span{From: at, To: files.Position(i.Path.Pos()).Offset}, Text: "_ "})
		}
	}
	return code.Replace(left, cut)
}
