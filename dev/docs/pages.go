package main

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

const hub = "docs/README.md"

// notRead are Markdown files that are not documentation of tada: input of
// tests, copies of other repositories, and records of Backlog.md, which only
// its own command changes.
var notRead = regexp.MustCompile(`^(backlog|\.claude)/|/testdata/|^dev/fixtures/[^/]+/|^dev/bugfix/malicious-|^evals/.*/task\.md$`)

// readPages returns the documentation: the path of each file, and its text.
func readPages(root string) (map[string]string, error) {
	command := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", "*.md")
	command.Dir = root
	out, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("list the Markdown files: %w", err)
	}
	all := map[string]string{}
	for file := range strings.SplitSeq(strings.Trim(string(out), "\x00"), "\x00") {
		if notRead.MatchString(file) {
			continue
		}
		text, err := os.ReadFile(filepath.Join(root, file))
		if os.IsNotExist(err) {
			continue // deleted, and not committed yet
		}
		if err != nil {
			return nil, err
		}
		all[file] = string(text)
	}
	if _, ok := all[hub]; !ok {
		return nil, fmt.Errorf("%s does not exist", hub)
	}
	return all, nil
}

var linkText = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)

// anchor returns the name that GitHub gives to a heading.
func anchor(heading string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '-', r == '_', unicode.IsLetter(r), unicode.IsNumber(r):
			return unicode.ToLower(r)
		}
		return -1
	}, linkText.ReplaceAllString(heading, "$1"))
}

// target returns the file that a link on a page leads to, and the anchor. A
// directory stands for its README.md, if it has one.
func target(root, from, link string) (file, fragment string, err error) {
	link, fragment, _ = strings.Cut(link, "#")
	if link, err = url.PathUnescape(link); err != nil {
		return "", "", err
	}
	if link == "" {
		return from, fragment, nil
	}
	file = path.Join(path.Dir(from), link)
	info, err := os.Stat(filepath.Join(root, file))
	if err != nil {
		return "", "", fmt.Errorf("%s does not exist", file)
	}
	if readme := path.Join(file, "README.md"); info.IsDir() {
		if _, err := os.Stat(filepath.Join(root, readme)); err == nil {
			file = readme
		}
	}
	return file, fragment, nil
}
