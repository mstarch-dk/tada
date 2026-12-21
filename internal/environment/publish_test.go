package environment

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// fakeRegistry speaks enough of the Distribution API for Publisher. With a
// writer, it asks for that login for everything but GET and HEAD, as the
// registry of kind does.
type fakeRegistry struct {
	t      *testing.T
	writer Login
	mu     sync.Mutex
	blobs  map[string][]byte
	// manifests by digest, and tags to digests
	manifests map[string][]byte
	tags      map[string]string
	// fail makes requests fail whose method and path contain it.
	fail string
}

func newFakeRegistry(t *testing.T, writer Login) (*fakeRegistry, *httptest.Server) {
	f := &fakeRegistry{t: t, writer: writer, blobs: map[string][]byte{}, manifests: map[string][]byte{}, tags: map[string]string{}}
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	return f, server
}

func (f *fakeRegistry) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != "" && strings.Contains(r.Method+" "+r.URL.Path, f.fail) {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if user, password, ok := r.BasicAuth(); !ok || f.writer.User == "" || user != f.writer.User || password != f.writer.Password {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
	}
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/v2/"), "/", 3)
	if len(parts) < 2 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	kind, rest := parts[1], ""
	if len(parts) == 3 {
		rest = parts[2]
	}
	switch {
	case kind == "tags" && r.Method == http.MethodGet:
		var tags []string
		for tag := range f.tags {
			tags = append(tags, tag)
		}
		slices.Sort(tags)
		_ = json.NewEncoder(w).Encode(map[string]any{"name": parts[0], "tags": tags})
	case kind == "blobs" && rest == "uploads/" && r.Method == http.MethodPost:
		w.Header().Set("Location", "/v2/"+parts[0]+"/blobs/uploads/some-id?_state=x")
		w.WriteHeader(http.StatusAccepted)
	case kind == "blobs" && strings.HasPrefix(rest, "uploads/") && r.Method == http.MethodPut:
		data, err := io.ReadAll(r.Body)
		require.NoError(f.t, err)
		digest := r.URL.Query().Get("digest")
		if digestOf(data) != digest || r.URL.Query().Get("_state") != "x" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.blobs[digest] = data
		w.WriteHeader(http.StatusCreated)
	case kind == "blobs":
		data, ok := f.blobs[rest]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(data)))
		_, _ = w.Write(data)
	case kind == "manifests" && r.Method == http.MethodPut:
		data, err := io.ReadAll(r.Body)
		require.NoError(f.t, err)
		var m manifest
		require.NoError(f.t, json.Unmarshal(data, &m))
		for _, d := range append([]descriptor{m.Config}, m.Layers...) {
			if _, ok := f.blobs[d.Digest]; !ok && m.Manifests == nil {
				w.WriteHeader(http.StatusBadRequest) // a manifest needs its blobs
				return
			}
		}
		f.manifests[digestOf(data)] = data
		if !imagePattern.MatchString(rest) {
			f.tags[rest] = digestOf(data)
		}
		w.WriteHeader(http.StatusCreated)
	case kind == "manifests" && r.Method == http.MethodDelete:
		if _, ok := f.manifests[rest]; !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		delete(f.manifests, rest)
		for tag, digest := range f.tags {
			if digest == rest {
				delete(f.tags, tag)
			}
		}
		w.WriteHeader(http.StatusAccepted)
	case kind == "manifests":
		digest := rest
		if tagged, ok := f.tags[rest]; ok {
			digest = tagged
		}
		data, ok := f.manifests[digest]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var m manifest
		require.NoError(f.t, json.Unmarshal(data, &m))
		w.Header().Set("Content-Type", m.MediaType)
		_, _ = w.Write(data)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// image adds an image with gzip layers of Docker, as docker push makes it,
// and returns the digest of its manifest.
func (f *fakeRegistry) image(tag string, labels map[string]string, layers ...string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := manifest{SchemaVersion: 2, MediaType: dockerManifest}
	var diffIDs []string
	for _, layer := range layers {
		data := []byte("layer " + layer)
		f.blobs[digestOf(data)] = data
		m.Layers = append(m.Layers, descriptor{MediaType: "application/vnd.docker.image.rootfs.diff.tar.gzip", Digest: digestOf(data), Size: int64(len(data))})
		diffIDs = append(diffIDs, digestOf([]byte("unpacked "+layer)))
	}
	config, err := json.Marshal(map[string]any{
		"architecture": "amd64", "os": "linux", "config": map[string]any{"User": "10001", "Labels": labels},
		"rootfs": map[string]any{"type": "layers", "diff_ids": diffIDs}, "history": []any{map[string]any{"created_by": "FROM"}},
	})
	require.NoError(f.t, err)
	f.blobs[digestOf(config)] = config
	m.Config = descriptor{MediaType: "application/vnd.docker.container.image.v1+json", Digest: digestOf(config), Size: int64(len(config))}
	data, err := json.Marshal(m)
	require.NoError(f.t, err)
	f.manifests[digestOf(data)] = data
	f.tags[tag] = digestOf(data)
	return digestOf(data)
}

type publishTest struct {
	publisher Publisher
	snapshots *fakeRegistry
	images    *fakeRegistry
	spec      Specification
	agent     string
	file      *os.File
}

func newPublishTest(t *testing.T) *publishTest {
	spec, err := Load("go-stockroom")
	require.NoError(t, err)
	writer := Login{User: "env-builder", Password: "secret"}
	snapshots, snapshotServer := newFakeRegistry(t, writer)
	images, imageServer := newFakeRegistry(t, Login{})
	tag, _, err := ToolchainTag(spec.Toolchain)
	require.NoError(t, err)
	images.image(tag, map[string]string{"org.opencontainers.image.title": "go"}, "base", "go")
	agent := images.image("agent", nil, "agent")

	file, err := os.Create(filepath.Join(t.TempDir(), "dependencies.tar"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })
	_, err = file.WriteString("the installed dependencies")
	require.NoError(t, err)

	host := strings.TrimPrefix(imageServer.URL, "http://")
	clock := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	return &publishTest{
		publisher: Publisher{
			Snapshots:  Registry{URL: snapshotServer.URL, Repository: "localhost:5002/tada-environment", Login: writer},
			Toolchains: Registry{URL: imageServer.URL, Repository: host + "/tada-toolchain"},
			Agent:      host + "/tada-agent@" + agent,
			Now:        func() time.Time { clock = clock.Add(time.Minute); return clock },
		},
		snapshots: snapshots, images: images, spec: spec, agent: host + "/tada-agent@" + agent, file: file,
	}
}

// publish does what Builder does once the dependencies are installed.
func (p *publishTest) publish(t *testing.T, commit string) (Snapshot, error) {
	toolchain, err := p.publisher.toolchain(t.Context(), p.spec.Toolchain)
	require.NoError(t, err)
	snapshot := Snapshot{Specification: p.spec, Commit: commit, Day: "2026-12-21", Toolchain: toolchain, Agent: p.publisher.agent()}
	snapshot.Image, err = p.publisher.snapshot(t.Context(), toolchain, snapshot, true, p.file)
	return snapshot, err
}

func TestPublisher(t *testing.T) {
	p := newPublishTest(t)
	require.NoError(t, p.publisher.Check())
	first := strings.Repeat("a", 40)
	_, same, err := p.publisher.Current(t.Context(), p.spec, first)
	require.NoError(t, err)
	require.False(t, same, "there is none yet")

	published, err := p.publish(t, first)
	require.NoError(t, err)
	latest, err := p.publisher.Snapshots.Latest(t.Context(), "go-stockroom")
	require.NoError(t, err)
	require.Equal(t, published, latest)
	require.True(t, strings.HasPrefix(latest.Toolchain, p.publisher.Toolchains.Repository+"@sha256:"), latest.Toolchain)
	require.Contains(t, p.snapshots.tags, "go-stockroom-20261221T100100Z-aaaaaaaaaaaa")

	// The layers of the toolchain and the agent, as they were, and one with the file.
	_, digest, _ := strings.Cut(latest.Image, "@")
	var m manifest
	require.NoError(t, json.Unmarshal(p.snapshots.manifests[digest], &m))
	require.Equal(t, ociManifest, m.MediaType)
	require.Len(t, m.Layers, 4)
	for i, name := range []string{"base", "go", "agent"} {
		require.Equal(t, digestOf([]byte("layer "+name)), m.Layers[i].Digest)
		require.Equal(t, "application/vnd.oci.image.layer.v1.tar+gzip", m.Layers[i].MediaType)
	}
	archive := tar.NewReader(bytes.NewReader(p.snapshots.blobs[m.Layers[3].Digest]))
	header, err := archive.Next()
	require.NoError(t, err)
	require.Equal(t, "dependencies.tar", header.Name)
	require.Equal(t, int64(0o444), header.Mode)
	require.Equal(t, 0, header.Uid)
	content, err := io.ReadAll(archive)
	require.NoError(t, err)
	require.Equal(t, "the installed dependencies", string(content))
	_, err = archive.Next()
	require.ErrorIs(t, err, io.EOF)
	require.Equal(t, int64(len(p.snapshots.blobs[m.Layers[3].Digest])), m.Layers[3].Size)

	var config struct {
		Config struct {
			User   string
			Labels map[string]string
		}
		RootFS struct {
			DiffIDs []string `json:"diff_ids"`
		} `json:"rootfs"`
		History []any
	}
	require.NoError(t, json.Unmarshal(p.snapshots.blobs[m.Config.Digest], &config))
	require.Equal(t, "10001", config.Config.User, "the settings of the toolchain stay")
	require.Equal(t, "go", config.Config.Labels["org.opencontainers.image.title"])
	require.Equal(t, "go-stockroom", config.Config.Labels[LabelLatest])
	require.Len(t, config.RootFS.DiffIDs, 4)
	require.Equal(t, m.Layers[3].Digest, config.RootFS.DiffIDs[3], "an uncompressed layer")
	require.Len(t, config.History, 4)

	// Nothing changed: no reason for another one. Another commit, toolchain or agent is.
	_, same, err = p.publisher.Current(t.Context(), p.spec, first)
	require.NoError(t, err)
	require.True(t, same)
	_, same, err = p.publisher.Current(t.Context(), p.spec, strings.Repeat("b", 40))
	require.NoError(t, err)
	require.False(t, same)
	other := p.publisher
	other.Agent = ""
	_, same, err = other.Current(t.Context(), p.spec, first)
	require.NoError(t, err)
	require.False(t, same)

	// A second one shares the layers, and takes the tag.
	second, err := p.publish(t, strings.Repeat("b", 40))
	require.NoError(t, err)
	latest, err = p.publisher.Snapshots.Latest(t.Context(), "go-stockroom")
	require.NoError(t, err)
	require.Equal(t, second.Image, latest.Image)
	opened, err := p.publisher.Snapshots.Open(t.Context(), published.Image)
	require.NoError(t, err, "the first stays, for a repeat of its runs")
	require.Equal(t, first, opened.Commit)

	// Withdrawn, the one before takes its place; then there is none.
	newest, err := p.publisher.Withdraw(t.Context(), second.Image)
	require.NoError(t, err)
	require.Equal(t, published.Image, newest.Image)
	_, err = p.publisher.Snapshots.Open(t.Context(), second.Image)
	require.Error(t, err)
	_, err = p.publisher.Withdraw(t.Context(), published.Image)
	require.ErrorIs(t, err, ErrNoSnapshot)
	_, err = p.publisher.Snapshots.Latest(t.Context(), "go-stockroom")
	require.ErrorIs(t, err, ErrNoSnapshot)
}

// A build that fails or stops before the end leaves the snapshot before in use.
func TestPublisherKeepsTheOneBefore(t *testing.T) {
	p := newPublishTest(t)
	before, err := p.publish(t, strings.Repeat("a", 40))
	require.NoError(t, err)
	for _, step := range []string{"PUT /v2/tada-environment/blobs/uploads/", "PUT /v2/tada-environment/manifests/go-stockroom-"} {
		p.snapshots.fail = step
		_, err = p.publish(t, strings.Repeat("b", 40))
		require.Error(t, err, step)
		p.snapshots.fail = ""
		latest, err := p.publisher.Snapshots.Latest(t.Context(), "go-stockroom")
		require.NoError(t, err)
		require.Equal(t, before.Image, latest.Image, step)
	}

	// The same for a build that is stopped.
	toolchain, err := p.publisher.toolchain(t.Context(), p.spec.Toolchain)
	require.NoError(t, err)
	cancelled, stop := context.WithCancel(t.Context())
	stop()
	_, err = p.publisher.snapshot(cancelled, toolchain, Snapshot{Specification: p.spec, Commit: strings.Repeat("c", 40)}, true, p.file)
	require.Error(t, err)
	latest, err := p.publisher.Snapshots.Latest(t.Context(), "go-stockroom")
	require.NoError(t, err)
	require.Equal(t, before.Image, latest.Image)
}

func TestPublisherNeedsTheLoginAndTheToolchain(t *testing.T) {
	p := newPublishTest(t)
	without := p.publisher
	without.Snapshots.Login = Login{}
	require.ErrorContains(t, without.Check(), "login")
	toolchain, err := without.toolchain(t.Context(), p.spec.Toolchain)
	require.NoError(t, err)
	_, err = without.snapshot(t.Context(), toolchain, Snapshot{Specification: p.spec, Commit: strings.Repeat("a", 40)}, true, p.file)
	require.ErrorContains(t, err, "401")
	wrong := p.publisher
	wrong.Snapshots.Login.Password = "guessed"
	_, err = wrong.snapshot(t.Context(), toolchain, Snapshot{Specification: p.spec, Commit: strings.Repeat("a", 40)}, true, p.file)
	require.ErrorContains(t, err, "login")
	require.Empty(t, p.snapshots.tags)

	_, err = p.publisher.toolchain(t.Context(), "python-node")
	require.ErrorContains(t, err, "deploying tada pushes it")
	for _, agent := range []string{"tada-agent:latest", p.agent[:strings.Index(p.agent, "@")], "elsewhere.example/tada-agent@" + strings.Split(p.agent, "@")[1]} {
		bad := p.publisher
		bad.Agent = agent
		require.Error(t, bad.Check(), agent)
	}
}

// docker push can make a list of images for several platforms.
func TestPublisherTakesTheImageOfThisPlatform(t *testing.T) {
	p := newPublishTest(t)
	tag, _, err := ToolchainTag(p.spec.Toolchain)
	require.NoError(t, err)
	single := p.images.tags[tag]
	list, err := json.Marshal(manifest{SchemaVersion: 2, MediaType: ociIndex, Manifests: []descriptor{
		{MediaType: dockerManifest, Digest: digestOf([]byte("other")), Platform: &struct {
			OS           string `json:"os"`
			Architecture string `json:"architecture"`
		}{"linux", "s390x"}},
		{MediaType: dockerManifest, Digest: single, Platform: &struct {
			OS           string `json:"os"`
			Architecture string `json:"architecture"`
		}{"linux", runtime.GOARCH}},
	}})
	require.NoError(t, err)
	p.images.manifests[digestOf(list)] = list
	p.images.tags[tag] = digestOf(list)
	toolchain, err := p.publisher.toolchain(t.Context(), p.spec.Toolchain)
	require.NoError(t, err)
	require.Equal(t, p.publisher.Toolchains.Repository+"@"+single, toolchain)
}
