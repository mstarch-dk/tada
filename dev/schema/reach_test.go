package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// queriesFile says which queries each service can run. The rights of the roles
// in Postgres follow from it: TestRolesFitTheQueries compares the two.
const queriesFile = "../../db/queries/services.json"

// TestQueriesOfServices keeps the file equal to the code, so that a service
// that begins to use a query also gets the right to do so. It needs no database.
func TestQueriesOfServices(t *testing.T) {
	found := map[string][]string{}
	code := loadCode(t)
	for _, service := range code.services {
		if service == "tada" { // tada eval, which a developer runs as tada_migrator
			continue
		}
		if queries := code.queriesOf(service); len(queries) > 0 {
			found[service] = queries
		}
	}
	got, err := json.MarshalIndent(found, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if os.Getenv("UPDATE") != "" {
		if err := os.WriteFile(queriesFile, got, 0o644); err != nil { //nolint:gosec // everybody may read it
			t.Fatal(err)
		}
		return
	}
	if want, err := os.ReadFile(queriesFile); err != nil || !bytes.Equal(got, want) {
		t.Errorf("the queries of a service changed (%v). Run `UPDATE=1 go test ./dev/schema`, then give or take the rights in a migration: db/migrations/README.md", err)
	}
}

const (
	module    = "tada/"
	queriesOf = module + "internal/gen/db"
)

// code is the source of tada with its types. It answers what a program can
// reach: whatever a reached function names, and for a call through an interface
// the method of every reached type that fits. That can be too much, never too
// little, except for reflection: see registered.
type code struct {
	services []string
	deps     map[string][]string // of each package of tada, those of tada
	infos    map[string]*types.Info
	files    map[string][]*ast.File
	bodies   map[types.Object]body
	outside  []*types.Interface // of the libraries, which may call their methods
}

type body struct {
	info *types.Info
	node ast.Node
}

func loadCode(t *testing.T) *code {
	t.Helper()
	list := exec.Command("go", "list", "-deps", "-export", "-json=ImportPath,Name,Export,Dir,GoFiles,Deps,ImportMap", "./cmd/...")
	list.Dir = "../.."
	list.Stderr = os.Stderr
	out, err := list.Output()
	if err != nil {
		t.Fatal(err)
	}
	c := &code{deps: map[string][]string{}, infos: map[string]*types.Info{}, files: map[string][]*ast.File{}, bodies: map[types.Object]body{}}
	fset, exports, checked := token.NewFileSet(), map[string]string{}, map[string]*types.Package{}
	libraries := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) { return os.Open(exports[path]) })
	// go list prints a package after those that it needs.
	for decoder := json.NewDecoder(bytes.NewReader(out)); ; {
		var p struct {
			ImportPath, Name, Export, Dir string
			GoFiles, Deps                 []string
			ImportMap                     map[string]string
		}
		if err := decoder.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(p.ImportPath, module) {
			exports[p.ImportPath] = p.Export
			continue
		}
		if p.Name == "main" {
			c.services = append(c.services, strings.TrimPrefix(p.ImportPath, module+"cmd/"))
		}
		c.deps[p.ImportPath] = slices.DeleteFunc(p.Deps, func(path string) bool { return !strings.HasPrefix(path, module) })
		var files []*ast.File
		for _, name := range p.GoFiles {
			file, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, file)
		}
		info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}}
		config := types.Config{Importer: find(func(path string) (*types.Package, error) {
			if mapped := p.ImportMap[path]; mapped != "" {
				path = mapped
			}
			if own := checked[path]; own != nil {
				return own, nil
			}
			return libraries.Import(path)
		})}
		pkg, err := config.Check(p.ImportPath, fset, files, info)
		if err != nil {
			t.Fatal(err)
		}
		checked[p.ImportPath], c.infos[p.ImportPath], c.files[p.ImportPath] = pkg, info, files
		c.index(info, files)
	}
	seen := map[*types.Package]bool{}
	for _, pkg := range checked {
		for _, library := range pkg.Imports() {
			if seen[library] || strings.HasPrefix(library.Path(), module) {
				continue
			}
			seen[library] = true
			for _, name := range library.Scope().Names() {
				object, isType := library.Scope().Lookup(name).(*types.TypeName)
				if !isType {
					continue
				}
				if named, ok := object.Type().(*types.Named); !ok || named.TypeParams().Len() > 0 {
					continue
				}
				if i, ok := object.Type().Underlying().(*types.Interface); ok && i.NumMethods() > 0 {
					c.outside = append(c.outside, i)
				}
			}
		}
	}
	return c
}

type find func(path string) (*types.Package, error)

func (f find) Import(path string) (*types.Package, error) { return f(path) }

// index finds the body of each function and the declaration of each type.
func (c *code) index(info *types.Info, files []*ast.File) {
	for _, file := range files {
		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if decl.Body != nil {
					c.bodies[info.Defs[decl.Name]] = body{info, decl}
				}
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					if spec, ok := spec.(*ast.TypeSpec); ok {
						c.bodies[info.Defs[spec.Name]] = body{info, spec.Type}
					}
				}
			}
		}
	}
}

// queriesOf returns the names of the queries that a program can reach.
func (c *code) queriesOf(service string) []string {
	type call struct {
		of   *types.Interface
		name string
	}
	reached, todo := map[types.Object]bool{}, []types.Object{}
	calls, reachedTypes := map[call]bool{}, map[*types.TypeName]bool{}
	reach := func(object types.Object) {
		if f, ok := object.(*types.Func); ok {
			object = f.Origin()
		}
		if object != nil && object.Pkg() != nil && strings.HasPrefix(object.Pkg().Path(), module) && !reached[object] {
			reached[object] = true
			todo = append(todo, object)
		}
	}
	method := func(t types.Type, name string) {
		if found, _, _ := types.LookupFieldOrMethod(types.NewPointer(t), true, nil, name); found != nil {
			reach(found)
		}
	}
	walk := func(b body) {
		skipped := map[ast.Node]bool{}
		ast.Inspect(b.node, func(n ast.Node) bool {
			if skipped[n] {
				return false
			}
			switch n := n.(type) {
			case *ast.Ident:
				used := b.info.Uses[n]
				if f, ok := used.(*types.Func); ok {
					if receiver := f.Signature().Recv(); receiver != nil {
						if i, ok := receiver.Type().Underlying().(*types.Interface); ok {
							calls[call{i, f.Name()}] = true
							return true
						}
					}
				}
				reach(used)
			case *ast.CallExpr:
				for _, t := range registered(b.info, n) {
					for m := range types.NewMethodSet(t).Methods() {
						if m.Obj().Exported() {
							reach(m.Obj())
						}
					}
				}
				if startsWorkflow(n) {
					for _, argument := range n.Args {
						if _, isFunction := b.info.TypeOf(argument).Underlying().(*types.Signature); isFunction {
							skipped[argument] = true
						}
					}
				}
			}
			return true
		})
	}
	for _, path := range append(c.deps[module+"cmd/"+service], module+"cmd/"+service) {
		info := c.infos[path]
		for _, file := range c.files[path] {
			for _, decl := range file.Decls {
				switch decl := decl.(type) {
				case *ast.FuncDecl:
					if decl.Recv == nil && (decl.Name.Name == "init" || decl.Name.Name == "main") {
						walk(body{info, decl})
					}
				case *ast.GenDecl:
					if decl.Tok == token.VAR {
						walk(body{info, decl})
					}
				}
			}
		}
	}
	for before := -1; before != len(reached); {
		before = len(reached)
		for len(todo) > 0 {
			next := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			if name, ok := next.(*types.TypeName); ok {
				reachedTypes[name] = true
			}
			if b, ok := c.bodies[next]; ok {
				walk(b)
			}
		}
		for name := range reachedTypes {
			t := name.Type()
			if named, ok := t.(*types.Named); !ok || named.TypeParams().Len() > 0 || types.IsInterface(t) {
				continue
			}
			for one := range calls {
				if types.Implements(types.NewPointer(t), one.of) {
					method(t, one.name)
				}
			}
			for _, library := range c.outside {
				if types.Implements(types.NewPointer(t), library) {
					for m := range library.Methods() {
						method(t, m.Name())
					}
				}
			}
		}
	}
	var queries []string
	for object := range reached {
		if f, ok := object.(*types.Func); ok && f.Pkg().Path() == queriesOf && isQuery(f) {
			queries = append(queries, f.Name())
		}
	}
	slices.Sort(queries)
	return queries
}

func isQuery(f *types.Func) bool {
	receiver := f.Signature().Recv()
	return receiver != nil && types.TypeString(receiver.Type(), nil) == "*"+queriesOf+".Queries" && f.Name() != "WithTx"
}

// registered returns the types whose methods Temporal calls by reflection.
func registered(info *types.Info, call *ast.CallExpr) []types.Type {
	if selector, ok := call.Fun.(*ast.SelectorExpr); !ok || !strings.HasPrefix(selector.Sel.Name, "RegisterActivity") || len(call.Args) == 0 {
		return nil
	}
	return []types.Type{info.TypeOf(call.Args[0])}
}

// startsWorkflow: the program names a workflow that another one runs.
func startsWorkflow(call *ast.CallExpr) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	return ok && (selector.Sel.Name == "ExecuteWorkflow" || selector.Sel.Name == "SignalWithStartWorkflow")
}

// statements returns the SQL of each query, from the generated code.
func (c *code) statements() (map[string]string, error) {
	all := map[string]string{}
	info := c.infos[queriesOf]
	for object, b := range c.bodies {
		f, ok := object.(*types.Func)
		if !ok || f.Pkg().Path() != queriesOf || f.Signature().Recv() == nil {
			continue
		}
		ast.Inspect(b.node, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if value, ok := info.Uses[id].(*types.Const); ok && value.Pkg() != nil && value.Pkg().Path() == queriesOf && value.Val().Kind() == constant.String {
					all[f.Name()] = constant.StringVal(value.Val())
				}
			}
			return true
		})
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("no statement in %s", queriesOf)
	}
	return maps.Clone(all), nil
}
