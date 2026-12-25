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

	// The gates and the tries are also in code, and must be the same.
	bugfix := set.Pipelines["bugfix"]
	fix := bugfix.Steps[0]
	require.Equal(t, definition.LoopUntil, fix.Kind)
	require.Equal(t, gates.MaxTries, fix.MaxRounds)
	require.Equal(t, definition.AwaitInput, fix.Steps[1].Kind)
	judge := fix.Steps[2]
	var all []gates.Gate
	for _, name := range slices.Concat(judge.Stages...) {
		all = append(all, gates.Gate(set.Gates[name].Check))
	}
	// The one gate that only warns needs the item, which a change without a plan
	// does not have.
	only := func(name gates.Gate) bool { return name == gates.Criteria }
	require.Contains(t, all, gates.Criteria)
	require.Equal(t, gates.All, slices.DeleteFunc(all, only))
	plan, err := gates.NewPlan(judge.Stages, set.Gates)
	require.NoError(t, err)
	phase1, err := gates.Phase1()
	require.NoError(t, err)
	stages := plan.Stages()
	for i := range stages {
		stages[i] = slices.DeleteFunc(stages[i], only)
	}
	require.Equal(t, phase1.Stages(), stages, "a change without a plan is judged as the pipeline says")
}

// TestShippedWork: the general pipeline has every gate and the reviewer after
// them, for each type of work that a gate knows (ADR-0039).
func TestShippedWork(t *testing.T) {
	set, err := definition.Load(definitions.Files, definition.Known)
	require.NoError(t, err)
	work := set.Pipelines["work"]
	require.Equal(t, []string{"bug_fix", "small_feature", "test_addition", "refactoring"}, work.TaskTypes)

	loop := work.Steps[0]
	require.Equal(t, definition.LoopUntil, loop.Kind)
	require.Equal(t, gates.MaxTries, loop.MaxRounds)
	require.Len(t, loop.Steps, 4)
	judge, review := loop.Steps[2], loop.Steps[3]
	require.ElementsMatch(t, slices.Collect(maps.Keys(set.Gates)), slices.Concat(judge.Stages...), "a gate that is not for a type of work says so itself")
	_, err = gates.NewPlan(judge.Stages, set.Gates)
	require.NoError(t, err)
	require.Equal(t, "reviewer", set.Agents[review.Agent].Role)

	agents := set.AgentsOf(work)
	require.Equal(t, "implementer", agents[0].Role, "the model that is set for bug fixes counts here too")
	require.Equal(t, definition.Optional, agents[0].Inputs[definition.ReviewFindings], "the next try gets the findings")
	require.Contains(t, work.Steps[1].Shows, definition.ReviewFindings)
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
