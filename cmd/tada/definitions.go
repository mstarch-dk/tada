package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"tada/internal/pipeline"
	"tada/internal/platformconfig"
)

// signDefinitions releases what is on main of platform-config (ADR-0036). It
// runs on the machine of the owner, with git and the key of the owner, and asks
// no server of tada.
func signDefinitions(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("tada definitions sign", flag.ContinueOnError)
	flags.SetOutput(stderr)
	key := flags.String("key", "", "file with your SSH key for definitions")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 || *key == "" {
		return errors.New("want --key <file> and the directory with your clone of platform-config")
	}
	keyFile, err := filepath.Abs(*key)
	if err != nil {
		return err
	}
	dir := flags.Arg(0)
	git := func(show bool, args ...string) (string, error) {
		// A pager could hide a part of what is signed, and so could a filter.
		command := exec.CommandContext(ctx, "git", append([]string{"--no-pager", "-C", dir}, args...)...)
		command.Stdin, command.Stderr = os.Stdin, stderr
		if show {
			command.Stdout = os.Stdout
			return "", command.Run()
		}
		out, err := command.Output()
		return string(out), err
	}
	if _, err := git(false, "fetch", "--quiet", "origin", "+refs/heads/main:refs/remotes/origin/main", "refs/tags/*:refs/tags/*"); err != nil {
		return fmt.Errorf("git fetch: %w", err)
	}
	out, err := git(false, "rev-parse", "--verify", "refs/remotes/origin/main")
	if err != nil {
		return err
	}
	commit := strings.TrimSpace(out)
	files, err := definitionsAt(git, commit)
	if err != nil {
		return err
	}
	set, err := files.Load()
	if err != nil {
		return fmt.Errorf("the definitions on main are not valid:\n%w", err)
	}
	if err := pipeline.Supported(set); err != nil {
		return fmt.Errorf("tada cannot run the definitions on main: %w", err)
	}
	if out, err = git(false, "for-each-ref", "--format=%(refname:strip=2)", "refs/tags"); err != nil {
		return err
	}
	last := lastVersion(out)
	next := "v" + strconv.Itoa(last+1)

	before := "4b825dc642cb6eb9a060e54bf8d69288fbee4904" // git's empty tree
	if last > 0 {
		before = "refs/tags/v" + strconv.Itoa(last)
		old, err := definitionsAt(git, before)
		if err != nil {
			return err
		}
		if old.SHA256() == files.SHA256() {
			return fmt.Errorf("main has the definitions of v%d: there is nothing to sign", last)
		}
	}
	if _, err := git(true, "diff", "--no-ext-diff", "--no-textconv", "--text", "--no-renames", before, commit, "--"); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stderr, "\nThis is everything that changes since v%d. Sign it as %s? [y/N] ", last, next)
	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	if answer = strings.TrimSpace(answer); answer != "y" && answer != "Y" {
		return errors.New("nothing was signed")
	}
	if _, err := git(true, "-c", "gpg.format=ssh", "-c", "gpg.ssh.program=ssh-keygen", "-c", "user.signingkey="+keyFile, "tag", "--sign",
		"--message", "Definitions "+next+"\n\n"+platformconfig.HashLine(files.SHA256()), next, commit); err != nil {
		return fmt.Errorf("git tag: %w", err)
	}
	if _, err := git(true, "push", "--quiet", "origin", "refs/tags/"+next); err != nil {
		return fmt.Errorf("%s is signed, but not in Forgejo yet: git push origin %s: %w", next, next, err)
	}
	printLine("Signed", next, files.SHA256())
	return nil
}

// definitionsAt reads the definitions of a commit, as the synchronisation does.
func definitionsAt(git func(bool, ...string) (string, error), commit string) (platformconfig.Files, error) {
	out, err := git(false, "ls-tree", "-r", "-z", "--full-tree", commit)
	if err != nil {
		return nil, err
	}
	files := platformconfig.Files{}
	for entry := range strings.SplitSeq(strings.TrimSuffix(out, "\x00"), "\x00") {
		about, name, ok := strings.Cut(entry, "\t")
		parts := strings.Fields(about)
		if !ok || len(parts) != 3 || name == "README.md" {
			continue
		}
		if parts[0] != "100644" && parts[0] != "100755" {
			return nil, fmt.Errorf("%s is not a file", name)
		}
		if files[name], err = git(false, "cat-file", "blob", parts[2]); err != nil {
			return nil, err
		}
	}
	return files, nil
}

var versionTag = regexp.MustCompile(`^v([1-9][0-9]{0,8})$`)

// lastVersion finds the highest number in a list of tags.
func lastVersion(tags string) int {
	last := 0
	for tag := range strings.Lines(tags) {
		if found := versionTag.FindStringSubmatch(strings.TrimSpace(tag)); found != nil {
			n, _ := strconv.Atoi(found[1])
			last = max(last, n)
		}
	}
	return last
}
