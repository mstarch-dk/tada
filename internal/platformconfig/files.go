// Package platformconfig brings the definitions of the repository
// platform-config into Postgres, as versions that never change, and finds the one
// that a run follows (TASK-21.4, TASK-21.34, ADR-0036, threat T17). See README.md.
package platformconfig

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"testing/fstest"

	"tada/internal/agentrun"
	"tada/internal/definition"
)

// Files are definitions by their path, such as gates/tests.yaml.
type Files map[string]string

// Read returns all files of a file system, such as definitions.Files.
func Read(from fs.FS) (Files, error) {
	files := Files{}
	err := fs.WalkDir(from, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := fs.ReadFile(from, name)
		files[name] = string(content)
		return err
	})
	return files, err
}

// SHA256 is the hash of all files. It is that of the output of sha256sum for
// them, sorted by path, so a person can compute it without tada.
func (f Files) SHA256() string {
	var list strings.Builder
	for _, name := range slices.Sorted(maps.Keys(f)) {
		fmt.Fprintf(&list, "%s  %s\n", hash(f[name]), name)
	}
	return hash(list.String())
}

func hash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// Load checks the definitions, as this version of tada understands them.
func (f Files) Load() (*definition.Set, error) {
	files := fstest.MapFS{}
	for name, content := range f {
		files[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return definition.Load(files, definition.Known)
}

// Used returns a pipeline and everything that it names, without versions.
func (f Files) Used(set *definition.Set, pipeline string) ([]agentrun.Definition, error) {
	found, ok := set.Pipelines[pipeline]
	if !ok {
		return nil, fmt.Errorf("there is no pipeline %s", pipeline)
	}
	names := map[string]bool{file("pipeline", pipeline): true}
	var walk func(steps []definition.Step)
	walk = func(steps []definition.Step) {
		for _, step := range steps {
			if step.Agent != "" {
				names[file("agent", step.Agent)] = true
				names[file("prompt", set.Agents[step.Agent].Prompt)] = true
				for _, guide := range set.Agents[step.Agent].Guides {
					names[file("guide", guide)] = true
				}
			}
			for _, stage := range step.Stages {
				for _, gate := range stage {
					names[file("gate", gate)] = true
				}
			}
			walk(step.Steps)
		}
	}
	walk(found.Steps)
	var used []agentrun.Definition
	for _, name := range slices.Sorted(maps.Keys(names)) {
		content, ok := f[name]
		if !ok {
			return nil, fmt.Errorf("the pipeline %s needs %s, which does not exist", pipeline, name)
		}
		used = append(used, agentrun.Definition{
			Kind: strings.TrimSuffix(path.Dir(name), "s"), Name: strings.TrimSuffix(path.Base(name), ".yaml"), SHA256: hash(content),
		})
	}
	return used, nil
}

// file is where a definition is. The directory of a kind is its plural.
func file(kind, name string) string { return kind + "s/" + name + ".yaml" }
