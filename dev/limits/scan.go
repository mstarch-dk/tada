package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// site is a place in the code that looks like a limit.
type site struct {
	file string
	line int
	text string // the line, squeezed
}

var (
	limitName = regexp.MustCompile(`(?i)max|most|limit|timeout|lifetime|expir|grace|tries|attempts|retr|interval|every|wait|keep|size|atonce|connections|patience|(time|age|days|minutes)$`)
	limitCall = []string{"LimitReader", "MaxBytesReader", "WithTimeout", "WithReadMaxBytes", "SetReadDeadline"}
	inSQL     = regexp.MustCompile(`(?i)(char_length|octet_length|cardinality)\([^)]*\) *(<=|BETWEEN)|\binterval '|\bLIMIT ([2-9]|\d\d)`)
)

// scan finds places that look like a limit in the Go code and in SQL. It cannot
// find configuration, unusual forms, or the defaults of a product.
func scan(root string) ([]site, error) {
	var sites []site
	for _, dir := range []string{"internal", "cmd", "db"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(file string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name, err := filepath.Rel(root, file)
			if err != nil {
				return err
			}
			name = filepath.ToSlash(name)
			if entry.IsDir() {
				if name == "internal/gen" || entry.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			var lines []int
			data, err := os.ReadFile(file) //nolint:gosec // files of this repository
			if err != nil {
				return err
			}
			text := strings.Split(string(data), "\n")
			switch {
			case strings.HasSuffix(name, "_test.go"):
				return nil
			case strings.HasSuffix(name, ".go"):
				if lines, err = scanGo(name, data); err != nil {
					return err
				}
			case strings.HasSuffix(name, ".sql"):
				for i, line := range text {
					if inSQL.MatchString(line) && !strings.HasPrefix(strings.TrimSpace(line), "--") {
						lines = append(lines, i+1)
					}
				}
			}
			slices.Sort(lines)
			for _, line := range slices.Compact(lines) {
				sites = append(sites, site{name, line, squeeze(text[line-1])})
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return sites, nil
}

func scanGo(name string, data []byte) ([]int, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, name, data, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var lines []int
	found := func(n ast.Node) { lines = append(lines, files.Position(n.Pos()).Line) }
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ValueSpec: // const maxDiff = 1 << 20
			for i, value := range n.Values {
				if i < len(n.Names) && limitName.MatchString(n.Names[i].Name) && number(value) {
					found(n)
				}
			}
		case *ast.KeyValueExpr: // Timeout: 30 * time.Second
			if key, ok := n.Key.(*ast.Ident); ok && limitName.MatchString(key.Name) && number(n.Value) {
				found(n)
			}
		case *ast.CallExpr: // context.WithTimeout(ctx, time.Minute)
			if f, ok := n.Fun.(*ast.SelectorExpr); ok && slices.Contains(limitCall, f.Sel.Name) && slices.ContainsFunc(n.Args, number) {
				found(n)
			}
		case *ast.BinaryExpr: // len(name) > 200
			if n.Op == token.GTR || n.Op == token.LSS || n.Op == token.GEQ || n.Op == token.LEQ {
				if counts(n.X) && atLeast(n.Y, 10) || counts(n.Y) && atLeast(n.X, 10) {
					found(n)
				}
			}
		}
		return true
	})
	return lines, nil
}

// number reports whether an expression is made only of numbers and units of
// time. A name is listed where it is defined.
func number(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.BasicLit:
		return e.Kind == token.INT && e.Value != "0" && e.Value != "1"
	case *ast.ParenExpr:
		return number(e.X)
	case *ast.BinaryExpr:
		return (number(e.X) || one(e.X)) && (number(e.Y) || one(e.Y))
	case *ast.SelectorExpr:
		x, ok := e.X.(*ast.Ident)
		return ok && x.Name == "time" && slices.Contains([]string{"Millisecond", "Second", "Minute", "Hour"}, e.Sel.Name)
	}
	return false
}

func one(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	return ok && lit.Value == "1"
}

func counts(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	switch f := call.Fun.(type) {
	case *ast.Ident:
		return f.Name == "len"
	case *ast.SelectorExpr:
		return strings.HasPrefix(f.Sel.Name, "RuneCount")
	}
	return false
}

func atLeast(e ast.Expr, least int) bool {
	if lit, ok := e.(*ast.BasicLit); ok {
		n, err := strconv.Atoi(lit.Value)
		return err == nil && n >= least
	}
	return number(e)
}

// missing returns the sites that neither a limit nor left_out covers.
func (l *list) missing(sites []site) []site {
	quotes := map[string][]string{}
	for _, x := range l.Limits {
		for _, at := range x.At {
			if file, text, ok := strings.Cut(at, ": "); ok {
				quotes[file] = append(quotes[file], squeeze(text))
			}
		}
	}
	return slices.DeleteFunc(slices.Clone(sites), func(s site) bool {
		for _, o := range l.LeftOut {
			if (s.file == o.In || strings.HasSuffix(o.In, "/") && strings.HasPrefix(s.file, o.In)) && strings.Contains(s.text, squeeze(o.Text)) {
				return true
			}
		}
		return slices.ContainsFunc(quotes[s.file], func(quote string) bool {
			return strings.Contains(s.text, quote) || strings.Contains(quote, strings.TrimRight(s.text, ",;"))
		})
	})
}
