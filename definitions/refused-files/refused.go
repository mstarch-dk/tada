package refusedfiles

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// messages of ADR-0006. They are fixed, because they can appear outside tada.
var messages = map[string]string{
	"R1": "It needs a database migration or changes stored data. tada cannot check whether that is safe for your existing data. Affected files: {paths}. What you can do: write and merge the migration yourself, then open a task for the code that uses it.",
	"R2": "It changes infrastructure or deployment. tada cannot check what such a change would replace or delete. Affected files: {paths}. What you can do: make this change yourself. If application code must change too, open a separate task for that part.",
	"R3": "It needs changes in more than one repository, and tada works in one at a time. What you can do: open one task per repository, and start the next one when the change it depends on is merged.",
	"R4": "The result has to be judged by eye, and tada only checks what a test can measure. Affected files: {paths}. What you can do: make the visual change yourself. If logic behind it must change, open a task that describes the expected behaviour.",
	"R5": "It touches security-sensitive code, such as login, permissions or cryptography. This needs a design review by a person, which tada does not support yet. Affected files: {paths}. What you can do: have someone who knows this code make the change. tada can add tests for the current behaviour in a separate task.",
	"R6": "It changes files that control how tada's work is checked, such as CI configuration. tada never changes these. Affected files: {paths}. What you can do: make this change yourself. The list of protected files is in definitions/protected-paths.",
	"R7": "It does not fit a type of work that tada supports: bug fix, small feature, added tests, refactoring or dependency upgrade. What you can do: describe it as one of these with a result that a test can check, or do it without tada.",
}

// Message of a refused type, for a change of these files. Without files it is the
// one for a request, before there is a change.
func Message(id, files string) string {
	message := messages[id]
	if files == "" {
		message = strings.Replace(message, " Affected files: {paths}.", "", 1)
	}
	return "tada did not take this task. " + strings.ReplaceAll(message, "{paths}", files) + " Nothing was changed in your repository."
}

// Kind says how a type of work that tada refuses looks in a change.
type Kind struct {
	Paths       []string         `yaml:"paths"`
	Lines       []string         `yaml:"lines"`
	Expressions []*regexp.Regexp `yaml:"-"` // the lines, compiled
}

// inFiles are the types that a file of this package can have. R6 has its own list,
// and R3 and R7 cannot be seen in a file.
var inFiles = []string{"R1", "R2", "R4", "R5"}

// For returns what is refused in a repository, by the name of its environment.
func For(repository string) (map[string]Kind, error) {
	all := map[string]Kind{}
	for _, name := range []string{"common", repository} {
		content, err := files.ReadFile(name + ".yaml")
		if name != "common" && (errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrInvalid)) {
			continue
		}
		if err != nil {
			return nil, err
		}
		found, err := parse(content)
		if err != nil {
			return nil, fmt.Errorf("refused files of %s: %w", name, err)
		}
		for id, k := range found {
			all[id] = Kind{
				Paths: slices.Concat(all[id].Paths, k.Paths), Lines: slices.Concat(all[id].Lines, k.Lines),
				Expressions: slices.Concat(all[id].Expressions, k.Expressions),
			}
		}
	}
	return all, nil
}

func parse(content []byte) (map[string]Kind, error) {
	found := map[string]Kind{}
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)
	if err := decoder.Decode(&found); err != nil {
		return nil, err
	}
	for id, k := range found {
		if !slices.Contains(inFiles, id) {
			return nil, fmt.Errorf("%s is not a type that this file can have", id)
		}
		if len(k.Paths)+len(k.Lines) == 0 || slices.Contains(k.Paths, "") || slices.Contains(k.Lines, "") {
			return nil, fmt.Errorf("%s has nothing, or an empty entry", id)
		}
		for _, line := range k.Lines {
			expression, err := regexp.Compile(line)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", id, err)
			}
			k.Expressions = append(k.Expressions, expression)
		}
		found[id] = k
	}
	return found, nil
}
