package platformconfig

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/agentrun"
	"tada/internal/gen/db"
)

var (
	// ErrNone means that there is no such version.
	ErrNone = errors.New("there is no such version of the definitions")
	// ErrChanged means that a version in Postgres is not what the owner signed.
	// Nobody goes on without a person: an older version could be what an
	// attacker wants.
	ErrChanged = errors.New("a version of the definitions in Postgres is not what the owner signed")
)

// Version is a release of the definitions.
type Version struct {
	Number int
	Commit string // in platform-config
	SHA256 string
	Files  Files
}

// Store reads versions, and checks the signature each time.
type Store struct {
	Pool    *pgxpool.Pool
	Signers Signers
}

// Get returns a version, also an old one. Files.Load can refuse an old one,
// when the language has changed since.
func (s *Store) Get(ctx context.Context, number int) (Version, error) {
	row, err := db.New(s.Pool).GetDefinitionVersion(ctx, int32(number)) //nolint:gosec // a small number
	if errors.Is(err, pgx.ErrNoRows) {
		return Version{}, fmt.Errorf("%w: %d", ErrNone, number)
	}
	if err != nil {
		return Version{}, err
	}
	wrong := func(why any) (Version, error) {
		return Version{}, fmt.Errorf("%w: version %d: %v", ErrChanged, number, why)
	}
	signed, err := s.Signers.verify(row.Signed)
	if err != nil {
		return wrong(err)
	}
	version := Version{Number: number, Commit: row.CommitSha, SHA256: row.Sha256}
	if err := json.Unmarshal(row.Files, &version.Files); err != nil {
		return wrong(err)
	}
	if want := (release{number, row.CommitSha, row.Sha256}); signed != want || version.Files.SHA256() != signed.SHA256 {
		return wrong("it has another content")
	}
	return version, nil
}

// Current returns the version with the highest number.
func (s *Store) Current(ctx context.Context) (Version, error) {
	all, err := db.New(s.Pool).ListDefinitionVersions(ctx)
	if err != nil {
		return Version{}, err
	}
	if len(all) == 0 {
		return Version{}, ErrNone
	}
	return s.Get(ctx, int(all[0].Version))
}

// Used returns the definitions of a pipeline in built, which are those that this
// version of tada runs, each with the newest version that has the same text.
// s can be nil: then nobody knows the versions.
func (s *Store) Used(ctx context.Context, built fs.FS, pipeline string) ([]agentrun.Definition, error) {
	files, err := Read(built)
	if err != nil {
		return nil, err
	}
	set, err := files.Load()
	if err != nil {
		return nil, err
	}
	used, err := files.Used(set, pipeline)
	if err != nil || s == nil {
		return used, err
	}
	all, err := db.New(s.Pool).ListDefinitionVersions(ctx)
	if err != nil {
		return nil, err
	}
	missing := len(used)
	for _, row := range all {
		if missing == 0 {
			break
		}
		version, err := s.Get(ctx, int(row.Version))
		if err != nil {
			return nil, err
		}
		for i, d := range used {
			if text, ok := version.Files[file(d.Kind, d.Name)]; ok && d.Version == 0 && hash(text) == d.SHA256 {
				used[i].Version = version.Number
				missing--
			}
		}
	}
	return used, nil
}
