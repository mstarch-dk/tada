package rule

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"cel.dev/cel-go/cel"
	celast "cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/ext"
)

// Work is what a change was made for, as a rule when reads it as "work".
type Work struct {
	// Type that a person confirmed, such as bug_fix.
	Type string `json:"type"`
	// HasCriteria: the item has acceptance criteria.
	HasCriteria bool `json:"has_criteria"`
	// PlanTypes are those that the plan of the agent names. Nobody has checked
	// them. They are empty when tada asks without the plan.
	PlanTypes []string `json:"plan_types"`
}

// Paths are numbers of changed files, which a rule when reads as "paths". They
// come from the change itself, and not from what an agent says about it.
type Paths struct {
	Changed int `json:"changed"`
	// Tests are files that belong to the tests, and Code all others.
	Tests int `json:"tests"`
	Code  int `json:"code"`
	// Packages are files that name packages, such as go.mod.
	Packages int `json:"packages"`
}

// Types are the types of work that a rule can name. The tests compare them with
// those of the backlog.
var Types = []string{
	"bug_fix", "small_feature", "test_addition", "refactoring", "dependency_upgrade", "database_migration", "infrastructure",
	"other_repository", "visual_design", "security_sensitive", "protected_files", "other",
}

// When is an expression that says whether a gate applies.
type When struct {
	text    string
	program cel.Program
}

// CompileWhen checks an expression over Work and Paths. A text in it that is no
// type of work is an error: such a rule would never apply, and nobody would
// notice.
func CompileWhen(text string) (*When, error) {
	env, err := cel.NewEnv(
		ext.NativeTypes(typeOf(Work{}), typeOf(Paths{}), ext.ParseStructTag("json")),
		cel.Variable("work", cel.ObjectType(typeOf(Work{}).String())),
		cel.Variable("paths", cel.ObjectType(typeOf(Paths{}).String())),
	)
	if err != nil {
		return nil, err
	}
	ast, program, err := compile(env, text)
	if err != nil {
		return nil, err
	}
	var unknown []string
	celast.PostOrderVisit(ast.NativeRep().Expr(), celast.NewExprVisitor(func(e celast.Expr) {
		if e.Kind() != celast.LiteralKind {
			return
		}
		if name, ok := e.AsLiteral().Value().(string); ok && !slices.Contains(Types, name) {
			unknown = append(unknown, fmt.Sprintf("%q", name))
		}
	}))
	if len(unknown) > 0 {
		return nil, errors.New("no type of work: " + strings.Join(unknown, ", "))
	}
	return &When{text, program}, nil
}

// String returns the expression.
func (w *When) String() string { return w.text }

// Applies evaluates the expression.
func (w *When) Applies(work Work, paths Paths) (bool, error) {
	return evaluate(w.program, w.text, map[string]any{"work": work, "paths": paths})
}
