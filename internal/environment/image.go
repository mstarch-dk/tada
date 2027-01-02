package environment

import (
	"archive/tar"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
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

// While a build moves a tag to a new image, no image has it for a moment: up to
// 61 ms in a trial. Who finds none looks again for this long.
const (
	tagMoves  = 2 * time.Second
	lookAgain = 50 * time.Millisecond
)

// Latest returns the newest snapshot that was the tip of the default branch
// when it was built. Removing the image withdraws a snapshot.
func (i Images) Latest(ctx context.Context, name string) (Snapshot, error) {
	var tagged []string
	err := settle(ctx, func() (settled bool, err error) {
		tagged, settled, err = i.tagged(ctx, name)
		return settled, err
	})
	if err != nil {
		return Snapshot{}, err
	}
	var newest string
	var built time.Time
	for _, image := range tagged {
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

// Missing returns the images of the services of a snapshot that are not in this
// Docker under the checksum of the environment. Nothing fetches one when a sandbox
// is made: docker-proxy refuses it, and the sandbox server has no internet.
func (i Images) Missing(ctx context.Context, services []Service) (missing []Service, err error) {
	for _, service := range services {
		_, err := i.docker(ctx, nil, "image", "inspect", "--format", "{{.Id}}", service.Image)
		if err != nil && strings.Contains(err.Error(), "No such image") {
			missing = append(missing, service)
		} else if err != nil {
			return nil, err
		}
	}
	return missing, nil
}

// tagged returns the images with the label of the latest snapshots that have a
// tag. They are not settled when one without a tag is newer than all of them: a
// build may be moving its tag. That one is never the answer, because it can also
// be what a withdrawn snapshot had replaced.
func (i Images) tagged(ctx context.Context, name string) (images []string, settled bool, err error) {
	out, err := i.docker(ctx, nil, "image", "ls", "--all", "--no-trunc", "--filter", "label="+LabelLatest+"="+name,
		"--format", "{{.ID}} {{.Repository}} {{.CreatedAt}}")
	if err != nil {
		return nil, false, err
	}
	var with, without time.Time
	for line := range strings.Lines(out) {
		image, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		repository, created, _ := strings.Cut(rest, " ")
		at, err := time.Parse("2006-01-02 15:04:05 -0700 MST", created)
		if err != nil {
			return nil, false, err
		}
		newest := &with
		if repository == "<none>" {
			newest = &without
		} else {
			images = append(images, image)
		}
		if at.After(*newest) {
			*newest = at
		}
	}
	return images, !without.After(with), nil
}

// settle looks until the images are settled, or no build can be moving a tag any more.
func settle(ctx context.Context, look func() (settled bool, err error)) error {
	for end := time.Now().Add(tagMoves); ; {
		settled, err := look()
		if err != nil || settled || time.Now().After(end) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(lookAgain):
		}
	}
}

// At returns the snapshot of one commit that was built last. Only evaluations
// and other measurements want one that is not the latest.
func (i Images) At(ctx context.Context, name, commit string) (Snapshot, error) {
	if len(commit) < 12 {
		return Snapshot{}, fmt.Errorf("commit %q: want the full hash", commit)
	}
	var image string
	err := settle(ctx, func() (found bool, err error) {
		image, err = i.docker(ctx, nil, "image", "ls", "--no-trunc", "--quiet", snapshotTag(name, commit))
		return image != "", err
	})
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

// toolchain implements Store.
func (i Images) toolchain(ctx context.Context, spec Specification) (string, error) {
	return i.BuildToolchain(ctx, spec)
}

// BuildToolchain builds the image with the toolchains and the system libraries
// of a specification, and returns its name. This is the only moment at which
// they are installed.
func (i Images) BuildToolchain(ctx context.Context, spec Specification) (string, error) {
	tag, dockerfile, err := ToolchainTag(spec)
	if err != nil {
		return "", err
	}
	name := "tada-toolchain:" + tag
	_, err = i.docker(ctx, strings.NewReader(dockerfile), "build", "--quiet", "--provenance=false", "--tag", name, "-")
	return name, err
}

// agent is the image of the agent that each snapshot gets, or empty.
func (i Images) agent() string { return i.Agent }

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
