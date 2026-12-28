// Package platformconfigtest has definitions for tests that nobody has signed.
// `make definitions-test` and the flow tests use signed ones.
package platformconfigtest

import (
	"context"
	"fmt"
	"testing"

	"tada/definitions"
	"tada/internal/definition"
	"tada/internal/platformconfig"
)

// Versions are sets of definitions; the first one is version 1. A test may change
// them.
type Versions []*definition.Set

// Follow implements bugfix.Versions.
func (v Versions) Follow(_ context.Context, number int) (platformconfig.Loaded, error) {
	if number == 0 {
		number = len(v)
	}
	if number < 1 || number > len(v) {
		return platformconfig.Loaded{}, fmt.Errorf("%w: %d", platformconfig.ErrNone, number)
	}
	files, err := platformconfig.Read(definitions.Files)
	return platformconfig.Loaded{Version: platformconfig.Version{Number: number, Files: files}, Set: v[number-1]}, err
}

// Shipped are the definitions of this checkout as version 1.
func Shipped(t *testing.T) Versions {
	t.Helper()
	set, err := definition.Load(definitions.Files, definition.Known)
	if err != nil {
		t.Fatal(err)
	}
	return Versions{set}
}
