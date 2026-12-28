package rule

import (
	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/ext"
)

// Change is what a rule for a tier reads as "change". All of it is measured in
// the change itself. Nothing is from a plan or another text of an agent, and
// nothing is from the item: so nobody can talk a change into a lower tier.
type Change struct {
	// Files that changed. Each is in exactly one of Tests, Docs and Code.
	Files int `json:"files"`
	Tests int `json:"tests"`
	// Docs are texts for people, by the ending of their name, that are no tests.
	Docs int `json:"docs"`
	// Code are all others, also those that nobody can place.
	Code int `json:"code"`
	// Lines are the added and removed ones of the files in Code, without lock files
	// and generated code.
	Lines int `json:"lines"`
	// Packages are files that name packages, such as go.mod.
	Packages int `json:"packages"`
	// Steering are files that can change what the gates run, such as a Makefile.
	Steering int `json:"steering"`
	// AlteredTests are tests of the product that the change takes away, skips or
	// changes, and changed test files in which tada cannot tell that.
	AlteredTests int `json:"altered_tests"`
}

// TierWhen is an expression that says whether a rule for a tier matches.
type TierWhen struct {
	text    string
	program cel.Program
}

// CompileTier checks an expression over Change.
func CompileTier(text string) (*TierWhen, error) {
	of := typeOf(Change{})
	env, err := cel.NewEnv(ext.NativeTypes(of, ext.ParseStructTag("json")), cel.Variable("change", cel.ObjectType(of.String())))
	if err != nil {
		return nil, err
	}
	_, program, err := compile(env, text)
	if err != nil {
		return nil, err
	}
	return &TierWhen{text, program}, nil
}

// Matches evaluates the expression.
func (w *TierWhen) Matches(change Change) (bool, error) {
	return evaluate(w.program, w.text, map[string]any{"change": change})
}
