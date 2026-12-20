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
//
// It only reads, and without a login: there is no registry yet that needs one.
type Registry struct {
	// URL is the registry as this process reaches it.
	URL string
	// Repository is the name of the images as the nodes of the cluster pull
	// them, such as registry.example/tada-environment.
	Repository string
}

var (
	repositoryPattern = regexp.MustCompile(`^[a-z0-9.-]+(:[0-9]+)?(/[a-z0-9]+([._-][a-z0-9]+)*)+$`)
	registryClient    = &http.Client{Timeout: 30 * time.Second}
	errNotInRegistry  = errors.New("the registry does not have it")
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
	_, name, _ := strings.Cut(r.Repository, "/")
	address := strings.TrimSuffix(r.URL, "/") + "/v2/" + name + "/" + path
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	for _, kind := range []string{"application/vnd.oci.image.manifest.v1+json", "application/vnd.docker.distribution.manifest.v2+json"} {
		request.Header.Add("Accept", kind)
	}
	response, err := registryClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("registry: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, fmt.Errorf("%s: %w", path, errNotInRegistry)
	default:
		return nil, fmt.Errorf("registry: %s for %s", response.Status, path)
	}
	const most = 4 << 20 // both are small: no layers
	data, err := io.ReadAll(io.LimitReader(response.Body, most+1))
	if err == nil && len(data) > most {
		err = fmt.Errorf("registry: %s is too large", path)
	}
	return data, err
}

func digestOf(data []byte) string {
	hash := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(hash[:])
}
