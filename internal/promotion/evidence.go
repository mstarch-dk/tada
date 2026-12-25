package promotion

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tada/internal/backlog"
	"tada/internal/changelimits"
	"tada/internal/gates/rule"
	"tada/internal/gen/db"
	"tada/internal/gitclone"
)

// Prefix is where the evidence is in the bucket for artifacts. The service api
// may read there and nowhere else.
const Prefix = "changes/"

// Types of artifacts. The second one names files whose content it does not show;
// the approver must confirm that. The third is from before ADR-0042: it does not
// say everything that is missing, and cannot be approved.
const (
	typeEvidence       = "change"
	typeEvidencePartly = "change_partly"
	typeEvidenceCut    = "change_cut"
)

const (
	maxDiff        = 1 << 20 // that a page shows; what is left can be downloaded
	maxExplanation = 8000    // characters
	maxObject      = 16 << 20
	maxFileDiff    = 32 << 20          // of one file, in memory
	maxDownload    = 6*maxFileDiff + 1 // a byte that is not UTF-8 is written as six
)

// Evidence is what a person sees of a change before the decision.
type Evidence struct {
	Schema int    `json:"schema"`
	Tree   string `json:"tree"`
	// Below is the tree under the change: the product, and changes before this
	// one in staging.
	Below string `json:"below"`
	Files []File `json:"files"`
	Diff  string `json:"diff"`
	// Explanation has the words of the agent. Nobody has checked them.
	Explanation string `json:"explanation"`
	// Note is what other agents read after the approval. Nil: the agent left none.
	Note *backlog.ClosingNote `json:"note,omitempty"`
	// Dependencies are the packages that the change adds or changes. Nil: no gate
	// looked at them.
	Dependencies *rule.Dependencies `json:"dependencies,omitempty"`
	// TestIntegrity has the tests of the product that the change alters. Nil: no
	// gate looked at them.
	TestIntegrity *rule.TestIntegrity `json:"test_integrity,omitempty"`
	// Criteria are what the item asks for. Nil: no gate looked at them.
	Criteria *Criteria `json:"criteria,omitempty"`
}

// File that differs.
type File struct {
	Path    string `json:"path"`
	Kind    string `json:"kind"` // added, changed or deleted
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	Binary  bool   `json:"binary,omitempty"`
	// OldSize and Size are bytes, before and after.
	OldSize int64 `json:"old_size,omitempty"`
	Size    int64 `json:"size,omitempty"`
	// Type is what the first bytes look like. A file can lie about it.
	Type string `json:"type,omitempty"`
	// Program says that the file has the right to run.
	Program bool `json:"program,omitempty"`
	// NotShown says why Diff does not show the change. Empty: it does.
	NotShown NotShown `json:"not_shown,omitempty"`
	// SHA256 is the hash of what a person can download instead: the new content,
	// or the difference of the file. A deleted file has none.
	SHA256     string `json:"sha256,omitempty"`
	Difference bool   `json:"difference,omitempty"`

	download []byte
}

// NotShown is a reason why the page does not show a change.
type NotShown string

// The reasons.
const (
	NotText NotShown = "not_text"
	TooLong NotShown = "too_long"
)

// Unseen says that the approver must confirm the file: it has a new content, and
// the page does not show it. The name of a deleted file says everything.
func (f File) Unseen() bool { return f.NotShown != "" && f.Kind != "deleted" }

// Unseen is the number of files that the approver must confirm.
func (e Evidence) Unseen() int {
	count := 0
	for _, f := range e.Files {
		if f.Unseen() {
			count++
		}
	}
	return count
}

// Describe compares a commit of staging with the one below it.
func Describe(ctx context.Context, c *gitclone.Clone, commit, explanation string) (Evidence, error) {
	head, err := c.Read(ctx, commit)
	if err != nil {
		return Evidence{}, err
	}
	if len(head.Parents) != 1 {
		return Evidence{}, fmt.Errorf("commit %s is not a change in staging", commit)
	}
	below, err := c.Read(ctx, head.Parents[0])
	if err != nil {
		return Evidence{}, err
	}
	if runes := []rune(explanation); len(runes) > maxExplanation {
		explanation = string(runes[:maxExplanation-1]) + "…"
	}
	e := Evidence{Schema: 2, Tree: head.Tree, Below: below.Tree, Explanation: strings.TrimSpace(explanation)}
	files, err := c.Changed(ctx, below.Hash, head.Hash)
	if err != nil {
		return Evidence{}, err
	}
	lines, err := c.CountLines(ctx, below.Hash, head.Hash)
	if err != nil {
		return Evidence{}, err
	}
	for _, f := range files {
		file := File{Path: f.Path, Kind: "changed", Added: lines[f.Path].Added, Removed: lines[f.Path].Removed, Binary: lines[f.Path].Binary}
		switch {
		case f.Added():
			file.Kind = "added"
		case f.Deleted():
			file.Kind = "deleted"
		}
		e.Files = append(e.Files, file)
	}
	return e, e.show(ctx, c, below.Hash, head.Hash, files)
}

// show fills Diff and says what it leaves out. It takes the short differences
// first, so that one long file, such as a generated one, hides no other.
func (e *Evidence) show(ctx context.Context, c *gitclone.Clone, below, head string, files []gitclone.File) error {
	diffs, order := make([]string, len(files)), make([]int, len(files))
	for i, f := range files {
		order[i] = i
		file := &e.Files[i]
		old, oldSize, err := content(ctx, c, f.OldMode, f.Old)
		if err != nil {
			return err
		}
		now, size, err := content(ctx, c, f.NewMode, f.New)
		if err != nil {
			return err
		}
		file.OldSize, file.Size, file.Program = oldSize, size, f.NewMode == "100755"
		file.Type = typeOf(cmp.Or(now, old))
		// A byte that is not text must not hide a script.
		file.download = []byte(now)
		text := file.Binary && oldSize <= changelimits.MaxFile && isText(old) && isText(now)
		if file.Binary && !text {
			file.NotShown = NotText
		}
		// Of a file that is not text, this is the line of git that says so.
		var cut bool
		if diffs[i], cut, err = c.DiffFile(ctx, below, head, f.Path, text, maxFileDiff); err != nil {
			return err
		}
		if cut { // only if the old version was above changelimits
			file.NotShown, diffs[i] = TooLong, ""
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(len(diffs[a]), len(diffs[b])) })
	left := maxDiff
	for _, i := range order {
		if left -= len(diffs[i]); left >= 0 {
			continue
		}
		if file := &e.Files[i]; file.NotShown == "" {
			file.NotShown, file.Difference, file.download = TooLong, true, []byte(diffs[i])
		}
		diffs[i] = ""
	}
	e.Diff = strings.Join(diffs, "")
	for i := range e.Files {
		file := &e.Files[i]
		if !file.Unseen() {
			file.download = nil
			continue
		}
		sum := sha256.Sum256(file.download)
		file.SHA256 = hex.EncodeToString(sum[:])
	}
	return nil
}

// content of a version of a file and its size, or nothing for none and for a
// submodule. An old version can be too large to read; a new one is within
// changelimits.
func content(ctx context.Context, c *gitclone.Clone, mode, object string) (string, int64, error) {
	if mode == "000000" || mode == "160000" {
		return "", 0, nil
	}
	return c.Blob(ctx, object, changelimits.MaxFile)
}

// isText says whether a person can read a content. git calls every file with a
// zero byte binary, so an agent could hide a script with one. Random bytes are
// more than half unreadable.
func isText(content string) bool {
	if strings.HasPrefix(content, "#!") {
		return true
	}
	unreadable, rest := 0, content
	for len(rest) > 0 {
		r, size := utf8.DecodeRuneInString(rest)
		if r == utf8.RuneError && size == 1 || r < ' ' && !strings.ContainsRune("\t\n\f\r", r) || r == 0x7f {
			unreadable++
		}
		rest = rest[size:]
	}
	return unreadable*10 <= len(content)*3
}

// typeOf names a content by its first bytes.
func typeOf(content string) string {
	for start, name := range map[string]string{"\x7fELF": "program for Linux", "MZ": "program for Windows", "\xcf\xfa\xed\xfe": "program for macOS", "SQLite format 3\x00": "SQLite database"} {
		if strings.HasPrefix(content, start) {
			return name
		}
	}
	if found := http.DetectContentType([]byte(content[:min(len(content), 512)])); found != "application/octet-stream" {
		return found
	}
	return "unknown"
}

// fileKey is where a file is that the page does not show. It has no row: the
// evidence has its hash, and it is deleted with everything of the run.
func fileKey(run uuid.UUID, sum string) string { return Prefix + run.String() + "/files/" + sum }

// Store keeps the evidence of a run as an artifact of the step that delivered
// it. It can be repeated.
func (e Evidence) Store(ctx context.Context, q *db.Queries, objects *s3.Client, bucket string, run, step uuid.UUID) error {
	// First the files, so that no evidence names one that is not there.
	for _, f := range e.Files {
		if !f.Unseen() {
			continue
		}
		if _, err := objects.PutObject(ctx, &s3.PutObjectInput{
			Bucket: aws.String(bucket), Key: aws.String(fileKey(run, f.SHA256)), Body: bytes.NewReader(f.download), ContentType: aws.String("application/octet-stream"),
		}); err != nil {
			return fmt.Errorf("store a file for the approver: %w", err)
		}
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	key := fmt.Sprintf("%s%s/%s.json", Prefix, run, hex.EncodeToString(sum[:]))
	if _, err := objects.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(bucket), Key: aws.String(key), Body: bytes.NewReader(data), ContentType: aws.String("application/json"),
	}); err != nil {
		return fmt.Errorf("store what the approver sees: %w", err)
	}
	kind := typeEvidence
	if e.Unseen() > 0 {
		kind = typeEvidencePartly
	}
	_, err = q.CreateArtifactIfNew(ctx, db.CreateArtifactIfNewParams{
		StepID: pgUUID(step), Type: kind, ObjectKey: key, Sha256: hex.EncodeToString(sum[:]), SizeBytes: int64(len(data)),
	})
	return err
}

// Objects reads evidence.
type Objects struct {
	Client *s3.Client
	Bucket string
}

// Evidence returns what was stored for a change. It must be for the tree that
// the person decides about.
func (o Objects) Evidence(ctx context.Context, c Change) (Evidence, error) {
	object, err := o.Client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(o.Bucket), Key: aws.String(c.evidence.ObjectKey)})
	if err != nil {
		return Evidence{}, fmt.Errorf("object %s: %w", c.evidence.ObjectKey, err)
	}
	defer func() { _ = object.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(object.Body, maxObject))
	if err != nil {
		return Evidence{}, err
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != c.evidence.Sha256 {
		return Evidence{}, fmt.Errorf("the object %s is not the one that was stored", c.evidence.ObjectKey)
	}
	var e Evidence
	if err := json.Unmarshal(data, &e); err != nil {
		return Evidence{}, err
	}
	if e.Tree != c.StagingTree.String {
		return Evidence{}, fmt.Errorf("the object %s is about the tree %s, and not %s", c.evidence.ObjectKey, e.Tree, c.StagingTree.String)
	}
	return e, nil
}

// File returns what a person can download for a file that Diff does not show.
func (o Objects) File(ctx context.Context, run uuid.UUID, f File) ([]byte, error) {
	object, err := o.Client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(o.Bucket), Key: aws.String(fileKey(run, f.SHA256))})
	if err != nil {
		return nil, fmt.Errorf("the content of %q: %w", f.Path, err)
	}
	defer func() { _ = object.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(object.Body, maxDownload))
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != f.SHA256 {
		return nil, fmt.Errorf("the content of %q is not the one that was stored", f.Path)
	}
	return data, nil
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
