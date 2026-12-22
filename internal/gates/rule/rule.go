// Package rule decides whether the result of a check passes: a gate definition
// has an expression in CEL, and this package compiles and evaluates it against
// the typed result of the check (ADR-0034).
package rule

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/ext"
)

// maxCost ends a rule that would take too long. Going through ten thousand names
// a few times stays far below it.
const maxCost = 10_000_000

// Rule is an expression that compiled.
type Rule struct {
	text    string
	of      reflect.Type
	program cel.Program
}

// Compile checks an expression against the typed result of a check, which it
// reads as "result". A field that the result does not have is an error, and so
// is an expression that is not true or false.
func Compile(text string, result any) (*Rule, error) {
	of := reflect.TypeOf(result)
	env, err := cel.NewEnv(
		ext.NativeTypes(of, ext.ParseStructTag("json")),
		cel.Variable("result", cel.ObjectType(of.String())),
	)
	if err != nil {
		return nil, err
	}
	ast, issues := env.Compile(text)
	if issues.Err() != nil {
		var problems []string
		for _, issue := range issues.Errors() {
			problems = append(problems, strings.Join(strings.Fields(issue.Message), " "))
		}
		return nil, errors.New(strings.Join(problems, "; "))
	}
	if ast.OutputType() != cel.BoolType {
		return nil, fmt.Errorf("the rule gives %s, and not true or false", ast.OutputType())
	}
	program, err := env.Program(ast, cel.CostLimit(maxCost))
	if err != nil {
		return nil, err
	}
	return &Rule{text: text, of: of, program: program}, nil
}

// String returns the expression.
func (r *Rule) String() string { return r.text }

// Passes evaluates the rule. An error, such as a division by zero, says nothing
// about the change: the definition is wrong.
func (r *Rule) Passes(result any) (bool, error) {
	if got := reflect.TypeOf(result); got != r.of {
		return false, fmt.Errorf("the rule is for %s and not for %s", r.of, got)
	}
	value, _, err := r.program.Eval(map[string]any{"result": result})
	if err != nil {
		return false, fmt.Errorf("the rule %q: %w", r.text, err)
	}
	passes, ok := value.Value().(bool)
	if !ok {
		return false, fmt.Errorf("the rule %q gave %v", r.text, value)
	}
	return passes, nil
}
