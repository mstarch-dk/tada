package main

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/environment"
)

// shelf stands in for the Docker of the sandboxes.
type shelf struct {
	snapshots map[string]environment.Snapshot
	images    []string
}

func (s shelf) Latest(_ context.Context, name string) (environment.Snapshot, error) {
	if snapshot, ok := s.snapshots[name]; ok {
		return snapshot, nil
	}
	return environment.Snapshot{}, environment.ErrNoSnapshot
}

func (s shelf) Open(context.Context, string) (environment.Snapshot, error) { panic("not used") }

func (s shelf) Missing(_ context.Context, services []environment.Service) ([]environment.Service, error) {
	return slices.DeleteFunc(slices.Clone(services), func(service environment.Service) bool { return slices.Contains(s.images, service.Image) }), nil
}

func TestEnvironments(t *testing.T) {
	const product, older = "acme/go-postgres-ledger", "postgres:17@sha256:0"
	spec, ok, err := environment.Of(product)
	require.NoError(t, err)
	require.True(t, ok)
	require.Len(t, spec.Services, 1)
	image := spec.Services[0].Image
	current := environment.Snapshot{Specification: spec, Commit: strings.Repeat("a", 40)}
	old := current
	old.Specification.Services = []environment.Service{{Name: "postgres", Image: older}}

	for name, test := range map[string]struct {
		snapshot *environment.Snapshot
		images   []string
		says     []string // and nothing else is missing
		fails    bool
	}{
		"all there":                     {&current, []string{image}, []string{"ok       " + product}, false},
		"no image":                      {&current, nil, []string{"pilot ship " + image}, true},
		"no snapshot":                   {nil, []string{image}, []string{"the snapshot of go-postgres-ledger"}, true},
		"neither":                       {nil, nil, []string{"the snapshot of", "pilot ship " + image}, true},
		"an older snapshot needs its":   {&old, []string{image}, []string{"pilot ship " + older}, true},
		"the next snapshot needs a new": {&old, []string{older}, []string{"pilot ship " + image}, true},
	} {
		t.Run(name, func(t *testing.T) {
			s := shelf{images: test.images, snapshots: map[string]environment.Snapshot{}}
			if test.snapshot != nil {
				s.snapshots["go-postgres-ledger"] = *test.snapshot
			}
			var out strings.Builder
			err := console{out: &out}.checkEnvironments(t.Context(), s, []string{product, "acme/unknown"})
			assert.Equal(t, test.fails, err != nil, err)
			for _, text := range test.says {
				assert.Contains(t, out.String(), text)
			}
			if test.fails {
				assert.Equal(t, len(test.says), strings.Count(out.String(), "MISSING"), out.String())
			}
			assert.Contains(t, out.String(), "none     acme/unknown")
		})
	}
}
