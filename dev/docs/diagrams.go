package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	mermaid = regexp.MustCompile("(?ms)^[ \t]*```mermaid[ \t]*\n(.*?)^[ \t]*```[ \t]*$")
	// The image has one home, where the weekly round updates it.
	mermaidImage = regexp.MustCompile(`(?m)^IMAGE=(\S+@sha256:[0-9a-f]{64})$`)
)

// diagramName is the file of a diagram. It changes with the diagram.
func diagramName(source string) string {
	var lines []string
	for line := range strings.Lines(source) {
		lines = append(lines, strings.TrimSpace(line)) // a list indents its diagrams
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(lines, "\n"))))[:20] + ".svg"
}

// diagrams returns the pictures of all Mermaid diagrams. Those that did not
// change come from the directory kept, because drawing takes seconds for each.
func diagrams(root, kept string, pages map[string]string) (map[string][]byte, error) {
	script, err := os.ReadFile(filepath.Join(root, "dev/diagrams-check.sh"))
	if err != nil {
		return nil, err
	}
	image := mermaidImage.FindSubmatch(script)
	if image == nil {
		return nil, fmt.Errorf("dev/diagrams-check.sh has no IMAGE with a digest")
	}
	kept = filepath.Join(kept, fmt.Sprintf("%x", sha256.Sum256(image[1]))[:12])
	if err := os.MkdirAll(kept, 0o755); err != nil {
		return nil, err
	}

	all := map[string]bool{}
	var missing []string // names, in the order of the file for the image
	var text strings.Builder
	for _, page := range pages {
		for _, found := range mermaid.FindAllStringSubmatch(page, -1) {
			name := diagramName(found[1])
			if all[name] {
				continue
			}
			all[name] = true
			if _, err := os.Stat(filepath.Join(kept, name)); err != nil {
				missing = append(missing, name)
				fmt.Fprintf(&text, "```mermaid\n%s\n```\n\n", strings.TrimRight(found[1], "\n"))
			}
		}
	}
	if len(missing) > 0 {
		if err := draw(string(image[1]), text.String(), kept, missing); err != nil {
			return nil, err
		}
	}
	pictures := map[string][]byte{}
	for name := range all {
		if pictures[name], err = os.ReadFile(filepath.Join(kept, name)); err != nil {
			return nil, err
		}
	}
	return pictures, nil
}

func draw(image, text, kept string, names []string) error {
	fmt.Printf("Drawing %d diagrams. Later builds keep them.\n", len(names))
	work, err := os.MkdirTemp("", "tada-docs-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()
	if err := os.WriteFile(filepath.Join(work, "all.md"), []byte(text), 0o644); err != nil {
		return err
	}
	// No network: the diagrams need nothing from outside.
	command := exec.Command("docker", "run", "--rm", "--network", "none",
		"--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()), "--env", "HOME=/tmp", "--volume", work+":/data",
		image, "--backgroundColor", "transparent", "--input", "/data/all.md", "--output", "/data/all.svg")
	if out, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("draw the diagrams (make diagrams-check names the wrong one): %w\n%s", err, out)
	}
	for i, name := range names {
		picture, err := os.ReadFile(filepath.Join(work, fmt.Sprintf("all-%d.svg", i+1)))
		if err != nil {
			return fmt.Errorf("a diagram is missing: %w", err)
		}
		if err := os.WriteFile(filepath.Join(kept, name), picture, 0o644); err != nil {
			return err
		}
	}
	return nil
}
