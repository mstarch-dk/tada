package definition

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"gopkg.in/yaml.v3"

	"tada/definitions"
)

// Rule is the name of a rule in an error. README.md explains them.
type Rule string

// The rules. The numbers are those of the rules in docs/threat-model.md.
const (
	RuleYAML         Rule = "yaml"         // it can be read, in one way only
	RuleSchema       Rule = "schema"       // the JSON Schema of its kind
	RuleName         Rule = "name"         // names of files and steps
	RuleReference    Rule = "reference"    // what it names exists
	RulePass         Rule = "pass"         // the rule of a gate fits the result of its check
	RuleWhen         Rule = "when"         // the rule that says when a gate applies reads what it can
	RuleTier         Rule = "tier"         // the rules for the tiers of changes can work
	RuleRole         Rule = "role"         // the rights that a role may have
	RuleFlow         Rule = "flow"         // the order of the steps makes sense
	RuleIndependence Rule = "independence" // models of different families
	RuleTrifecta1    Rule = "trifecta-1"   // declared and derived parts are the same
	RuleTrifecta2    Rule = "trifecta-2"   // no way out for a starter role
	RuleTrifecta3    Rule = "trifecta-3"   // a person releases what outsiders can read
	RuleTrifecta4    Rule = "trifecta-4"   // the output of an agent is untrusted
	RuleTrifecta5    Rule = "trifecta-5"   // not all three parts, alone or together
)

// Problem is an error in a definition.
type Problem struct {
	File string
	Line int
	Rule Rule
	Text string
}

func (p Problem) Error() string { return fmt.Sprintf("%s:%d: %s: %s", p.File, p.Line, p.Rule, p.Text) }

// Problems is the error of Load, sorted by file and line.
type Problems []Problem

func (p Problems) Error() string {
	lines := make([]string, len(p))
	for i, problem := range p {
		lines[i] = problem.Error()
	}
	return strings.Join(lines, "\n")
}

// The directories, and the kind of definition in each.
var kinds = map[string]string{"agents": "agent", "gates": "gate", "guides": "guide", "pipelines": "pipeline", "prompts": "prompt"}

// maxFile is far above what a person can review.
const maxFile = 256 << 10

// Load reads all definitions. They are only used together, so one mistake
// refuses all of them. The error is Problems, except when files cannot be read.
func Load(files fs.FS, known Catalog) (*Set, error) {
	c := checker{
		known: known,
		set:   &Set{Agents: map[string]Agent{}, Gates: map[string]Gate{}, Guides: map[string]Guide{}, Pipelines: map[string]Pipeline{}, Prompts: map[string]Prompt{}},
		files: map[string]*file{},
	}
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		kind, ok := kinds[entry.Name()]
		if !ok || !entry.IsDir() {
			c.report(entry.Name(), 1, RuleName, "want only the directories agents, gates, guides, pipelines and prompts")
			continue
		}
		if err := c.directory(files, entry.Name(), kind); err != nil {
			return nil, err
		}
	}
	c.check()
	if len(c.problems) == 0 {
		return c.set, nil
	}
	slices.SortFunc(c.problems, func(a, b Problem) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Text, b.Text))
	})
	return nil, slices.Compact(c.problems)
}

// file is a definition with the places of its parts.
type file struct {
	name string // path
	root *yaml.Node
}

type checker struct {
	known    Catalog
	set      *Set
	files    map[string]*file // by path; also those with errors, without a root
	problems Problems
}

func (c *checker) report(name string, line int, rule Rule, format string, args ...any) {
	c.problems = append(c.problems, Problem{File: name, Line: line, Rule: rule, Text: fmt.Sprintf(format, args...)})
}

func (c *checker) directory(files fs.FS, dir, kind string) error {
	entries, err := fs.ReadDir(files, dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := path.Join(dir, entry.Name())
		if entry.IsDir() || path.Ext(name) != ".yaml" {
			c.report(name, 1, RuleName, "want only files with the ending .yaml")
			continue
		}
		content, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		f := &file{name: name}
		c.files[name] = f
		if err := c.read(f, kind, content); err != nil {
			return err
		}
	}
	return nil
}

func (c *checker) read(f *file, kind string, content []byte) error {
	if len(content) > maxFile {
		c.report(f.name, 1, RuleYAML, "the file is larger than %d KB", maxFile>>10)
		return nil
	}
	root, value, err := parse(content)
	if err != nil {
		line, text := place(err)
		c.report(f.name, line, RuleYAML, "%s", text)
		return nil
	}
	schema, err := schemas()
	if err != nil {
		return err
	}
	f.root = root
	if err := schema[kind].Validate(value); err != nil {
		var invalid *jsonschema.ValidationError
		if !errors.As(err, &invalid) {
			return err
		}
		c.invalid(f, invalid)
		f.root = nil
		return nil
	}
	name := strings.TrimSuffix(path.Base(f.name), ".yaml")
	if got := value.(map[string]any)["name"]; got != name {
		c.report(f.name, f.line("name"), RuleName, "the name %v is not that of the file", got)
	}
	switch kind {
	case "agent":
		return decode(root, c.set.Agents, name)
	case "gate":
		return decode(root, c.set.Gates, name)
	case "guide":
		return decode(root, c.set.Guides, name)
	case "pipeline":
		return decode(root, c.set.Pipelines, name)
	default:
		return decode(root, c.set.Prompts, name)
	}
}

func decode[T any](root *yaml.Node, all map[string]T, name string) error {
	var definition T
	err := root.Decode(&definition)
	all[name] = definition
	return err
}

// placed is an error with a line.
type placed struct {
	line int
	text string
}

func (p placed) Error() string { return p.text }

var (
	yamlLine = regexp.MustCompile(`line (\d+): `)
	// Package yaml counts lines from 0 in the errors of its parser, and from 1 in
	// all others.
	fromZero = regexp.MustCompile(`^did not find expected (node content|',' or|key|'-' indicator|<document start>)`)
)

// place finds the line in an error. Package yaml has it only in the text.
func place(err error) (line int, text string) {
	if known, ok := errors.AsType[placed](err); ok {
		return known.line, known.text
	}
	text = strings.Join(strings.Fields(strings.TrimPrefix(err.Error(), "yaml: ")), " ")
	line = 1
	if found := yamlLine.FindStringSubmatch(text); found != nil {
		line, _ = strconv.Atoi(found[1])
		text = strings.TrimPrefix(strings.Replace(text, found[0], "", 1), "unmarshal errors: ")
		if fromZero.MatchString(text) {
			line++
		}
	}
	return line, text
}

// parse returns the only document of a file, as nodes and as values of JSON.
// What a person could read in another way than a program is refused.
func parse(content []byte) (*yaml.Node, any, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	var document, second yaml.Node
	if err := decoder.Decode(&document); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil, placed{1, "the file is empty"}
		}
		return nil, nil, err
	}
	if err := decoder.Decode(&second); !errors.Is(err, io.EOF) {
		return nil, nil, placed{max(second.Line, 1), "the file has more than one document"}
	}
	if err := plain(&document); err != nil {
		return nil, nil, err
	}
	var value any
	if err := document.Decode(&value); err != nil {
		return nil, nil, err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil, nil, placed{1, "the file has a value that JSON does not know: " + err.Error()}
	}
	value, err = jsonschema.UnmarshalJSON(bytes.NewReader(data))
	return document.Content[0], value, err
}

// plain refuses anchors, aliases, merge keys, and tags that somebody wrote.
func plain(node *yaml.Node) error {
	switch {
	case node.Kind == yaml.AliasNode || node.Anchor != "" || node.Tag == "!!merge":
		return placed{node.Line, "anchors, aliases and merge keys are not allowed"}
	case node.Style&yaml.TaggedStyle != 0:
		return placed{node.Line, "tags are not allowed"}
	}
	if node.Kind == yaml.MappingNode {
		for i := 0; i < len(node.Content); i += 2 {
			if key := node.Content[i]; key.Kind != yaml.ScalarNode || key.Tag != "!!str" {
				return placed{key.Line, "a key must be a text"}
			}
		}
	}
	for _, child := range node.Content {
		if err := plain(child); err != nil {
			return err
		}
	}
	return nil
}

// line of a value: that of its key in a mapping, or of the item in a list. Of
// what does not exist, it is the line of the part around it.
func (f *file) line(at ...any) int {
	_, line := f.find(at...)
	return line
}

// find goes from the root to a value: a text is a key, and a number an index.
// The node is nil if there is no such value.
func (f *file) find(at ...any) (*yaml.Node, int) {
	node, line := f.root, f.root.Line
	for _, step := range at {
		var next *yaml.Node
		switch step := step.(type) {
		case string:
			for i := 0; node.Kind == yaml.MappingNode && i < len(node.Content); i += 2 {
				if node.Content[i].Value == step {
					next, line = node.Content[i+1], node.Content[i].Line
				}
			}
		case int:
			if node.Kind == yaml.SequenceNode && step < len(node.Content) {
				next = node.Content[step]
				line = next.Line
			}
		}
		if next == nil {
			return nil, line
		}
		node = next
	}
	return node, line
}

// schemas compiles the schemas once.
var schemas = sync.OnceValues(func() (map[string]*jsonschema.Schema, error) {
	names, err := fs.Glob(definitions.Schemas, "schemas/*.json")
	if err != nil {
		return nil, err
	}
	const base = "https://tada.invalid/"
	compiler := jsonschema.NewCompiler()
	compiler.UseLoader(jsonschema.SchemeURLLoader{}) // no files, no network
	for _, name := range names {
		content, err := definitions.Schemas.ReadFile(name)
		if err != nil {
			return nil, err
		}
		document, err := jsonschema.UnmarshalJSON(bytes.NewReader(content))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if err := compiler.AddResource(base+name, document); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	compiled := map[string]*jsonschema.Schema{}
	for _, kind := range kinds {
		if compiled[kind], err = compiler.Compile(base + "schemas/" + kind + ".schema.json"); err != nil {
			return nil, err
		}
	}
	return compiled, nil
})

var english = message.NewPrinter(language.English)

// invalid reports the innermost errors of a schema. The others only say that
// there is one inside.
func (c *checker) invalid(f *file, e *jsonschema.ValidationError) {
	for _, cause := range e.Causes {
		c.invalid(f, cause)
	}
	if len(e.Causes) > 0 {
		return
	}
	at := f.position(e.InstanceLocation)
	where := strings.Join(e.InstanceLocation, ".")
	if where != "" {
		where += ": "
	}
	if extra, ok := e.ErrorKind.(*kind.AdditionalProperties); ok {
		for _, name := range extra.Properties {
			c.report(f.name, f.line(append(at, name)...), RuleSchema, "%s%q is not allowed here", where, name)
		}
		return
	}
	c.report(f.name, f.line(at...), RuleSchema, "%s%s", where, e.ErrorKind.LocalizedString(english))
}

// position turns a place in JSON into one for find.
func (f *file) position(location []string) []any {
	at := make([]any, 0, len(location)+1)
	for _, step := range location {
		if node, _ := f.find(at...); node != nil && node.Kind == yaml.SequenceNode {
			index, _ := strconv.Atoi(step)
			at = append(at, index)
		} else {
			at = append(at, step)
		}
	}
	return at
}
