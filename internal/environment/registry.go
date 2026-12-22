package environment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Registry finds snapshots in an image registry, for a cluster, which has no
// Docker daemon to ask. The tag of a snapshot is the name of its repository and
// always points to the newest; moving or removing it withdraws the others.
// Only a Publisher writes to it.
type Registry struct {
	// URL is the registry as this process reaches it.
	URL string
	// Repository is the name of the images as the nodes of the cluster pull
	// them, such as registry.example/tada-environment.
	Repository string
	// Login is sent with every request, if it has a user. orchestrator-worker
	// reads without one; the Publisher needs one to write.
	Login Login
}

// Login for a registry, with HTTP basic authentication.
type Login struct {
	User, Password string
}

var (
	repositoryPattern = regexp.MustCompile(`^[a-z0-9.-]+(:[0-9]+)?(/[a-z0-9]+([._-][a-z0-9]+)*)+$`)
	registryClient    = &http.Client{Timeout: 30 * time.Second}
	// transferClient is for blobs, which can take minutes. The context ends them.
	transferClient   = &http.Client{}
	errNotInRegistry = errors.New("the registry does not have it")
)

// Media types of manifests that Registry reads.
const (
	ociManifest    = "application/vnd.oci.image.manifest.v1+json"
	dockerManifest = "application/vnd.docker.distribution.manifest.v2+json"
	ociIndex       = "application/vnd.oci.image.index.v1+json"
	dockerList     = "application/vnd.docker.distribution.manifest.list.v2+json"
)

// Check says what is wrong with the configuration.
func (r Registry) Check() error {
	if address, err := url.Parse(r.URL); err != nil || address.Scheme != "https" && address.Scheme != "http" || address.Host == "" {
		return fmt.Errorf("the address of the registry is %q and not a URL", r.URL)
	}
	if !repositoryPattern.MatchString(r.Repository) {
		return fmt.Errorf("the repository for snapshots is %q and not host/name", r.Repository)
	}
	return nil
}

// Latest returns the snapshot that has the name as its tag.
func (r Registry) Latest(ctx context.Context, name string) (Snapshot, error) {
	manifest, err := r.get(ctx, "manifests/"+url.PathEscape(name))
	if errors.Is(err, errNotInRegistry) {
		return Snapshot{}, fmt.Errorf("%s: %w", name, ErrNoSnapshot)
	}
	if err != nil {
		return Snapshot{}, err
	}
	snapshot, err := r.read(ctx, manifest)
	if err == nil && snapshot.Specification.Name != name {
		err = fmt.Errorf("the snapshot with the tag %s is of %s", name, snapshot.Specification.Name)
	}
	return snapshot, err
}

// Open returns a snapshot by its image, as Latest has given it.
func (r Registry) Open(ctx context.Context, image string) (Snapshot, error) {
	digest, ok := strings.CutPrefix(image, r.Repository+"@")
	if !ok || !imagePattern.MatchString(digest) {
		return Snapshot{}, fmt.Errorf("snapshot %q: want %s@sha256: and a hash", image, r.Repository)
	}
	manifest, err := r.verified(ctx, "manifests/", digest)
	if err != nil {
		return Snapshot{}, err
	}
	return r.read(ctx, manifest)
}

// read follows the manifest of an image to its labels.
func (r Registry) read(ctx context.Context, manifest []byte) (Snapshot, error) {
	image := r.Repository + "@" + digestOf(manifest)
	var content struct{ Config struct{ Digest string } }
	if err := json.Unmarshal(manifest, &content); err != nil {
		return Snapshot{}, fmt.Errorf("image %s: %w", image, err)
	}
	if !imagePattern.MatchString(content.Config.Digest) {
		return Snapshot{}, fmt.Errorf("image %s is not a single image", image) // such as a list for several platforms
	}
	config, err := r.verified(ctx, "blobs/", content.Config.Digest)
	if err != nil {
		return Snapshot{}, err
	}
	var labels struct {
		Config struct{ Labels map[string]string }
	}
	if err := json.Unmarshal(config, &labels); err != nil {
		return Snapshot{}, fmt.Errorf("image %s: %w", image, err)
	}
	var snapshot Snapshot
	if err := json.Unmarshal([]byte(labels.Config.Labels[LabelSnapshot]), &snapshot); err != nil {
		return Snapshot{}, fmt.Errorf("image %s is not a snapshot: %w", image, err)
	}
	snapshot.Image = image
	return snapshot, snapshot.Specification.check()
}

// verified gets what a digest names. A registry cannot give something else.
func (r Registry) verified(ctx context.Context, kind, digest string) ([]byte, error) {
	data, err := r.get(ctx, kind+digest)
	if err == nil && digestOf(data) != digest {
		err = fmt.Errorf("the registry gave other contents for %s", digest)
	}
	return data, err
}

func (r Registry) get(ctx context.Context, path string) ([]byte, error) {
	data, _, err := r.fetch(ctx, path, ociManifest, dockerManifest)
	return data, err
}

// fetch gets something small, with the media types that it accepts, and
// returns it with its own.
func (r Registry) fetch(ctx context.Context, path string, accept ...string) (_ []byte, kind string, err error) {
	header := http.Header{}
	for _, kind := range accept {
		header.Add("Accept", kind)
	}
	response, err := r.do(ctx, registryClient, http.MethodGet, r.address(path), header, nil, -1)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = response.Body.Close() }()
	if err := expect(response, path, http.StatusOK); err != nil {
		return nil, "", err
	}
	const most = 4 << 20 // both are small: no layers
	data, err := io.ReadAll(io.LimitReader(response.Body, most+1))
	if err == nil && len(data) > most {
		err = fmt.Errorf("registry: %s is too large", path)
	}
	return data, response.Header.Get("Content-Type"), err
}

// address of a path below the repository, such as manifests/<tag>.
func (r Registry) address(path string) string {
	_, name, _ := strings.Cut(r.Repository, "/")
	return strings.TrimSuffix(r.URL, "/") + "/v2/" + name + "/" + path
}

// do sends a request with the login. A size below zero means no body.
func (r Registry) do(ctx context.Context, client *http.Client, method, address string, header http.Header, body io.Reader, size int64) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return nil, err
	}
	if size >= 0 {
		request.ContentLength = size
		if size == 0 {
			request.Body = http.NoBody
		}
	}
	for name, values := range header {
		request.Header[name] = values
	}
	if r.Login.User != "" {
		request.SetBasicAuth(r.Login.User, r.Login.Password)
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("registry: %w", err)
	}
	return response, nil
}

// expect checks the status of a response, and closes it if it is another.
func expect(response *http.Response, path string, want ...int) error {
	for _, status := range want {
		if response.StatusCode == status {
			return nil
		}
	}
	_ = response.Body.Close()
	switch response.StatusCode {
	case http.StatusNotFound:
		return fmt.Errorf("%s: %w", path, errNotInRegistry)
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("registry: %s for %s; the login is missing or may not do this", response.Status, path)
	default:
		return fmt.Errorf("registry: %s for %s", response.Status, path)
	}
}

func digestOf(data []byte) string {
	hash := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(hash[:])
}
