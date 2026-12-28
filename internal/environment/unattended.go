package environment

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// WorkflowReach says what the code of an agent could reach through a workflow of
// GitHub Actions: secrets, and a token that may write (ADR-0040). It returns
// nothing for a workflow that no branch and no pull request of tada can start.
// branches is what the names of its branches begin with. What cannot be read or
// is not known counts as reachable.
func WorkflowReach(content []byte, branches string) (reach []string, err error) {
	starts, err := reachable(content, branches)
	if err != nil || !starts {
		return nil, err
	}
	secrets, rights, err := scanWorkflow(content)
	return slices.Concat(secrets, rights), err
}

// reachable says whether a branch or a pull request of tada can start a workflow.
func reachable(content []byte, branches string) (bool, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	var document, more yaml.Node
	if err := decoder.Decode(&document); err != nil {
		return false, err
	}
	if err := decoder.Decode(&more); !errors.Is(err, io.EOF) {
		return false, errors.New("it has more than one document")
	}
	if hasAlias(&document) {
		return false, errors.New("it has a YAML alias, which tada does not follow")
	}
	return startable(&document, branches), nil
}

func hasAlias(node *yaml.Node) bool {
	return node.Kind == yaml.AliasNode || slices.ContainsFunc(node.Content, hasAlias)
}

// harmless events happen without a branch or a pull request of tada, and then
// run what is on the default branch, or on a tag or commit that a person chose.
var harmless = []string{"schedule", "workflow_dispatch", "release"}

func startable(document *yaml.Node, branches string) bool {
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return true
	}
	on := value(document.Content[0], "on")
	if on == nil {
		return true
	}
	switch on.Kind {
	case yaml.ScalarNode:
		return !slices.Contains(harmless, on.Value)
	case yaml.SequenceNode:
		return len(on.Content) == 0 || slices.ContainsFunc(on.Content, func(n *yaml.Node) bool { return !slices.Contains(harmless, n.Value) })
	case yaml.MappingNode:
		for i := 0; i+1 < len(on.Content); i += 2 {
			event, filter := on.Content[i].Value, on.Content[i+1]
			if !slices.Contains(harmless, event) && (event != "push" || pushed(filter, branches)) {
				return true
			}
		}
		return len(on.Content) == 0
	}
	return true
}

// pushed says whether a push to a branch of tada can match the filter. Without a
// filter for branches, one for tags leaves all branches out.
func pushed(filter *yaml.Node, branches string) bool {
	if filter.Kind != yaml.MappingNode || value(filter, "branches-ignore") != nil {
		return true
	}
	names := value(filter, "branches")
	if names == nil {
		return value(filter, "tags") == nil && value(filter, "tags-ignore") == nil
	}
	list := names.Content
	if names.Kind == yaml.ScalarNode {
		list = []*yaml.Node{names}
	}
	return len(list) == 0 || slices.ContainsFunc(list, func(n *yaml.Node) bool {
		return n.Kind != yaml.ScalarNode || strings.ContainsAny(n.Value, `*?+[]!\`) || strings.HasPrefix(n.Value, branches)
	})
}

// value of a key, or nil. A key that is there twice gives something that no
// filter takes for harmless.
func value(node *yaml.Node, key string) (found *yaml.Node) {
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value != key {
			continue
		}
		if found != nil {
			return &yaml.Node{}
		}
		found = node.Content[i+1]
	}
	return found
}
