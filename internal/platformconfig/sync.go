package platformconfig

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"tada/internal/gen/db"
	"tada/internal/gitclone"
)

// Interval between two looks at the repository.
const Interval = time.Minute

const (
	maxFile  = 256 << 10 // as in internal/definition
	maxFiles = 500
	maxTag   = 16 << 10 // as in the table
)

// Sync stores the versions that the owner has signed in platform-config. Two at
// the same time do no harm.
type Sync struct {
	Store
	// Remote is the branch main of platform-config, for tada-bot.
	Remote gitclone.Remote
	// Interval between two rounds; zero means the constant.
	Interval time.Duration

	said map[string]string // the refusals that are in the log
}

// Refusal is a tag that is not a version, and why.
type Refusal struct{ Tag, Why string }

// Run works until the context ends. A refusal is in the log once.
func (s *Sync) Run(ctx context.Context) {
	for {
		refused, err := s.Round(ctx)
		if err != nil && ctx.Err() == nil {
			log.Printf("definitions: %v", err)
		}
		if err == nil {
			said := map[string]string{}
			for _, r := range refused {
				if s.said[r.Tag] != r.Why {
					log.Printf("definitions: refused %s: %s", r.Tag, r.Why)
				}
				said[r.Tag] = r.Why
			}
			s.said = said
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(cmp.Or(s.Interval, Interval)):
		}
	}
}

// refused is an error about one tag, which trying again does not repair.
type refused struct{ why string }

func (r refused) Error() string { return r.why }

func refuse(format string, args ...any) error { return refused{fmt.Sprintf(format, args...)} }

// Round looks at all tags once. A tag that is refused does not stop the others.
func (s *Sync) Round(ctx context.Context) ([]Refusal, error) {
	dir, err := os.MkdirTemp("", "tada-definitions-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	clone, err := gitclone.Open(ctx, dir, s.Remote)
	if err != nil {
		return nil, err
	}
	main, err := clone.Fetch(ctx, s.Remote, "refs/heads/main")
	if err != nil {
		return nil, err
	}
	if _, err := clone.Run(ctx, "fetch", "--quiet", "--no-tags", "--no-recurse-submodules", "--no-write-fetch-head",
		"--", s.Remote.URL, "+refs/tags/*:refs/tags/*"); err != nil {
		return nil, err
	}
	out, err := clone.Run(ctx, "for-each-ref", "--format=%(objecttype) %(objectname) %(refname:strip=2)", "refs/tags")
	if err != nil {
		return nil, err
	}
	rows, err := db.New(s.Pool).ListDefinitionVersions(ctx)
	if err != nil {
		return nil, err
	}
	stored := map[int]string{}
	for _, row := range rows {
		stored[int(row.Version)] = row.Signed
	}
	var refusals []Refusal
	for line := range strings.Lines(out) {
		fields := strings.SplitN(strings.TrimSpace(line), " ", 3)
		if len(fields) != 3 {
			return nil, fmt.Errorf("git for-each-ref: unexpected answer %q", line)
		}
		err := s.tag(ctx, clone, main, fields[0], fields[1], fields[2], stored)
		if why := (refused{}); errors.As(err, &why) || errors.Is(err, gitclone.ErrRefused) {
			refusals = append(refusals, Refusal{fields[2], err.Error()})
		} else if err != nil {
			return refusals, err
		}
	}
	return refusals, nil
}

// tag stores the version of one tag, unless it exists.
func (s *Sync) tag(ctx context.Context, clone *gitclone.Clone, main, kind, object, name string, stored map[int]string) error {
	if kind != "tag" {
		return refuse("it has no signature")
	}
	if size, err := clone.Run(ctx, "cat-file", "-s", object); err != nil {
		return err
	} else if n, err := strconv.Atoi(strings.TrimSpace(size)); err != nil || n > maxTag {
		return refuse("it is larger than %d KB", maxTag>>10)
	}
	signed, err := clone.Run(ctx, "cat-file", "tag", object)
	if err != nil {
		return err
	}
	found, err := s.Signers.verify(signed)
	if err != nil {
		return refuse("%v", err)
	}
	// Forgejo's name of the tag is not signed, only that in its text.
	if want := "v" + strconv.Itoa(found.Version); name != want {
		return refuse("the signature is for %s", want)
	}
	if before, ok := stored[found.Version]; ok {
		if before != signed {
			return refuse("version %d exists already, and cannot be changed; sign the next number", found.Version)
		}
		return nil
	}
	if merged, err := clone.IsAncestor(ctx, found.Commit, main); err != nil {
		return err
	} else if !merged {
		return refuse("its commit is not on main, so nobody has approved it there")
	}
	files, err := FromCommit(ctx, clone, found.Commit)
	if err != nil {
		return err
	}
	if files.SHA256() != found.SHA256 {
		return refuse("the definitions have the SHA-256 %s, and %s was signed", files.SHA256(), found.SHA256)
	}
	if _, err := s.load(files); err != nil {
		return refuse("this version of tada cannot use it:\n%v", err)
	}
	content, err := json.Marshal(files)
	if err != nil {
		return err
	}
	added, err := db.New(s.Pool).CreateDefinitionVersion(ctx, db.CreateDefinitionVersionParams{
		Version: int32(found.Version), Sha256: found.SHA256, CommitSha: found.Commit, Files: content, Signed: signed, //nolint:gosec // at most 9 digits
	})
	if added > 0 {
		log.Printf("definitions: stored version %d", found.Version)
	}
	return err
}

// FromCommit returns the definitions of a commit of platform-config: everything
// except its README.md. A link or another file is refused, here or by Load.
func FromCommit(ctx context.Context, clone *gitclone.Clone, commit string) (Files, error) {
	list, err := clone.List(ctx, commit)
	if err != nil {
		return nil, err
	}
	if len(list) > maxFiles {
		return nil, refuse("it has more than %d files", maxFiles)
	}
	files := Files{}
	for _, f := range list {
		if f.Path == "README.md" {
			continue
		}
		if files[f.Path], err = clone.Content(ctx, f, maxFile); err != nil {
			return nil, err
		}
		if !utf8.ValidString(files[f.Path]) || strings.Contains(files[f.Path], "\x00") {
			return nil, refuse("%q is not a text", f.Path)
		}
	}
	return files, nil
}
