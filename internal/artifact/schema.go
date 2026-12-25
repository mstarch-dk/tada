package artifact

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"tada/internal/definition"
)

// versions has the kinds that steps hand to each other, with the version of the
// schema that is written today. The file is schemas/<kind>.v<version>.schema.json.
// What people write (work-item, answers, pr-feedback) is not in here.
var versions = map[definition.Artifact]int{
	definition.Plan:             2, // 1 was only for a plan before a change, and nothing wrote it
	definition.ReproductionTest: 1,
	definition.Diff:             1,
	definition.ReviewFindings:   3, // 1 says nothing about the criteria, and 2 nothing about warnings
	definition.GateResults:      5, // 1 has no outcome quarantined, 2 no warned, 3 no criteria, and 4 no for_person
	definition.Questions:        1,
}

// maxContent has room for the largest patch of an agent (20 MB), also in base64.
const maxContent = 32 << 20

//go:embed schemas/*.json
var schemaFiles embed.FS

// schemas compiles the schemas once.
var schemas = sync.OnceValues(func() (map[definition.Artifact]*jsonschema.Schema, error) {
	compiler := jsonschema.NewCompiler()
	compiler.UseLoader(jsonschema.SchemeURLLoader{}) // no files, no network
	compiled := map[definition.Artifact]*jsonschema.Schema{}
	for kind, version := range versions {
		name := fmt.Sprintf("schemas/%s.v%d.schema.json", kind, version)
		content, err := schemaFiles.ReadFile(name)
		if err != nil {
			return nil, err
		}
		document, err := jsonschema.UnmarshalJSON(bytes.NewReader(content))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if err := compiler.AddResource("https://tada.invalid/"+name, document); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if compiled[kind], err = compiler.Compile("https://tada.invalid/" + name); err != nil {
			return nil, err
		}
	}
	return compiled, nil
})

// InvalidError says what does not match the schema. The agent that made the
// content may see it, and it can have words of that agent.
type InvalidError struct {
	Kind     definition.Artifact
	Problems []string
}

func (e *InvalidError) Error() string {
	return fmt.Sprintf("this is not a valid artifact %s: %s", e.Kind, strings.Join(e.Problems, "; "))
}

func invalid(kind definition.Artifact, format string, args ...any) error {
	return &InvalidError{Kind: kind, Problems: []string{fmt.Sprintf(format, args...)}}
}

// check returns the content as it is stored: exactly what was checked, in one
// form only. A key that is there twice, for example, has one value then.
func check(kind definition.Artifact, content []byte) ([]byte, error) {
	all, err := schemas()
	if err != nil {
		return nil, err
	}
	schema, ok := all[kind]
	if !ok {
		return nil, fmt.Errorf("steps cannot write the artifact %q", kind)
	}
	if len(content) > maxContent {
		return nil, invalid(kind, "it is larger than %d MB", maxContent>>20)
	}
	if !utf8.Valid(content) {
		return nil, invalid(kind, "it is not valid UTF-8")
	}
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(content))
	if err != nil {
		return nil, invalid(kind, "it is not JSON: %v", err)
	}
	if err := schema.Validate(value); err != nil {
		var wrong *jsonschema.ValidationError
		if !errors.As(err, &wrong) {
			return nil, err
		}
		return nil, &InvalidError{Kind: kind, Problems: problems(nil, wrong)}
	}
	data, err := encode(value)
	if err == nil && len(data) > maxContent {
		err = invalid(kind, "it is larger than %d MB", maxContent>>20)
	}
	return data, err
}

// encode leaves < and > as they are. A patch has many, and nothing here is put
// into a page.
func encode(value any) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(value)
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), err
}

const maxProblems = 20

var english = message.NewPrinter(language.English)

// problems collects the innermost errors. The others only say that there is one
// inside.
func problems(found []string, e *jsonschema.ValidationError) []string {
	for _, cause := range e.Causes {
		found = problems(found, cause)
	}
	if len(e.Causes) > 0 || len(found) >= maxProblems {
		return found
	}
	text := e.ErrorKind.LocalizedString(english)
	if len(e.InstanceLocation) > 0 {
		text = strings.Join(e.InstanceLocation, ".") + ": " + text
	}
	if runes := []rune(text); len(runes) > 300 {
		text = string(runes[:299]) + "…"
	}
	return append(found, text)
}
