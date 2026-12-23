// Command limits checks the list of limits in docs/limits/limits.yaml against
// the code, and writes the page docs/limits/README.md from it.
//
// Usage: limits write | check | find <text>   (normally run as: make limits,
// make limits-check, make limits-find TEXT="...")
package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

const (
	listFile = "docs/limits/limits.yaml"
	pageFile = "docs/limits/README.md"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		log.Fatal("usage: limits write | check | find <text>")
	}
	if err := run(".", os.Args[1], strings.Join(os.Args[2:], " ")); err != nil {
		log.Fatal(err)
	}
}

func run(root, command, text string) error {
	l, err := load(filepath.Join(root, listFile))
	if err != nil {
		return err
	}
	switch command {
	case "write":
		if err := os.WriteFile(filepath.Join(root, pageFile), []byte(l.page()), 0o644); err != nil {
			return err
		}
		return errors.Join(l.check(root)...)
	case "check":
		return remark(root, l)
	case "find":
		fmt.Print(l.answer(text))
		return nil
	}
	return fmt.Errorf("unknown command %q", command)
}

// remark names what looks like a limit and is not in the list. It is only a
// remark: a person decides whether it belongs there.
func remark(root string, l *list) error {
	sites, err := scan(root)
	if err != nil {
		return err
	}
	missing := l.missing(sites)
	for _, s := range missing {
		fmt.Printf("%s:%d: %s\n", s.file, s.line, s.text)
	}
	if len(missing) > 0 {
		fmt.Printf("REMARK: not in %s, and it looks like a limit: %d. Add it, or name it under left_out with the reason.\n", listFile, len(missing))
	}
	return nil
}
