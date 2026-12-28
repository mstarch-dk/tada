package platformconfig

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/agentrun"
	"tada/internal/definition"
	"tada/internal/gen/db"
)

var (
	// ErrNobodySigns means that this installation has no key of anybody.
	ErrNobodySigns = errors.New("nobody can sign the definitions here, because DEFINITION_SIGNERS names no file")
	// ErrNone means that there is no such version.
	ErrNone = errors.New("there is no such version of the definitions")
	// ErrChanged means that a version in Postgres is not what the owner signed.
	// Nobody goes on without a person: an older version could be what an
	// attacker wants.
	ErrChanged = errors.New("a version of the definitions in Postgres is not what the owner signed")
	// ErrUnusable means that this tada does not understand a version, or cannot run
	// it. A tada that is newer or older perhaps can.
	ErrUnusable = errors.New("this tada cannot follow the definitions of version")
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
	// Supported says why this tada cannot run definitions that are valid. Nil: it
	// can run all of them.
	Supported func(*definition.Set) error

	lock   sync.Mutex
	loaded map[string]*definition.Set // by the hash of the files
}

// ReadSigners reads the file with who may sign. Without a name there is nobody,
// and then no run begins.
func ReadSigners(name string) (Signers, error) {
	if name == "" {
		return nil, nil
	}
	content, err := os.ReadFile(name) //nolint:gosec // from whoever deploys tada
	if err != nil {
		return nil, err
	}
	signers, err := ParseSigners(string(content))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return signers, nil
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

// Loaded is a version as this tada understands it.
type Loaded struct {
	Version
	// Set is shared: nobody may change it.
	Set *definition.Set
}

// Follow returns the version that a run follows; 0 is the newest one. It never
// takes another one instead. When NeedsPerson says so, trying again cannot help.
func (s *Store) Follow(ctx context.Context, number int) (Loaded, error) {
	if len(s.Signers) == 0 {
		return Loaded{}, ErrNobodySigns
	}
	read := s.Current
	if number != 0 {
		read = func(ctx context.Context) (Version, error) { return s.Get(ctx, number) }
	}
	version, err := read(ctx)
	if err != nil {
		return Loaded{}, err
	}
	set, err := s.load(version.Files)
	if err != nil {
		return Loaded{}, fmt.Errorf("%w %d: %w", ErrUnusable, version.Number, err)
	}
	return Loaded{version, set}, nil
}

// load checks definitions as this tada understands them, and what it can run.
// Reading them takes a while, so it remembers those that are good, by their hash.
func (s *Store) load(files Files) (*definition.Set, error) {
	sum := files.SHA256()
	s.lock.Lock()
	defer s.lock.Unlock()
	if set := s.loaded[sum]; set != nil {
		return set, nil
	}
	set, err := files.Load()
	if err == nil && s.Supported != nil {
		err = s.Supported(set)
	}
	if err != nil {
		return nil, err
	}
	if s.loaded == nil {
		s.loaded = map[string]*definition.Set{}
	}
	s.loaded[sum] = set
	return set, nil
}

// NeedsPerson says that no run can follow the definitions until a person has done
// something about it. Any other error can pass by itself.
func NeedsPerson(err error) bool {
	for _, known := range []error{ErrNobodySigns, ErrNone, ErrChanged, ErrUnusable} {
		if errors.Is(err, known) {
			return true
		}
	}
	return false
}

// Used returns a pipeline and everything that it names, for the manifest of a run.
func (l Loaded) Used(pipeline string) ([]agentrun.Definition, error) {
	used, err := l.Files.Used(l.Set, pipeline)
	for i := range used {
		used[i].Version = l.Number
	}
	return used, err
}
