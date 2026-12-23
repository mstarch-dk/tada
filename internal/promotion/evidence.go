package promotion

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tada/internal/backlog"
	"tada/internal/gen/db"
	"tada/internal/gitclone"
)

// Prefix is where the evidence is in the bucket for artifacts. The service api
// may read there and nowhere else.
const Prefix = "changes/"

// Types of artifacts. The second one does not show the whole change, and cannot
// be approved.
const (
	typeEvidence    = "change"
	typeEvidenceCut = "change_cut"
)

const (
	maxDiff        = 1 << 20 // far more than a person reads
	maxExplanation = 8000    // characters
	maxObject      = 16 << 20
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
	Cut   bool   `json:"cut,omitempty"`
	// Explanation has the words of the agent. Nobody has checked them.
	Explanation string `json:"explanation"`
	// Note is what other agents read after the approval. Nil: the agent left none.
	Note *backlog.ClosingNote `json:"note,omitempty"`
}

// File that differs.
type File struct {
	Path    string `json:"path"`
	Kind    string `json:"kind"` // added, changed or deleted
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	Binary  bool   `json:"binary,omitempty"`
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
	e := Evidence{Schema: 1, Tree: head.Tree, Below: below.Tree, Explanation: strings.TrimSpace(explanation)}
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
	e.Diff, e.Cut, err = c.Diff(ctx, below.Hash, head.Hash, maxDiff)
	return e, err
}

// Store keeps the evidence of a run as an artifact of the step that delivered
// it. It can be repeated.
func (e Evidence) Store(ctx context.Context, q *db.Queries, objects *s3.Client, bucket string, run, step uuid.UUID) error {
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
	if e.Cut || slices.ContainsFunc(e.Files, func(f File) bool { return f.Binary && f.Kind != "deleted" }) {
		kind = typeEvidenceCut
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

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
