// Command docs writes the documentation as an HTML site that opens from disk,
// with the navigation of the contents pages. Its tests check that every link
// leads somewhere, and that a reader can find every page from docs/README.md.
//
// Usage: docs [directory]   (normally run as: make docs-site)
package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const repository = "https://github.com/mstarch-dk/tada"

func main() {
	log.SetFlags(0)
	out := "dist/docs"
	if len(os.Args) == 2 {
		out = os.Args[1]
	} else if len(os.Args) > 2 {
		log.Fatal("usage: docs [directory]")
	}
	if err := run(".", out); err != nil {
		log.Fatal(err)
	}
}

func run(root, out string) error {
	commit, err := git(root, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	pages, err := readPages(root)
	if err != nil {
		return err
	}
	files, remarks, err := build(root, commit, pages)
	if err != nil {
		return err
	}
	for file := range pages {
		if files[address(file)] == nil {
			delete(pages, file) // not in the site, so nobody sees its diagrams
		}
	}
	drawn, err := diagrams(root, filepath.Join(filepath.Dir(out), "docs-diagrams"), pages)
	if err != nil {
		return err
	}
	for name, picture := range drawn {
		files["diagrams/"+name] = picture
	}
	if err := write(out, files); err != nil {
		return err
	}
	for _, remark := range remarks {
		fmt.Println("REMARK:", remark)
	}
	if changed, err := git(root, "status", "--porcelain", "--", "*.md"); err == nil && changed != "" {
		fmt.Println("REMARK: there are changes without a commit. Links to GitHub show the commit before them.")
	}
	fmt.Printf("Open %s in a browser.\n", filepath.Join(out, "index.html"))
	return nil
}

// marker is in every directory that this command wrote, so that it never
// empties another one.
const marker = ".written-by-make-docs-site"

func write(out string, files map[string][]byte) error {
	old, err := os.ReadDir(out)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if _, err := os.Stat(filepath.Join(out, marker)); err != nil && len(old) > 0 {
		return fmt.Errorf("%s has files that make docs-site did not write, so it stays as it is", out)
	}
	if err := os.RemoveAll(out); err != nil {
		return err
	}
	files[marker] = nil
	for name, data := range files {
		file := filepath.Join(out, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(file, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func git(root string, args ...string) (string, error) {
	command := exec.Command("git", args...)
	command.Dir = root
	var problem bytes.Buffer
	command.Stderr = &problem
	out, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, problem.String())
	}
	return strings.TrimSpace(string(out)), nil
}
