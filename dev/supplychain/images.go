package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// pilotList names the images that run on the pilot.
const pilotList = "deploy/pilot-images.txt"

// notChecked are directories whose images are not tada's own supply chain.
var notChecked = []string{
	"dev/fixtures/", // example repositories that agents work on
	"docs/",         // records of studies; nothing runs them
	"backlog/",
	"plans/",
}

// builtHere are images that are never pulled, so they have no digest to pin.
var builtHere = []string{
	"sample",      // the Tiltfile builds it and replaces the name
	"mcp-fixture", // so does dev/kind/app.sh, with a digest
}

// sameTag are images of one product that only work together at one version.
var sameTag = [][2]string{{"temporalio/server", "temporalio/admin-tools"}}

// pinned has a tag, which says what it is, and a digest, which decides what is
// pulled.
var pinned = regexp.MustCompile(`^([^\s:@]+(?::\d+/[^\s:@]+)?):([\w.-]+)@(sha256:[0-9a-f]{64})$`)

// reference is one place that names an image.
type reference struct {
	file  string
	line  int
	image string
}

// split returns the parts of a pinned image.
func split(image string) (name, tag, digest string, ok bool) {
	m := pinned.FindStringSubmatch(image)
	if m == nil {
		return "", "", "", false
	}
	return m[1], m[2], m[3], true
}

// sideBySide are images of which images/toolchains has more than one major
// version, because repositories need different ones.
var sideBySide = []string{"node"}

// variant names an image without its version, such as golang:0.0.0-alpine.
// Two variants of one image may differ, two references to one variant may not.
// Of an image in sideBySide, each major version is a variant of its own.
func variant(name, tag string) string {
	major := ""
	if at := number.FindStringIndex(tag); at != nil && slices.Contains(sideBySide, name) {
		major, tag = tag[:at[1]], tag[at[1]:]
	}
	return name + ":" + major + number.ReplaceAllString(tag, "0")
}

// problems returns what is wrong with the references of a repository.
func problems(refs []reference) []string {
	var found []string
	first := map[string]reference{}
	tags := map[string]string{}
	for _, ref := range refs {
		name, tag, _, ok := split(ref.image)
		if !ok {
			found = append(found, fmt.Sprintf("%s:%d: %q is not pinned; write name:tag@sha256:digest", ref.file, ref.line, ref.image))
			continue
		}
		tags[name] = tag
		key := variant(name, tag)
		if other, seen := first[key]; seen && other.image != ref.image {
			found = append(found, fmt.Sprintf("%s:%d: %s differs from %s:%d; use one version of an image everywhere", ref.file, ref.line, name, other.file, other.line))
		} else if !seen {
			first[key] = ref
		}
	}
	for _, pair := range sameTag {
		if tags[pair[0]] != tags[pair[1]] {
			found = append(found, fmt.Sprintf("%s has tag %q and %s has %q; keep them equal", pair[0], tags[pair[0]], pair[1], tags[pair[1]]))
		}
	}
	return found
}

// references finds every image that the files of the repository name.
func references(root string) ([]reference, error) {
	files, err := repositoryFiles(root)
	if err != nil {
		return nil, err
	}
	var refs []reference
	for _, file := range files {
		if slices.ContainsFunc(notChecked, func(dir string) bool { return strings.HasPrefix(file, dir) }) {
			continue
		}
		content, err := os.ReadFile(filepath.Join(root, file))
		if errors.Is(err, os.ErrNotExist) {
			continue // deleted, but not yet committed
		}
		if err != nil {
			return nil, err
		}
		found, err := inFile(file, string(content))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		refs = append(refs, found...)
	}
	return slices.DeleteFunc(refs, func(r reference) bool { return slices.Contains(builtHere, r.image) }), nil
}

// repositoryFiles lists the files that git knows, and new ones it does not ignore.
func repositoryFiles(root string) ([]string, error) {
	cmd := exec.Command("git", "ls-files", "--cached", "--others", "--exclude-standard", "-z")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	files := strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })
	// Another worktree inside this one is listed as a directory.
	return slices.DeleteFunc(files, func(f string) bool { return strings.HasSuffix(f, "/") }), nil
}

func inFile(file, content string) ([]reference, error) {
	base := path.Base(file)
	switch {
	case base == "Dockerfile" || base == "Containerfile" || strings.HasSuffix(base, ".Dockerfile") || strings.HasPrefix(base, "Dockerfile.") && base != "Dockerfile.dockerignore":
		return inDockerfile(file, content), nil
	case strings.HasPrefix(file, "deploy/helm/") && strings.Contains(file, "/templates/"):
		return inTemplate(file, content), nil
	case strings.HasSuffix(base, ".yaml") || strings.HasSuffix(base, ".yml"):
		return inYAML(file, content)
	case strings.HasSuffix(base, ".sh"):
		return inScript(file, content), nil
	case file == pilotList:
		list, err := pilotImages(content)
		var refs []reference
		for _, image := range list {
			refs = append(refs, reference{file, image.line, image.image})
		}
		return refs, err
	}
	return nil, nil
}

var (
	syntaxLine = regexp.MustCompile(`(?i)^#\s*syntax\s*=\s*(\S+)`)
	fromLine   = regexp.MustCompile(`(?i)^\s*FROM\s+(?:--\S+\s+)*(\S+)(?:\s+AS\s+(\S+))?`)
	fromOption = regexp.MustCompile(`(?i)(?:--from=|[,=\s]from=)([^\s,]+)`)
)

// inDockerfile finds base images, and images that files are copied or mounted from.
func inDockerfile(file, content string) []reference {
	var refs []reference
	stages := []string{"scratch"}
	add := func(line int, image string) {
		if !slices.Contains(stages, strings.ToLower(image)) {
			refs = append(refs, reference{file, line, image})
		}
	}
	for i, line := range strings.Split(content, "\n") {
		if m := syntaxLine.FindStringSubmatch(line); m != nil {
			add(i+1, m[1])
		}
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if m := fromLine.FindStringSubmatch(line); m != nil {
			add(i+1, m[1])
			if m[2] != "" {
				stages = append(stages, strings.ToLower(m[2]))
			}
			continue
		}
		for _, m := range fromOption.FindAllStringSubmatch(line, -1) {
			if strings.Trim(m[1], "0123456789") != "" { // a number is a stage
				add(i+1, m[1])
			}
		}
	}
	return refs
}

var (
	templateImage = regexp.MustCompile(`(?:^|[\s{,-])\w*[iI]mage:\s*([^\s#{][^\s#,}]*|\{\{.*?\}\})`)
	templateValue = regexp.MustCompile(`^\{\{-?\s*(\.Values\.[\w.]+|include "tada\.(image|workerImage)" \.)\s*-?\}\}$`)
)

// inTemplate finds images written into a chart's template. An image from the
// values is found there; tada's own is checked by the chart when it is installed.
func inTemplate(file, content string) []reference {
	var refs []reference
	for i, line := range strings.Split(content, "\n") {
		for _, m := range templateImage.FindAllStringSubmatch(line, -1) {
			if !templateValue.MatchString(m[1]) {
				refs = append(refs, reference{file, i + 1, strings.Trim(m[1], `"'`)})
			}
		}
	}
	return refs
}

// ownImage is an image of tada on the servers of the pilot. It is in no
// registry; start.sh there refuses everything but a digest (ADR-0020, ADR-0024).
var ownImage = regexp.MustCompile(`^\$\{(TADA|WORKER|MIGRATIONS)_IMAGE:\?[^{}]*\}$`)

// inYAML finds the values of every key named image or ending in Image.
func inYAML(file, content string) ([]reference, error) {
	var refs []reference
	var walk func(node *yaml.Node)
	walk = func(node *yaml.Node) {
		if node.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(node.Content); i += 2 {
				key, value := node.Content[i], node.Content[i+1]
				// An alias repeats a value that is checked where it is defined. An
				// empty value is set at install time.
				isImage := key.Value == "image" || strings.HasSuffix(key.Value, "Image")
				if isImage && value.Kind == yaml.ScalarNode && value.Value != "" && !ownImage.MatchString(value.Value) {
					refs = append(refs, reference{file, value.Line, value.Value})
				}
			}
		}
		for _, child := range node.Content {
			walk(child)
		}
	}
	decoder := yaml.NewDecoder(strings.NewReader(content))
	for {
		var document yaml.Node
		err := decoder.Decode(&document)
		if errors.Is(err, io.EOF) {
			return refs, nil
		}
		if err != nil {
			return nil, err
		}
		walk(&document)
	}
}

var scriptImage = regexp.MustCompile(`^\s*(?:readonly |export )?(?:\w+_)?(?:IMAGE|image)=["']?([^\s"'(]+)`)

// inScript finds constants such as REGISTRY_IMAGE=... and node_image=...; a value
// with a $ is computed, from something that is checked itself.
func inScript(file, content string) []reference {
	var refs []reference
	for i, line := range strings.Split(content, "\n") {
		if m := scriptImage.FindStringSubmatch(line); m != nil && !strings.Contains(m[1], "$") {
			refs = append(refs, reference{file, i + 1, m[1]})
		}
	}
	return refs
}

// pilotImage is one line of the list: what the image is for, and its name.
type pilotImage struct {
	line  int
	role  string // platform or sandbox
	image string
}

func pilotImages(content string) ([]pilotImage, error) {
	var list []pilotImage
	for i, line := range strings.Split(content, "\n") {
		line, _, _ = strings.Cut(line, "#")
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 2 || (fields[0] != "platform" && fields[0] != "sandbox") {
			return nil, fmt.Errorf("line %d: want \"platform image\" or \"sandbox image\"", i+1)
		}
		list = append(list, pilotImage{i + 1, fields[0], fields[1]})
	}
	if len(list) == 0 {
		return nil, errors.New("names no images")
	}
	return list, nil
}
