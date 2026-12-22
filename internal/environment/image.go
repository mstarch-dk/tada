package environment

import (
	"archive/tar"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"tada/images"
)

const (
	// LabelSnapshot has the description of a snapshot.
	LabelSnapshot = "tada.environment.snapshot"
	// LabelLatest has the name of the repository. A snapshot of an older commit,
	// such as for an evaluation, does not have it.
	LabelLatest = "tada.environment.latest"
	// dependencies is the file in a snapshot that each run unpacks for itself. It is
	// not in a directory, because COPY would give that the same mode.
	dependencies = "/dependencies.tar"
)

var imagePattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// Images keeps toolchains and snapshots as images of a Docker daemon, which
// must be that of the sandboxes.
type Images struct {
	// Host is the daemon, as in docker.Config. Empty means this machine.
	Host string
	// Agent is the image with the agent in /opt/tada, which each snapshot then
	// also has: a name with a tag, because a build cannot start from an ID. Empty
	// for none, which is enough for gates and reports.
	Agent string
}

// Open returns a snapshot by its image, which is sha256: and the hash that the
// manifest of a run records.
func (i Images) Open(ctx context.Context, image string) (Snapshot, error) {
	if !imagePattern.MatchString(image) {
		return Snapshot{}, fmt.Errorf("snapshot %q: want sha256: and a hash", image)
	}
	out, err := i.docker(ctx, nil, "image", "inspect", "--format", `{{index .Config.Labels "`+LabelSnapshot+`"}}`, image)
	if err != nil {
		return Snapshot{}, err
	}
	snapshot := Snapshot{}
	if err := json.Unmarshal([]byte(out), &snapshot); err != nil {
		return Snapshot{}, fmt.Errorf("image %s is not a snapshot: %w", image, err)
	}
	snapshot.Image = image
	return snapshot, snapshot.Specification.check()
}

// ErrNoSnapshot means that there is none yet, or that it was withdrawn.
var ErrNoSnapshot = errors.New("there is no snapshot")

// Latest returns the newest snapshot that was the tip of the default branch
// when it was built. Removing the image withdraws a snapshot.
func (i Images) Latest(ctx context.Context, name string) (Snapshot, error) {
	out, err := i.docker(ctx, nil, "image", "ls", "--no-trunc", "--quiet", "--filter", "label="+LabelLatest+"="+name)
	if err != nil {
		return Snapshot{}, err
	}
	var newest string
	var built time.Time
	for image := range strings.FieldsSeq(out) {
		created, err := i.docker(ctx, nil, "image", "inspect", "--format", "{{.Created}}", image)
		if err != nil {
			return Snapshot{}, err
		}
		at, err := time.Parse(time.RFC3339Nano, created)
		if err != nil {
			return Snapshot{}, err
		}
		if at.After(built) {
			newest, built = image, at
		}
	}
	if newest == "" {
		return Snapshot{}, fmt.Errorf("%s: %w", name, ErrNoSnapshot)
	}
	return i.Open(ctx, newest)
}

// At returns the snapshot of one commit that was built last. Only evaluations
// and other measurements want one that is not the latest.
func (i Images) At(ctx context.Context, name, commit string) (Snapshot, error) {
	if len(commit) < 12 {
		return Snapshot{}, fmt.Errorf("commit %q: want the full hash", commit)
	}
	image, err := i.docker(ctx, nil, "image", "ls", "--no-trunc", "--quiet", snapshotTag(name, commit))
	if err != nil {
		return Snapshot{}, err
	}
	if image == "" {
		return Snapshot{}, fmt.Errorf("%s at %s: %w", name, commit, ErrNoSnapshot)
	}
	snapshot, err := i.Open(ctx, image)
	if err == nil && (snapshot.Commit != commit || snapshot.Specification.Name != name) {
		err = fmt.Errorf("the image %s is of %s at %s", image, snapshot.Specification.Name, snapshot.Commit)
	}
	return snapshot, err
}

func snapshotTag(name, commit string) string { return "tada-environment:" + name + "-" + commit[:12] }

// toolchain builds the image that a specification names, and returns its tag.
// The Dockerfile is tada's own, has no context, and downloads only what it
// names with a version or digest.
func (i Images) toolchain(ctx context.Context, name string) (string, error) {
	tag, dockerfile, err := ToolchainTag(name)
	if err != nil {
		return "", err
	}
	tag = "tada-toolchain:" + tag
	_, err = i.docker(ctx, bytes.NewReader(dockerfile), "build", "--quiet", "--provenance=false", "--tag", tag, "-")
	return tag, err
}

// agent is the image of the agent that each snapshot gets, or empty.
func (i Images) agent() string { return i.Agent }

// ToolchainTag is the tag of a toolchain, which changes with its Dockerfile,
// and that Dockerfile. A registry has the image under this tag in the
// repository tada-toolchain, so that a cluster finds it.
func ToolchainTag(name string) (string, []byte, error) {
	dockerfile, err := images.Files.ReadFile(name + ".Dockerfile")
	if err != nil {
		return "", nil, err
	}
	hash := sha256.Sum256(dockerfile)
	return name + "-" + hex.EncodeToString(hash[:6]), dockerfile, nil
}

// snapshot puts the file with the dependencies in an image. Nothing unpacks it
// here: it is the work of code that tada does not trust (threat T19).
func (i Images) snapshot(ctx context.Context, toolchain string, snapshot Snapshot, latest bool, file *os.File) (string, error) {
	label, err := json.Marshal(snapshot)
	if err != nil {
		return "", err
	}
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	dockerfile := "FROM " + toolchain + "\n"
	if i.Agent != "" {
		dockerfile += "COPY --from=" + i.Agent + " /opt/tada /opt/tada\n"
	}
	dockerfile += "COPY --chown=0:0 --chmod=0444 dependencies.tar " + dependencies + "\n"
	reader, writer := io.Pipe()
	defer func() { _ = reader.Close() }() // ends the writer, also when docker fails
	go func() {
		archive := tar.NewWriter(writer)
		err := errors.Join(
			archive.WriteHeader(&tar.Header{Name: "Dockerfile", Mode: 0o444, Size: int64(len(dockerfile))}),
			write(archive, strings.NewReader(dockerfile)),
			archive.WriteHeader(&tar.Header{Name: "dependencies.tar", Mode: 0o444, Size: info.Size()}),
			write(archive, file),
			archive.Close(),
		)
		writer.CloseWithError(err)
	}()
	args := []string{
		"build", "--quiet", "--provenance=false", "--label", LabelSnapshot + "=" + string(label),
		"--tag", snapshotTag(snapshot.Specification.Name, snapshot.Commit),
	}
	if latest {
		args = append(args, "--label", LabelLatest+"="+snapshot.Specification.Name)
	}
	return i.docker(ctx, reader, append(args, "-")...)
}

func write(to io.Writer, from io.Reader) error {
	_, err := io.Copy(to, from)
	return err
}

func (i Images) docker(ctx context.Context, stdin io.Reader, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &stdout, &stderr
	// Not the whole environment: a build has no use for the credentials of the
	// process that asks for it.
	for _, name := range []string{"PATH", "HOME", "SSH_AUTH_SOCK", "DOCKER_CONFIG", "DOCKER_HOST"} {
		if value := os.Getenv(name); value != "" && (name != "DOCKER_HOST" || i.Host == "") {
			cmd.Env = append(cmd.Env, name+"="+value)
		}
	}
	if i.Host != "" {
		cmd.Env = append(cmd.Env, "DOCKER_HOST="+i.Host)
	}
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("docker %s: %w: %s", args[0], cmp.Or(ctx.Err(), err), strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}
