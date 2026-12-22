package definition_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/definitions"
	"tada/internal/definition"
	"tada/internal/gates"
)

// TestShipped checks the definitions that belong to this version.
func TestShipped(t *testing.T) {
	set, err := definition.Load(definitions.Files, definition.Known)
	require.NoError(t, err)

	// The gates, the tries and the prompt are also in code, and must be the same.
	bugfix := set.Pipelines["bugfix"]
	fix := bugfix.Steps[0]
	require.Equal(t, definition.LoopUntil, fix.Kind)
	require.Equal(t, gates.MaxTries, fix.MaxRounds)
	var all []gates.Gate
	for _, name := range slices.Concat(fix.Steps[1].Stages...) {
		all = append(all, gates.Gate(set.Gates[name].Check))
	}
	require.Equal(t, gates.All, all)
	plan, err := gates.NewPlan(fix.Steps[1].Stages, set.Gates)
	require.NoError(t, err)
	phase1, err := gates.Phase1()
	require.NoError(t, err)
	require.Equal(t, phase1.Stages(), plan.Stages(), "a change without a plan is judged as the pipeline says")

	texts := constants(t, "../bugfix/prompt.go")
	require.Equal(t, []definition.Section{
		{Text: strings.Replace(texts["taskText"], "%s", "{{work-item}}", 1)},
		{When: definition.GateResults, Text: strings.Replace(texts["feedbackText"], "%s", "{{gate-results}}", 1)},
	}, set.Prompts["implementer"].Sections)
}

// constants reads the texts of a Go file that this package cannot use.
func constants(t *testing.T, name string) map[string]string {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
	require.NoError(t, err)
	texts := map[string]string{}
	ast.Inspect(parsed, func(n ast.Node) bool {
		if spec, ok := n.(*ast.ValueSpec); ok && len(spec.Values) == 1 {
			if value, ok := spec.Values[0].(*ast.BasicLit); ok && value.Kind == token.STRING {
				texts[spec.Names[0].Name], err = strconv.Unquote(value.Value)
				require.NoError(t, err)
			}
		}
		return true
	})
	return texts
}

// TestKnownIsComplete compares the catalog with the code that it describes.
func TestKnownIsComplete(t *testing.T) {
	files, err := filepath.Glob("../modelgateway/*.go")
	require.NoError(t, err)
	var models []string
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		require.NoError(t, err)
		ast.Inspect(parsed, func(n ast.Node) bool {
			if field, ok := n.(*ast.KeyValueExpr); ok && isName(field.Key, "Models") {
				for _, model := range field.Value.(*ast.CompositeLit).Elts {
					for _, part := range model.(*ast.CompositeLit).Elts {
						if part := part.(*ast.KeyValueExpr); isName(part.Key, "Name") {
							name, err := strconv.Unquote(part.Value.(*ast.BasicLit).Value)
							require.NoError(t, err)
							models = append(models, name)
						}
					}
				}
			}
			return true
		})
	}
	require.ElementsMatch(t, slices.Collect(maps.Keys(definition.Known.Models)), models, "every model of model-gateway needs a family in Known")
}

func isName(e ast.Expr, name string) bool {
	ident, ok := e.(*ast.Ident)
	return ok && ident.Name == name
}
