package clean

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// imageAge is how long an image of tada stays after it was last built.
	imageAge = 3 * 24 * time.Hour
	// nodeImages is what the images in one node of kind may take.
	nodeImages = 10 * GB
)

// commitImage is what deploy/pilot/pilot calls the images of an update.
var commitImage = regexp.MustCompile(`^tada(-worker|-migrations)?:[0-9a-f]{12}$`)

func (m *Machine) docker(ctx context.Context, args ...string) (string, error) {
	return m.run(ctx, "docker", args...)
}

// trimDocker lets Docker delete the least recently used parts of its build
// cache. It keeps what a running build uses.
func (m *Machine) trimDocker(ctx context.Context, limit uint64) (string, error) {
	before, err := m.buildCache(ctx)
	if err != nil {
		return "", err
	}
	if m.Dry {
		return fmt.Sprintf("%s, would keep at most %s", before, human(limit)), nil
	}
	if _, err := m.docker(ctx, "buildx", "prune", "--builder", "default", "--force", "--max-used-space", strconv.FormatUint(limit, 10)); err != nil {
		return before, err
	}
	after, err := m.buildCache(ctx)
	return fmt.Sprintf("%s -> %s, limit %s", before, after, human(limit)), err
}

func (m *Machine) buildCache(ctx context.Context) (string, error) {
	out, err := m.docker(ctx, "system", "df", "--format", "{{.Type}}|{{.Size}}")
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(out) {
		if size, found := strings.CutPrefix(strings.TrimSpace(line), "Build Cache|"); found {
			return size, nil
		}
	}
	return "", errors.New("docker system df does not name the build cache")
}

// oldImages deletes the images that updates of the pilot left on this machine.
// The servers have copies of their own.
func (m *Machine) oldImages(ctx context.Context) (string, error) {
	out, err := m.docker(ctx, "image", "ls", "--format", "{{.Repository}}:{{.Tag}}")
	if err != nil {
		return "", err
	}
	ours := slices.DeleteFunc(strings.Fields(out), func(name string) bool { return !commitImage.MatchString(name) })
	if len(ours) == 0 {
		return "none", nil
	}
	inUse, err := m.usedImages(ctx)
	if err != nil {
		return "", err
	}
	// Not the age of the image: a build from the cache keeps the old date.
	out, err = m.docker(ctx, append([]string{"image", "inspect", "--format", "{{.Id}}|{{json .Metadata.LastTagTime}}|{{json .RepoTags}}"}, ours...)...)
	if err != nil {
		return "", err
	}
	old := map[string]bool{}
	for line := range strings.Lines(out) {
		part := strings.SplitN(strings.TrimSpace(line), "|", 3)
		var tagged time.Time
		var names []string
		if len(part) != 3 || json.Unmarshal([]byte(part[1]), &tagged) != nil || json.Unmarshal([]byte(part[2]), &names) != nil {
			return "", fmt.Errorf("unexpected answer of docker image inspect: %q", line)
		}
		if inUse[part[0]] || tagged.IsZero() || m.now().Sub(tagged) < imageAge {
			continue
		}
		for _, name := range names {
			if commitImage.MatchString(name) {
				old[name] = true
			}
		}
	}
	if m.Dry {
		return fmt.Sprintf("would delete %d of %d", len(old), len(ours)), nil
	}
	var problems []error
	deleted := 0
	for name := range old {
		if _, err := m.docker(ctx, "image", "rm", name); err != nil {
			problems = append(problems, err)
			continue
		}
		deleted++
	}
	return fmt.Sprintf("deleted %d of %d", deleted, len(ours)), errors.Join(problems...)
}

// usedImages are the IDs of the images of all containers, also stopped ones.
func (m *Machine) usedImages(ctx context.Context) (map[string]bool, error) {
	var err error
	for range 3 { // a container can end between the two calls
		var ids, out string
		if ids, err = m.docker(ctx, "ps", "--all", "--quiet"); err != nil {
			return nil, err
		}
		used := map[string]bool{}
		if ids == "" {
			return used, nil
		}
		if out, err = m.docker(ctx, append([]string{"inspect", "--type", "container", "--format", "{{.Image}}"}, strings.Fields(ids)...)...); err != nil {
			continue
		}
		for _, id := range strings.Fields(out) {
			used[id] = true
		}
		return used, nil
	}
	return nil, err
}

// kindImages deletes the images that no container in the cluster uses. The
// kubelet would do it only when 85 % of the virtual disk is full.
func (m *Machine) kindImages(ctx context.Context) (string, error) {
	out, err := m.docker(ctx, "ps", "--filter", "label=io.x-k8s.kind.cluster=tada", "--format", "{{.Names}}")
	if err != nil {
		return "", err
	}
	nodes := strings.Fields(out)
	if len(nodes) == 0 {
		return "the cluster does not run", nil
	}
	if !m.Dry {
		unlock, taken, err := m.lock("kind", false)
		if err != nil {
			return "", err
		}
		if !taken {
			return "skipped, the cluster is in use", nil
		}
		defer unlock()
	}
	var said []string
	var problems []error
	for _, node := range nodes {
		before, err := m.nodeImages(ctx, node)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		switch {
		case before <= nodeImages:
			said = append(said, fmt.Sprintf("%s %s", node, human(before)))
			continue
		case m.Dry:
			said = append(said, fmt.Sprintf("%s %s, would delete the unused ones", node, human(before)))
			continue
		}
		if _, err := m.docker(ctx, "exec", node, "crictl", "rmi", "--prune"); err != nil {
			problems = append(problems, err)
		}
		// containerd frees the space a little later, so this can still be high.
		after, err := m.nodeImages(ctx, node)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		said = append(said, fmt.Sprintf("%s %s -> %s", node, human(before), human(after)))
	}
	return strings.Join(said, ", "), errors.Join(problems...)
}

func (m *Machine) nodeImages(ctx context.Context, node string) (uint64, error) {
	out, err := m.docker(ctx, "exec", node, "crictl", "imagefsinfo", "--output", "json")
	if err != nil {
		return 0, err
	}
	var info struct {
		Status struct {
			ImageFilesystems []struct {
				UsedBytes struct {
					Value uint64 `json:"value,string"`
				} `json:"usedBytes"`
			} `json:"imageFilesystems"`
		} `json:"status"`
	}
	if err := json.Unmarshal([]byte(out), &info); err != nil {
		return 0, fmt.Errorf("crictl imagefsinfo in %s: %w", node, err)
	}
	var total uint64
	for _, one := range info.Status.ImageFilesystems {
		total += one.UsedBytes.Value
	}
	return total, nil
}
