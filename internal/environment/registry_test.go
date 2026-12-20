package environment

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRegistry(t *testing.T) {
	spec, err := Load("go-stockroom")
	require.NoError(t, err)
	label, err := json.Marshal(Snapshot{Specification: spec, Commit: strings.Repeat("a", 40), Day: "2026-12-20"})
	require.NoError(t, err)
	encode := func(value any) string {
		data, err := json.Marshal(value)
		require.NoError(t, err)
		return string(data)
	}
	type object = map[string]any
	config := encode(object{"config": object{"Labels": object{LabelSnapshot: string(label)}}})
	manifest := encode(object{"config": object{"digest": digestOf([]byte(config))}})
	digest := digestOf([]byte(manifest))
	plain := encode(object{"config": object{}})
	noSnapshot := encode(object{"config": object{"digest": digestOf([]byte(plain))}})
	wrong := "sha256:" + strings.Repeat("0", 64)

	contents := map[string]string{
		"manifests/go-stockroom": manifest, "manifests/" + digest: manifest, "manifests/other": manifest,
		"blobs/" + digestOf([]byte(config)): config, "blobs/" + digestOf([]byte(plain)): plain,
		"manifests/plain": noSnapshot, "manifests/list": encode(object{"manifests": []any{}}), "manifests/" + wrong: manifest,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, ok := strings.CutPrefix(r.URL.Path, "/v2/tada-environment/")
		content, found := contents[path]
		switch {
		case path == "manifests/broken":
			w.WriteHeader(http.StatusInternalServerError)
		case !ok || !found:
			w.WriteHeader(http.StatusNotFound)
		default:
			_, _ = w.Write([]byte(content))
		}
	}))
	defer server.Close()

	const repository = "localhost:5001/tada-environment"
	r := Registry{URL: server.URL, Repository: repository}
	require.NoError(t, r.Check())
	latest, err := r.Latest(t.Context(), "go-stockroom")
	require.NoError(t, err)
	require.Equal(t, repository+"@"+digest, latest.Image)
	require.Equal(t, strings.TrimPrefix(digest, "sha256:"), latest.SHA256())
	require.Equal(t, spec, latest.Specification)
	opened, err := r.Open(t.Context(), latest.Image)
	require.NoError(t, err)
	require.Equal(t, latest, opened)

	_, err = r.Latest(t.Context(), "never-built")
	require.ErrorIs(t, err, ErrNoSnapshot)
	for name, want := range map[string]string{
		"broken": "500", "other": "is of go-stockroom", "plain": "is not a snapshot", "list": "not a single image",
	} {
		_, err = r.Latest(t.Context(), name)
		require.ErrorContains(t, err, want, name)
		require.NotErrorIs(t, err, ErrNoSnapshot, name)
	}
	for image, want := range map[string]string{
		digest: "want localhost:5001", "evil.example/x@" + digest: "want localhost:5001", repository + ":go-stockroom": "want localhost:5001",
		repository + "@" + wrong: "other contents", repository + "@sha256:" + strings.Repeat("1", 64): "does not have it",
	} {
		_, err = r.Open(t.Context(), image)
		require.ErrorContains(t, err, want, image)
	}
	for _, bad := range []Registry{{}, {URL: "registry:5000", Repository: repository}, {URL: "https://x", Repository: "name"}, {URL: "https://x", Repository: "x/y:tag"}} {
		require.Error(t, bad.Check(), bad)
	}
}
