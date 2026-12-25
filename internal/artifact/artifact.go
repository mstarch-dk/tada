// Package artifact keeps what the steps of a run hand to each other: typed,
// never changed, and readable only for a step whose definition names it
// (ADR-0033, threats T14 and T19). See README.md.
package artifact

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/definition"
	"tada/internal/gen/db"
)

// Bucket has the contents, next to the patches and reports of phase 1.
const Bucket = "artifacts"

var (
	// ErrNotActive means that the run or the step is unknown or does not run.
	ErrNotActive = errors.New("the run or the step is not active")
	// ErrNotBegun means that nobody called Begin for the step.
	ErrNotBegun = errors.New("the inputs of the step are not fixed yet")
	// ErrRefused means that the artifact is not an input of the step. It does not
	// say whether it exists.
	ErrRefused = errors.New("this artifact is not an input of the step")
	// ErrWritten means that the step has written another content of this kind.
	ErrWritten = errors.New("the step has written this artifact already, and it cannot be changed")
)

// Ref names an artifact without its content, so a workflow can carry it.
type Ref struct {
	ID        uuid.UUID           `json:"id"`
	Kind      definition.Artifact `json:"kind"`
	Version   int                 `json:"version"` // of its schema
	SHA256    string              `json:"sha256"`
	Size      int64               `json:"size"`
	Untrusted bool                `json:"untrusted"` // it can have text of outsiders
}

// Store keeps artifacts. The workers share it.
type Store struct {
	Pool    *pgxpool.Pool
	Objects *s3.Client
}

// Begin fixes what a step reads: the newest artifact of each kind that its
// definition names, and nothing that is written later. It returns them. Call it
// when the step runs, before anything else here. Calling it again returns the
// same ones.
//
// untrusted is for what the step reads besides its inputs, such as the
// repository: for an agent, Trifecta.UntrustedContent of its definition. The
// step is untrusted too if it reads what people write, or an input that is.
func (s *Store) Begin(ctx context.Context, step uuid.UUID, inputs definition.Inputs, untrusted bool) ([]Ref, error) {
	var run uuid.UUID
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		row, err := q.LockStepForInputs(ctx, pgUUID(step))
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !row.Active {
			return ErrNotActive
		}
		if err != nil {
			return err
		}
		run = row.RunID.Bytes
		names := slices.Sorted(maps.Keys(inputs))
		if row.Untrusted.Valid {
			return sameInputs(ctx, q, step, names)
		}
		var kinds []string
		for _, name := range names {
			if _, ok := versions[name]; ok {
				kinds = append(kinds, string(name))
			} else {
				untrusted = true // people write it
			}
		}
		newest, err := q.ListNewestArtifacts(ctx, db.ListNewestArtifactsParams{RunID: row.RunID, Types: kinds})
		if err != nil {
			return err
		}
		found := map[definition.Artifact]pgtype.UUID{}
		for _, a := range newest {
			found[definition.Artifact(a.Type)] = a.ID
			untrusted = untrusted || a.Untrusted
		}
		for _, name := range names {
			_, typed := versions[name]
			if typed && inputs[name] == definition.Required && !found[name].Valid {
				return fmt.Errorf("step %s needs the artifact %s, and the run has none", step, name)
			}
			if err := q.CreateStepInput(ctx, db.CreateStepInputParams{StepID: pgUUID(step), Type: string(name), ArtifactID: found[name]}); err != nil {
				return err
			}
		}
		return q.SetStepUntrusted(ctx, db.SetStepUntrustedParams{ID: pgUUID(step), Untrusted: pgtype.Bool{Bool: untrusted, Valid: true}})
	})
	if err != nil {
		return nil, err
	}
	return s.Inputs(ctx, run, step)
}

// sameInputs fails if a step begins again with another definition.
func sameInputs(ctx context.Context, q *db.Queries, step uuid.UUID, names []definition.Artifact) error {
	before, err := q.ListInputTypes(ctx, pgUUID(step))
	if err != nil {
		return err
	}
	slices.Sort(before) // the database can sort in another way
	if !slices.EqualFunc(before, names, func(a string, b definition.Artifact) bool { return a == string(b) }) {
		return fmt.Errorf("step %s has begun with the inputs %v, and not %v", step, before, names)
	}
	return nil
}

// Write stores what a step made, in the version of today. It fails with an
// InvalidError if the content does not match its schema. A step writes one
// artifact of a kind: the same content again returns the first, and another one
// fails with ErrWritten. Write before the step ends.
func (s *Store) Write(ctx context.Context, step uuid.UUID, content Content) (Ref, error) {
	return s.WriteIn(ctx, s.Pool, step, content)
}

// WriteIn is Write in a transaction of the caller, such as the one that ends the
// step. So the artifact is there exactly if the rest is.
func (s *Store) WriteIn(ctx context.Context, tx db.DBTX, step uuid.UUID, content Content) (Ref, error) {
	data, err := Marshal(content)
	if err != nil {
		return Ref{}, err
	}
	return s.write(ctx, db.New(tx), step, content.kind(), data)
}

// Marshal returns the content as Write stores it, or an InvalidError.
func Marshal(content Content) ([]byte, error) {
	kind := content.kind()
	data, err := encode(content)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	fields["schema"], _ = json.Marshal(versions[kind])
	if data, err = encode(fields); err != nil {
		return nil, err
	}
	return check(kind, data)
}

// WriteJSON is Write for content that an agent wrote as JSON. The content names
// the version of its schema.
func (s *Store) WriteJSON(ctx context.Context, step uuid.UUID, kind definition.Artifact, content []byte) (Ref, error) {
	data, err := check(kind, content)
	if err != nil {
		return Ref{}, err
	}
	return s.write(ctx, db.New(s.Pool), step, kind, data)
}

func (s *Store) write(ctx context.Context, q *db.Queries, step uuid.UUID, kind definition.Artifact, data []byte) (Ref, error) {
	// The object comes first: one that nobody refers to does no harm. It is
	// deleted with everything else of the step.
	sum := hash(data)
	key := fmt.Sprintf("%s/%s/%s.json", step, kind, sum)
	if _, err := s.Objects.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(Bucket), Key: aws.String(key), Body: bytes.NewReader(data), ContentType: aws.String("application/json"),
	}); err != nil {
		return Ref{}, fmt.Errorf("store the artifact %s: %w", kind, err)
	}
	added, err := q.CreateTypedArtifact(ctx, db.CreateTypedArtifactParams{
		StepID: pgUUID(step), Type: string(kind), SchemaVersion: int32(versions[kind]), ObjectKey: key, Sha256: sum, SizeBytes: int64(len(data)),
	})
	if err != nil {
		return Ref{}, err
	}
	row, err := q.GetTypedArtifact(ctx, db.GetTypedArtifactParams{StepID: pgUUID(step), Type: string(kind)})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Ref{}, whyNot(ctx, q, step)
	case err != nil:
		return Ref{}, err
	case added == 0 && row.Sha256 != sum:
		return Ref{}, ErrWritten
	}
	return Ref{ID: row.ID.Bytes, Kind: kind, Version: int(row.SchemaVersion), SHA256: row.Sha256, Size: row.SizeBytes, Untrusted: row.Untrusted}, nil
}

// whyNot says why a step could not write.
func whyNot(ctx context.Context, q *db.Queries, step uuid.UUID) error {
	row, err := q.GetStepForArtifacts(ctx, pgUUID(step))
	switch {
	case errors.Is(err, pgx.ErrNoRows) || err == nil && !row.Active:
		return ErrNotActive
	case err != nil:
		return err
	}
	return ErrNotBegun
}

// Inputs returns what a step may read. An optional input that did not exist is
// not in it, and neither is what people write.
func (s *Store) Inputs(ctx context.Context, run, step uuid.UUID) ([]Ref, error) {
	rows, err := s.inputs(ctx, run, step)
	refs := make([]Ref, len(rows))
	for i, row := range rows {
		refs[i] = ref(row)
	}
	return refs, err
}

func (s *Store) inputs(ctx context.Context, run, step uuid.UUID) ([]db.ListStepInputsRow, error) {
	q := db.New(s.Pool)
	state, err := q.GetStepForArtifacts(ctx, pgUUID(step))
	switch {
	case errors.Is(err, pgx.ErrNoRows) || err == nil && (!state.Active || state.RunID != pgUUID(run)):
		return nil, ErrNotActive
	case err != nil:
		return nil, err
	case !state.Untrusted.Valid:
		return nil, ErrNotBegun
	}
	return q.ListStepInputs(ctx, db.ListStepInputsParams{StepID: pgUUID(step), RunID: pgUUID(run)})
}

func ref(row db.ListStepInputsRow) Ref {
	return Ref{
		ID: row.ID.Bytes, Kind: definition.Artifact(row.Type), Version: int(row.SchemaVersion),
		SHA256: row.Sha256, Size: row.SizeBytes, Untrusted: row.Untrusted,
	}
}

// Read returns an input of a step as JSON. It fails with ErrRefused for any
// other artifact, also for one of the same run.
func (s *Store) Read(ctx context.Context, run, step, id uuid.UUID) (Ref, json.RawMessage, error) {
	rows, err := s.inputs(ctx, run, step)
	if err != nil {
		return Ref{}, nil, err
	}
	i := slices.IndexFunc(rows, func(row db.ListStepInputsRow) bool { return row.ID == pgUUID(id) })
	if i < 0 {
		return Ref{}, nil, ErrRefused
	}
	data, err := s.content(ctx, id, rows[i].ObjectKey, rows[i].Sha256)
	if err != nil {
		return Ref{}, nil, err
	}
	return ref(rows[i]), data, nil
}

// Written returns what a step wrote, also after its end. It is for tada itself:
// a step reads only its inputs, with Read.
func (s *Store) Written(ctx context.Context, step uuid.UUID, kind definition.Artifact) (json.RawMessage, error) {
	row, err := db.New(s.Pool).GetTypedArtifact(ctx, db.GetTypedArtifactParams{StepID: pgUUID(step), Type: string(kind)})
	if err != nil {
		return nil, fmt.Errorf("the artifact %s of step %s: %w", kind, step, err)
	}
	return s.content(ctx, row.ID.Bytes, row.ObjectKey, row.Sha256)
}

// content reads an object and compares it with its hash.
func (s *Store) content(ctx context.Context, id uuid.UUID, key, sum string) (json.RawMessage, error) {
	object, err := s.Objects.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(Bucket), Key: aws.String(key)})
	if err != nil {
		return nil, fmt.Errorf("artifact %s: %w", id, err)
	}
	defer func() { _ = object.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(object.Body, maxContent+1))
	if err != nil {
		return nil, fmt.Errorf("artifact %s: %w", id, err)
	}
	if hash(data) != sum {
		return nil, fmt.Errorf("the object of artifact %s is not the one that was stored", id)
	}
	return data, nil
}

func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }
