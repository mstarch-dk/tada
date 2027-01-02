package environment

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// standIn takes the place of docker. The host is a directory with lists of images,
// one for each look, and the last one stays. As the real one, it hides the images
// without a tag, unless it is asked for all.
const standIn = `#!/bin/sh
cd "$DOCKER_HOST" || exit 1
case "$2 $*" in
ls*)
	n=$(cat looks 2>/dev/null || echo 0)
	echo $((n + 1)) >looks
	while [ ! -e "list$n" ]; do n=$((n - 1)); done
	case "$*" in
	*--all*) cat "list$n" ;;
	*) grep -v '<none>' "list$n" | cut -d ' ' -f 1 ;;
	esac ;;
*Created*` + hashOld + `*) echo 2026-01-01T12:00:00.5Z ;;
*Created*) echo 2026-01-02T12:00:00.5Z ;;
*) echo '{"specification":{"name":"go-stockroom"},"commit":"` + commit + `"}' ;;
esac
`

const (
	commit  = "cca4fbb496c7cca4fbb496c7cca4fbb496c7cca4"
	hashOld = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	hashNew = "sha256:2222222222222222222222222222222222222222222222222222222222222222"

	oldTagged   = hashOld + " tada-environment 2026-01-01 12:00:00 +0000 UTC\n"
	newTagged   = hashNew + " tada-environment 2026-01-02 12:00:00 +0000 UTC\n"
	oldUntagged = hashOld + " <none> 2026-01-01 12:00:00 +0000 UTC\n"
	newUntagged = hashNew + " <none> 2026-01-02 12:00:00 +0000 UTC\n"
)

// TestSnapshotWhileItsTagMoves: for a moment of a build, neither the image before
// nor the new one has the tag.
func TestSnapshotWhileItsTagMoves(t *testing.T) {
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "docker"), []byte(standIn), 0o700))
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	latest := func(t *testing.T, i Images) (Snapshot, error) {
		t.Helper()
		return i.Latest(t.Context(), "go-stockroom")
	}
	at := func(t *testing.T, i Images) (Snapshot, error) {
		t.Helper()
		return i.At(t.Context(), "go-stockroom", commit)
	}
	for name, c := range map[string]struct {
		find  func(*testing.T, Images) (Snapshot, error)
		lists []string
		want  string // empty: there is none
	}{
		"nothing has a tag":              {latest, []string{oldUntagged, newUntagged + oldUntagged, newTagged + oldUntagged}, hashNew},
		"one of an older commit has one": {latest, []string{newUntagged + oldTagged, newTagged + oldTagged}, hashNew},
		"a replaced one is older":        {latest, []string{newTagged + oldUntagged}, hashNew},
		"withdrawn":                      {latest, []string{oldUntagged}, ""},
		"withdrawn, with an older one":   {latest, []string{newUntagged + oldTagged}, hashOld},
		"never built":                    {latest, []string{""}, ""},
		"of a commit":                    {at, []string{oldUntagged, newTagged + oldUntagged}, hashNew},
		"of a commit, withdrawn":         {at, []string{oldUntagged}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			host := t.TempDir()
			for n, list := range c.lists {
				require.NoError(t, os.WriteFile(filepath.Join(host, fmt.Sprintf("list%d", n)), []byte(list), 0o600))
			}
			snapshot, err := c.find(t, Images{Host: host})
			if c.want == "" {
				require.ErrorIs(t, err, ErrNoSnapshot)
				return
			}
			require.NotErrorIs(t, err, ErrNoSnapshot) // its specification is too short for no error at all
			require.Equal(t, c.want, snapshot.Image)
		})
	}
}

// TestMissing: only the answer that there is no such image counts as one that is
// missing. Another problem can pass by itself.
func TestMissing(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	services := []Service{{Name: "a", Image: "a@" + hashOld}, {Name: "b", Image: "b@" + hashNew}}
	missing := func(script string) ([]Service, error) {
		require.NoError(t, os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\n"+script), 0o700))
		return Images{}.Missing(t.Context(), services)
	}
	none, err := missing("exit 0")
	require.NoError(t, err)
	require.Empty(t, none)
	one, err := missing(`case "$*" in "image inspect "*b@*) echo "Error response from daemon: No such image: b" >&2; exit 1 ;; esac`)
	require.NoError(t, err)
	require.Equal(t, services[1:], one)
	_, err = missing("echo 'ssh: connection refused' >&2; exit 1")
	require.ErrorContains(t, err, "connection refused")
}
