package environment

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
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
	// Login is sent with every request, if it has a user. The Publisher has one
	// that may write.
	Login Login
	// LoginFile has the login in the format of Docker, as a Secret of the type
	// kubernetes.io/dockerconfigjson is mounted, for the host of Repository. It
	// is read for every request, so a changed login needs no restart. Empty:
	// Login.
	LoginFile string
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
	_, err := r.login()
	return err
}

// login is what the next request sends.
func (r Registry) login() (Login, error) {
	if r.LoginFile == "" {
		return r.Login, nil
	}
	data, err := os.ReadFile(r.LoginFile)
	if err != nil {
		return Login{}, fmt.Errorf("the login for the registry: %w", err)
	}
	var config struct {
		Auths map[string]struct{ Username, Password, Auth string }
	}
	// Without the error of the parser, which can quote the file.
	if json.Unmarshal(data, &config) != nil {
		return Login{}, fmt.Errorf("the login for the registry: %s is not a configuration of Docker", r.LoginFile)
	}
	host, _, _ := strings.Cut(r.Repository, "/")
	entry, ok := config.Auths[host]
	if !ok {
		entry, ok = config.Auths["https://"+host]
	}
	if !ok {
		return Login{}, fmt.Errorf("the login for the registry: %s has none for %s", r.LoginFile, host)
	}
	login := Login{User: entry.Username, Password: entry.Password}
	if entry.Auth != "" { // the same as one value, which wins for the nodes too
		both, err := base64.StdEncoding.DecodeString(entry.Auth)
		user, password, ok := strings.Cut(string(both), ":")
		if err != nil || !ok {
			return Login{}, fmt.Errorf("the login for the registry: auth for %s in %s is not base64 of user:password", host, r.LoginFile)
		}
		login = Login{User: user, Password: password}
	}
	if login.User == "" || login.Password == "" {
		return Login{}, fmt.Errorf("the login for the registry: %s has no user or no password for %s", r.LoginFile, host)
	}
	return login, nil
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

// Missing finds nothing: in a cluster, the nodes fetch the images of services.
func (r Registry) Missing(context.Context, []Service) ([]Service, error) { return nil, nil }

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
	request, err := http.NewRequestWithContext(ctx, method, address, body) //nolint:gosec // the registry of the deployment
	if err != nil {
		return nil, err
	}
	if size >= 0 {
		request.ContentLength = size
		if size == 0 {
			request.Body = http.NoBody
		}
	}
	maps.Copy(request.Header, header)
	login, err := r.login()
	if err != nil {
		return nil, err
	}
	if login.User != "" {
		request.SetBasicAuth(login.User, login.Password)
	}
	response, err := client.Do(request) //nolint:gosec // as above
	if err != nil {
		return nil, fmt.Errorf("registry: %w", err)
	}
	return response, nil
}

// expect checks the status of a response, and closes it if it is another.
func expect(response *http.Response, path string, want ...int) error {
	if slices.Contains(want, response.StatusCode) {
		return nil
	}
	_ = response.Body.Close()
	switch response.StatusCode {
	case http.StatusNotFound:
		return fmt.Errorf("%s: %w", path, errNotInRegistry)
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("registry: %s for %s: %s", response.Status, path, refusal(response))
	default:
		return fmt.Errorf("registry: %s for %s", response.Status, path)
	}
}

// refusal says why a registry did not accept a request, without the password.
func refusal(response *http.Response) string {
	user, _, sent := response.Request.BasicAuth()
	switch {
	case !sent:
		return "it asks for a login, and tada has none for it"
	case response.StatusCode == http.StatusForbidden:
		return fmt.Sprintf("the login %q may not do this", user)
	case strings.HasPrefix(strings.ToLower(response.Header.Get("WWW-Authenticate")), "bearer"):
		return fmt.Sprintf("it did not accept the login %q; it asks for a token, and tada only sends a user and a password", user)
	default:
		return fmt.Sprintf("the login %q is wrong or has expired", user)
	}
}

func digestOf(data []byte) string {
	hash := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(hash[:])
}
