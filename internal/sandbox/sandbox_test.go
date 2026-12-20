package sandbox_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tada/internal/sandbox"
)

func TestCheck(t *testing.T) {
	valid := func() sandbox.Spec {
		container := sandbox.Container{
			Image: "agent", User: 1000, Writable: []sandbox.Dir{{Path: "/work", Size: 1 << 20}},
			Env:    map[string]string{"GOPROXY": "http://package-mirror:8080/go"},
			Limits: sandbox.Limits{CPU: 1, Memory: 1 << 30, Processes: 100},
		}
		return sandbox.Spec{
			Container: container, Services: []string{"forgejo"}, Lifetime: time.Hour,
			Sidecars: []sandbox.Sidecar{{Name: "postgres", Container: container}},
		}
	}
	require.NoError(t, valid().Check())
	for name, change := range map[string]func(*sandbox.Spec){
		"root":                      func(s *sandbox.Spec) { s.User = 0 },
		"no limit on CPU":           func(s *sandbox.Spec) { s.Limits.CPU = 0 },
		"no limit on memory":        func(s *sandbox.Spec) { s.Limits.Memory = 0 },
		"no limit on processes":     func(s *sandbox.Spec) { s.Limits.Processes = 0 },
		"unlimited processes":       func(s *sandbox.Spec) { s.Limits.Processes = -1 },
		"no limit on disk":          func(s *sandbox.Spec) { s.Writable[0].Size = 0 },
		"no lifetime":               func(s *sandbox.Spec) { s.Lifetime = 0 },
		"option as image":           func(s *sandbox.Spec) { s.Image = "--privileged" },
		"options in a path":         func(s *sandbox.Spec) { s.Writable[0].Path = "/work:exec,size=9g" },
		"whole root as writable":    func(s *sandbox.Spec) { s.Writable[0].Path = "/" },
		"path that climbs":          func(s *sandbox.Spec) { s.Writable[0].Path = "/work/.." },
		"two variables in one":      func(s *sandbox.Spec) { s.Env["A"] = "1\nB=2" },
		"mirror by name":            func(s *sandbox.Spec) { s.Services = []string{sandbox.PackageMirror} },
		"address as service":        func(s *sandbox.Spec) { s.Services = []string{"10.0.0.1:22"} },
		"sidecar that is a service": func(s *sandbox.Spec) { s.Sidecars[0].Name = "forgejo" },
		"sidecar as the mirror":     func(s *sandbox.Spec) { s.Sidecars[0].Name = sandbox.PackageMirror },
		"sidecar as root":           func(s *sandbox.Spec) { s.Sidecars[0].User = 0 },
	} {
		spec := valid()
		change(&spec)
		require.Error(t, spec.Check(), name)
	}
	require.NoError(t, sandbox.CheckID("0197a3c2-5b1e-7c3d-9f00-2b7e4c1d8a55-2"))
	for _, id := range []string{"", "-a", "a/b", "A", "a b", "a-"} {
		require.Error(t, sandbox.CheckID(id), id)
	}
}

type fake struct {
	sandbox.Provider
	all     []sandbox.Info
	removed []string
}

func (f *fake) List(context.Context) ([]sandbox.Info, error) { return f.all, nil }

func (f *fake) Remove(_ context.Context, id string) error {
	f.removed = append(f.removed, id)
	if id == "stuck" {
		return errors.New("stuck")
	}
	return nil
}

func TestSweep(t *testing.T) {
	later, before := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)
	f := &fake{all: []sandbox.Info{{ID: "stuck", Expires: later}, {ID: "active", Expires: later}, {ID: "expired", Expires: before}, {ID: "left", Expires: later}}}
	removed, err := sandbox.Sweep(t.Context(), f, func(id string) bool { return id == "active" || id == "expired" })
	require.ErrorContains(t, err, "stuck")
	require.Equal(t, []string{"expired", "left"}, removed)
	require.Equal(t, []string{"stuck", "expired", "left"}, f.removed)
}
