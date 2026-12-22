package environment

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

// TestRegistryLogin: the login comes from a file that can change, and a refused
// one is never taken for a missing snapshot.
func TestRegistryLogin(t *testing.T) {
	spec, err := Load("go-stockroom")
	require.NoError(t, err)
	label, err := json.Marshal(Snapshot{Specification: spec, Commit: strings.Repeat("a", 40), Day: "2026-12-20"})
	require.NoError(t, err)
	config, err := json.Marshal(map[string]any{"config": map[string]any{"Labels": map[string]string{LabelSnapshot: string(label)}}})
	require.NoError(t, err)
	manifest := `{"config":{"digest":"` + digestOf(config) + `"}}`

	password, status, challenge := "first", http.StatusUnauthorized, `Basic realm="snapshots"`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, given, _ := r.BasicAuth(); user != "reader" || given != password {
			w.Header().Set("WWW-Authenticate", challenge)
			w.WriteHeader(status)
			return
		}
		switch strings.TrimPrefix(r.URL.Path, "/v2/tada-environment/") {
		case "manifests/go-stockroom", "manifests/" + digestOf([]byte(manifest)):
			_, _ = w.Write([]byte(manifest))
		case "blobs/" + digestOf(config):
			_, _ = w.Write(config)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	file := filepath.Join(t.TempDir(), "config.json")
	write := func(content string) { require.NoError(t, os.WriteFile(file, []byte(content), 0o600)) }
	entry := func(password string) string {
		return `{"auths":{"other.example":{"username":"x","password":"y"},"registry.example:5000":{"username":"reader","password":"` + password + `"}}}`
	}
	r := Registry{URL: server.URL, Repository: "registry.example:5000/tada-environment", LoginFile: file}
	refused := func(r Registry, want ...string) {
		t.Helper()
		_, latest := r.Latest(t.Context(), "go-stockroom")
		_, open := r.Open(t.Context(), r.Repository+"@"+digestOf([]byte(manifest)))
		for _, err := range []error{latest, open} {
			require.NotErrorIs(t, err, ErrNoSnapshot)
			for _, part := range want {
				require.ErrorContains(t, err, part)
			}
			require.NotContains(t, err.Error(), "first")
		}
	}

	write(entry("first"))
	require.NoError(t, r.Check())
	latest, err := r.Latest(t.Context(), "go-stockroom")
	require.NoError(t, err)
	_, err = r.Open(t.Context(), latest.Image)
	require.NoError(t, err)
	_, err = r.Latest(t.Context(), "never-built")
	require.ErrorIs(t, err, ErrNoSnapshot, "only with a login that works")

	password = "second"
	refused(r, "401", `the login "reader" is wrong or has expired`)
	challenge = `Bearer realm="https://registry.example/token"`
	refused(r, "401", "asks for a token")
	status = http.StatusForbidden
	refused(r, "403", `the login "reader" may not do this`)
	status = http.StatusUnauthorized
	refused(Registry{URL: r.URL, Repository: r.Repository}, "401", "tada has none")

	// The same Registry goes on with the new one. auth is the short form.
	write(`{"auths":{"registry.example:5000":{"auth":"` + base64.StdEncoding.EncodeToString([]byte("reader:second")) + `"}}}`)
	_, err = r.Latest(t.Context(), "go-stockroom")
	require.NoError(t, err)

	for content, want := range map[string]string{
		"first": "not a configuration of Docker", `{"auths":{"other.example":{"auth":"eDp5"}}}`: "none for registry.example:5000",
		`{"auths":{"registry.example:5000":{"username":"reader"}}}`: "no password", `{"auths":{"registry.example:5000":{"auth":"first"}}}`: "not base64",
	} {
		write(content)
		require.ErrorContains(t, r.Check(), want)
		refused(r, want)
	}
	require.NoError(t, os.Remove(file))
	refused(r, "the login for the registry", "no such file")
}
