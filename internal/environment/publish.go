package environment

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Publisher keeps snapshots in a registry, for a cluster. It needs no Docker:
// it puts each image together from the layers of the toolchain and the agent,
// and one more with the file of dependencies, and pushes it. Only the job
// env-builder has its login (threat T23).
//
// Each snapshot gets a tag of its own, with the time and the commit. The tag
// with the name of the repository moves to it at the very end, so a build
// that fails or stops leaves the one before in use.
type Publisher struct {
	// Snapshots is where it publishes, with a login that may write.
	Snapshots Registry
	// Toolchains has the toolchains, with the tags of ToolchainTag, as nodes
	// pull them: such as registry.example/tada-toolchain. Read without a login.
	Toolchains Registry
	// Agent is an image in the same registry as Toolchains with nothing but
	// /opt/tada, the stage layer of images/agent/Dockerfile, with its digest.
	// Empty for none.
	Agent string
	// Now is for tests; nil means time.Now.
	Now func() time.Time
}

var _ Store = Publisher{}

// Check says what is wrong with the configuration.
func (p Publisher) Check() error {
	if err := errors.Join(p.Snapshots.Check(), p.Toolchains.Check()); err != nil {
		return err
	}
	if p.Snapshots.Login.User == "" {
		return errors.New("the login for the registry of snapshots is missing")
	}
	if p.Agent != "" {
		if _, _, err := p.agentImage(); err != nil {
			return err
		}
	}
	return nil
}

// Current returns the newest snapshot if it is that of the commit, and was
// made from the same specification, toolchain and agent; then there is no
// reason for another one.
func (p Publisher) Current(ctx context.Context, spec Specification, commit string) (Snapshot, bool, error) {
	latest, err := p.Snapshots.Latest(ctx, spec.Name)
	if errors.Is(err, ErrNoSnapshot) {
		return Snapshot{}, false, nil
	}
	if err != nil {
		return Snapshot{}, false, err
	}
	toolchain, err := p.toolchain(ctx, spec.Toolchain)
	if err != nil {
		return Snapshot{}, false, err
	}
	same := latest.Commit == commit && latest.Toolchain == toolchain && latest.Agent == p.Agent &&
		reflect.DeepEqual(latest.Specification, spec)
	return latest, same, nil
}

// toolchain implements Store: the image of the toolchain with its digest,
// which deploying tada pushes.
func (p Publisher) toolchain(ctx context.Context, name string) (string, error) {
	tag, _, err := ToolchainTag(name)
	if err != nil {
		return "", err
	}
	_, digest, err := p.Toolchains.single(ctx, tag)
	if errors.Is(err, errNotInRegistry) {
		return "", fmt.Errorf("the toolchain %s:%s is not in the registry; deploying tada pushes it", p.Toolchains.Repository, tag)
	}
	if err != nil {
		return "", err
	}
	return p.Toolchains.Repository + "@" + digest, nil
}

func (p Publisher) agent() string { return p.Agent }

// agentImage returns the registry and the digest of the agent.
func (p Publisher) agentImage() (Registry, string, error) {
	repository, digest, ok := strings.Cut(p.Agent, "@")
	host, _, _ := strings.Cut(p.Toolchains.Repository, "/")
	if !ok || !imagePattern.MatchString(digest) || !repositoryPattern.MatchString(repository) || !strings.HasPrefix(repository, host+"/") {
		return Registry{}, "", fmt.Errorf("the agent %q: want an image of %s with @sha256: and its hash", p.Agent, host)
	}
	return Registry{URL: p.Toolchains.URL, Repository: repository}, digest, nil
}

// image is the part of a manifest and of a configuration that Publisher reads.
type (
	descriptor struct {
		MediaType string `json:"mediaType"`
		Digest    string `json:"digest"`
		Size      int64  `json:"size"`
		Platform  *struct {
			OS           string `json:"os"`
			Architecture string `json:"architecture"`
		} `json:"platform,omitempty"`
	}
	manifest struct {
		SchemaVersion int          `json:"schemaVersion"`
		MediaType     string       `json:"mediaType,omitempty"`
		Config        descriptor   `json:"config"`
		Layers        []descriptor `json:"layers"`
		Manifests     []descriptor `json:"manifests,omitempty"`
	}
	image struct {
		registry Registry
		manifest manifest
		config   map[string]json.RawMessage
	}
)

// single returns the manifest of an image for this platform, and its digest.
func (r Registry) single(ctx context.Context, reference string) (manifest, string, error) {
	for range 2 {
		data, kind, err := r.fetch(ctx, "manifests/"+reference, ociManifest, dockerManifest, ociIndex, dockerList)
		if err != nil {
			return manifest{}, "", err
		}
		if imagePattern.MatchString(reference) && digestOf(data) != reference {
			return manifest{}, "", fmt.Errorf("the registry gave other contents for %s", reference)
		}
		var m manifest
		if err := json.Unmarshal(data, &m); err != nil {
			return manifest{}, "", fmt.Errorf("%s:%s: %w", r.Repository, reference, err)
		}
		if kind = strings.TrimSpace(strings.Split(kind, ";")[0]); m.MediaType == "" {
			m.MediaType = kind
		}
		if m.MediaType != ociIndex && m.MediaType != dockerList {
			return m, digestOf(data), nil
		}
		// A list of images for several platforms: the one for this one.
		i := slices.IndexFunc(m.Manifests, func(d descriptor) bool {
			return d.Platform != nil && d.Platform.OS == "linux" && d.Platform.Architecture == runtime.GOARCH
		})
		if i < 0 {
			return manifest{}, "", fmt.Errorf("%s:%s has no image for linux/%s", r.Repository, reference, runtime.GOARCH)
		}
		reference = m.Manifests[i].Digest
	}
	return manifest{}, "", fmt.Errorf("%s: a list in a list", r.Repository)
}

// open reads the manifest and the configuration of an image.
func (r Registry) open(ctx context.Context, reference string) (image, error) {
	m, _, err := r.single(ctx, reference)
	if err != nil {
		return image{}, err
	}
	data, err := r.verified(ctx, "blobs/", m.Config.Digest)
	if err != nil {
		return image{}, err
	}
	i := image{registry: r, manifest: m}
	if err := json.Unmarshal(data, &i.config); err != nil {
		return image{}, fmt.Errorf("%s@%s: %w", r.Repository, reference, err)
	}
	return i, nil
}

// The media types of the layers in a new image, which is always OCI.
var layerTypes = map[string]string{
	"application/vnd.docker.image.rootfs.diff.tar.gzip": "application/vnd.oci.image.layer.v1.tar+gzip",
	"application/vnd.oci.image.layer.v1.tar+gzip":       "application/vnd.oci.image.layer.v1.tar+gzip",
	"application/vnd.oci.image.layer.v1.tar+zstd":       "application/vnd.oci.image.layer.v1.tar+zstd",
	"application/vnd.oci.image.layer.v1.tar":            "application/vnd.oci.image.layer.v1.tar",
}

// snapshot implements Store.
func (p Publisher) snapshot(ctx context.Context, toolchain string, snapshot Snapshot, latest bool, file *os.File) (string, error) {
	_, digest, _ := strings.Cut(toolchain, "@")
	base, err := p.Toolchains.open(ctx, digest)
	if err != nil {
		return "", err
	}
	parts := []image{base}
	if p.Agent != "" {
		registry, digest, err := p.agentImage()
		if err != nil {
			return "", err
		}
		agent, err := registry.open(ctx, digest)
		if err != nil {
			return "", err
		}
		parts = append(parts, agent)
	}

	// The layers of the others, which the registry of snapshots may have already.
	m := manifest{SchemaVersion: 2, MediaType: ociManifest}
	var diffIDs []string
	for _, part := range parts {
		var rootfs struct {
			DiffIDs []string `json:"diff_ids"`
		}
		if err := json.Unmarshal(part.config["rootfs"], &rootfs); err != nil || len(rootfs.DiffIDs) != len(part.manifest.Layers) {
			return "", fmt.Errorf("%s: the layers do not match the configuration", part.registry.Repository)
		}
		diffIDs = append(diffIDs, rootfs.DiffIDs...)
		for _, layer := range part.manifest.Layers {
			kind, ok := layerTypes[layer.MediaType]
			if !ok {
				return "", fmt.Errorf("%s: a layer of the type %q", part.registry.Repository, layer.MediaType)
			}
			if err := p.copyBlob(ctx, part.registry, layer); err != nil {
				return "", err
			}
			m.Layers = append(m.Layers, descriptor{MediaType: kind, Digest: layer.Digest, Size: layer.Size})
		}
	}

	// The file of dependencies, unpacked by nobody but a run in its sandbox.
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	layer := dependenciesLayer{file: file, size: info.Size()}
	hash := sha256.New()
	if err := layer.write(hash); err != nil {
		return "", err
	}
	ownLayer := descriptor{MediaType: "application/vnd.oci.image.layer.v1.tar", Digest: "sha256:" + hex.EncodeToString(hash.Sum(nil)), Size: layer.length()}
	if err := p.putBlob(ctx, ownLayer.Digest, ownLayer.Size, func(to io.Writer) error { return layer.write(to) }); err != nil {
		return "", err
	}
	m.Layers = append(m.Layers, ownLayer)
	diffIDs = append(diffIDs, ownLayer.Digest)

	// The configuration of the toolchain, with the layers and the labels.
	now := time.Now
	if p.Now != nil {
		now = p.Now
	}
	at := now().UTC()
	config, err := p.config(base.config, diffIDs, snapshot, latest, at)
	if err != nil {
		return "", err
	}
	m.Config = descriptor{MediaType: "application/vnd.oci.image.config.v1+json", Digest: digestOf(config), Size: int64(len(config))}
	if err := p.putBlob(ctx, m.Config.Digest, m.Config.Size, func(to io.Writer) error { _, err := to.Write(config); return err }); err != nil {
		return "", err
	}

	data, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	if err := p.Snapshots.putManifest(ctx, OwnTag(snapshot, at), data); err != nil {
		return "", err
	}
	if latest {
		if err := p.Snapshots.putManifest(ctx, snapshot.Specification.Name, data); err != nil {
			return "", err
		}
	}
	return p.Snapshots.Repository + "@" + digestOf(data), nil
}

// OwnTag is the tag of each snapshot: its name, the time and the commit.
func OwnTag(snapshot Snapshot, at time.Time) string {
	return snapshot.Specification.Name + "-" + at.Format("20060102T150405Z") + "-" + snapshot.Commit[:12]
}

// ownTagPattern matches what OwnTag gives, after the name and a dash.
var ownTagPattern = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}Z-[0-9a-f]{12}$`)

// config is that of the toolchain, with all layers, the labels and a history
// entry for each layer that it did not have.
func (p Publisher) config(base map[string]json.RawMessage, diffIDs []string, snapshot Snapshot, latest bool, at time.Time) ([]byte, error) {
	config := map[string]json.RawMessage{}
	for key, value := range base {
		config[key] = value
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(config["config"], &settings); err != nil || settings == nil {
		settings = map[string]json.RawMessage{}
	}
	labels := map[string]string{}
	if err := json.Unmarshal(settings["Labels"], &labels); err != nil || labels == nil {
		labels = map[string]string{}
	}
	label, err := json.Marshal(snapshot)
	if err != nil {
		return nil, err
	}
	labels[LabelSnapshot] = string(label)
	delete(labels, LabelLatest)
	if latest {
		labels[LabelLatest] = snapshot.Specification.Name
	}
	var history []map[string]any
	_ = json.Unmarshal(config["history"], &history)
	layers := 0
	for _, entry := range history {
		if empty, _ := entry["empty_layer"].(bool); !empty {
			layers++
		}
	}
	for ; layers < len(diffIDs); layers++ {
		history = append(history, map[string]any{"created": at.Format(time.RFC3339), "created_by": "tada env-builder"})
	}
	values := map[string]any{
		"rootfs": map[string]any{"type": "layers", "diff_ids": diffIDs}, "history": history, "created": at.Format(time.RFC3339),
	}
	for key, value := range values {
		if config[key], err = json.Marshal(value); err != nil {
			return nil, err
		}
	}
	if settings["Labels"], err = json.Marshal(labels); err != nil {
		return nil, err
	}
	if config["config"], err = json.Marshal(settings); err != nil {
		return nil, err
	}
	return json.Marshal(config)
}

// dependenciesLayer is a tar with one file, as the Dockerfile of Images makes
// it: /dependencies.tar, read-only and of root.
type dependenciesLayer struct {
	file *os.File
	size int64
}

func (d dependenciesLayer) length() int64 {
	return 512 + (d.size+511)/512*512 + 1024 // a header, the blocks and the end
}

func (d dependenciesLayer) write(to io.Writer) error {
	if _, err := d.file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	archive := tar.NewWriter(to)
	header := &tar.Header{
		Typeflag: tar.TypeReg, Name: strings.TrimPrefix(dependencies, "/"), Mode: 0o444, Size: d.size,
		ModTime: time.Unix(0, 0), Format: tar.FormatUSTAR,
	}
	if err := archive.WriteHeader(header); err != nil {
		return err
	}
	if _, err := io.CopyN(archive, d.file, d.size); err != nil {
		return err
	}
	return archive.Close()
}

// copyBlob puts a blob of another registry into that of snapshots, if it is
// not there yet. The registry checks its hash.
func (p Publisher) copyBlob(ctx context.Context, from Registry, blob descriptor) error {
	if !imagePattern.MatchString(blob.Digest) {
		return fmt.Errorf("%s: the layer %q", from.Repository, blob.Digest)
	}
	if has, err := p.Snapshots.has(ctx, blob.Digest); err != nil || has {
		return err
	}
	response, err := from.do(ctx, transferClient, http.MethodGet, from.address("blobs/"+blob.Digest), nil, nil, -1)
	if err != nil {
		return err
	}
	if err := expect(response, "blobs/"+blob.Digest, http.StatusOK); err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	return p.Snapshots.upload(ctx, blob.Digest, blob.Size, response.Body)
}

// putBlob uploads what write gives, if the registry does not have it yet.
func (p Publisher) putBlob(ctx context.Context, digest string, size int64, write func(io.Writer) error) error {
	if has, err := p.Snapshots.has(ctx, digest); err != nil || has {
		return err
	}
	reader, writer := io.Pipe()
	defer func() { _ = reader.Close() }()
	go func() { writer.CloseWithError(write(writer)) }()
	return p.Snapshots.upload(ctx, digest, size, reader)
}

// has says whether the repository has a blob.
func (r Registry) has(ctx context.Context, digest string) (bool, error) {
	response, err := r.do(ctx, registryClient, http.MethodHead, r.address("blobs/"+digest), nil, nil, -1)
	if err != nil {
		return false, err
	}
	err = expect(response, "blobs/"+digest, http.StatusOK)
	if errors.Is(err, errNotInRegistry) {
		return false, nil
	}
	_ = response.Body.Close()
	return err == nil, err
}

// upload sends a blob in one request.
func (r Registry) upload(ctx context.Context, digest string, size int64, body io.Reader) error {
	response, err := r.do(ctx, registryClient, http.MethodPost, r.address("blobs/uploads/"), nil, nil, 0)
	if err != nil {
		return err
	}
	if err := expect(response, "blobs/uploads/", http.StatusAccepted); err != nil {
		return err
	}
	_ = response.Body.Close()
	location, err := url.Parse(response.Header.Get("Location"))
	if err != nil || response.Header.Get("Location") == "" {
		return fmt.Errorf("registry: no place for the upload of %s", digest)
	}
	base, err := url.Parse(r.address(""))
	if err != nil {
		return err
	}
	target := base.ResolveReference(location)
	query := target.Query()
	query.Set("digest", digest)
	target.RawQuery = query.Encode()
	header := http.Header{"Content-Type": {"application/octet-stream"}}
	response, err = r.do(ctx, transferClient, http.MethodPut, target.String(), header, body, size)
	if err != nil {
		return err
	}
	if err := expect(response, "blobs/"+digest, http.StatusCreated); err != nil {
		return err
	}
	return response.Body.Close()
}

// putManifest gives an OCI manifest a tag.
func (r Registry) putManifest(ctx context.Context, tag string, data []byte) error {
	header := http.Header{"Content-Type": {ociManifest}}
	response, err := r.do(ctx, registryClient, http.MethodPut, r.address("manifests/"+url.PathEscape(tag)), header, bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	if err := expect(response, "manifests/"+tag, http.StatusCreated); err != nil {
		return err
	}
	return response.Body.Close()
}

// Withdraw deletes a snapshot, as Latest or Open gave it, with every tag that
// points to it. If it was the newest, the newest of the others with the same
// name gets its place; without one, runs find none and say so. A repeat of a
// run that used it then fails.
func (p Publisher) Withdraw(ctx context.Context, image string) (newest Snapshot, err error) {
	snapshot, err := p.Snapshots.Open(ctx, image)
	if err != nil {
		return Snapshot{}, err
	}
	_, digest, _ := strings.Cut(image, "@")
	response, err := p.Snapshots.do(ctx, registryClient, http.MethodDelete, p.Snapshots.address("manifests/"+digest), nil, nil, -1)
	if err != nil {
		return Snapshot{}, err
	}
	if err := expect(response, "manifests/"+digest, http.StatusAccepted); err != nil {
		return Snapshot{}, err
	}
	_ = response.Body.Close()

	name := snapshot.Specification.Name
	if newest, err = p.Snapshots.Latest(ctx, name); !errors.Is(err, ErrNoSnapshot) {
		return newest, err // the newest was another one
	}
	data, _, err := p.Snapshots.fetch(ctx, "tags/list")
	if err != nil {
		return Snapshot{}, err
	}
	var list struct{ Tags []string }
	if err := json.Unmarshal(data, &list); err != nil {
		return Snapshot{}, err
	}
	var tags []string
	for _, tag := range list.Tags {
		if rest, ok := strings.CutPrefix(tag, name+"-"); ok && ownTagPattern.MatchString(rest) {
			tags = append(tags, tag)
		}
	}
	if len(tags) == 0 {
		return Snapshot{}, fmt.Errorf("%s: %w", name, ErrNoSnapshot)
	}
	slices.Sort(tags) // by time, which comes first
	data, err = p.Snapshots.get(ctx, "manifests/"+tags[len(tags)-1])
	if err != nil {
		return Snapshot{}, err
	}
	if err := p.Snapshots.putManifest(ctx, name, data); err != nil {
		return Snapshot{}, err
	}
	return p.Snapshots.Latest(ctx, name)
}
