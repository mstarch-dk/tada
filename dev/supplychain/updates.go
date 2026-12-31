package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// minimumAge gives others time to notice a compromised release. An urgent fix
// may be younger: apply that one by hand.
const minimumAge = 7 * 24 * time.Hour

// byHand are images whose version follows from something else.
var byHand = map[string]string{
	"kindest/node": "comes with kind; see dev/kind/cluster.yaml",
}

// dependency is something with a pinned version.
type dependency struct {
	kind, version string
	name          string // of an image: with the digest in use, as name@digest
	// versions lists what is published, in any order.
	versions func(context.Context) ([]string, error)
	// published returns when a version appeared; zero if nobody says.
	published func(ctx context.Context, version string) (time.Time, error)
	// apply writes the new version into the files; nil if a person must do it.
	apply func(ctx context.Context, version string) error
	hint  string // what else to do
	// behind says that the repository has a newer major version next to this one,
	// so another one is no news.
	behind bool
}

// proposal is one update of a dependency.
type proposal struct {
	version string
	date    time.Time
	size    string
}

const (
	small   = "small"
	major   = "MAJOR"   // needs a decision, so it is never written
	renewed = "rebuilt" // the tag got new contents, usually a base image with fixes
)

// updates shows what is newer, and with apply writes the small updates.
func updates(ctx context.Context, now time.Time, apply bool) error {
	list, err := dependencies()
	if err != nil {
		return err
	}
	fmt.Printf("\nUpdates, at least %d days old\n", int(minimumAge.Hours()/24))

	type answer struct {
		proposals []proposal
		err       error
	}
	answers := make([]answer, len(list))
	var wait sync.WaitGroup
	slots := make(chan struct{}, 8)
	for i, d := range list {
		wait.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			proposals, err := propose(ctx, d, now)
			answers[i] = answer{proposals, err}
		})
	}
	wait.Wait()

	var failed error
	found := 0
	for i, d := range list {
		name, _, _ := strings.Cut(d.name, "@")
		if answers[i].err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s: %w", name, answers[i].err))
		}
		for _, p := range answers[i].proposals {
			found++
			state := p.size
			if apply && p.size != major && d.apply != nil {
				if err := d.apply(ctx, p.version); err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
				state = "written"
			}
			fmt.Println(strings.TrimSpace(fmt.Sprintf("%-8s %-7s %s  %s -> %s  %s %s", state, d.kind, name, d.version, p.version, day(p.date), d.hint)))
		}
	}
	if found == 0 && failed == nil {
		fmt.Println("none")
	}
	if found > 0 {
		fmt.Println("Test an update before it is merged: docs/supply-chain.md")
	}
	return failed
}

func day(t time.Time) string {
	if t.IsZero() {
		return "(date unknown)"
	}
	return t.Format("(2006-01-02)")
}

// propose returns the newest small and the newest major update that are old
// enough. Without a small one, it looks whether the image in use was rebuilt.
func propose(ctx context.Context, d dependency, now time.Time) ([]proposal, error) {
	versions, err := d.versions(ctx)
	if err != nil {
		return nil, err
	}
	var found []proposal
	has := map[string]bool{}
	for _, version := range newer(d.version, versions) {
		size := small
		if isMajor(d.version, version) {
			size = major
		}
		if has[size] || size == major && d.behind {
			continue
		}
		date, err := d.published(ctx, version)
		if err != nil {
			return nil, err
		}
		if now.Sub(date) >= minimumAge {
			found = append(found, proposal{version, date, size})
			has[size] = true
		}
	}
	if d.kind == kindImage && !has[small] {
		again, err := rebuilt(ctx, d, now)
		if err != nil {
			return nil, err
		}
		found = append(found, again...)
	}
	return found, nil
}

func rebuilt(ctx context.Context, d dependency, now time.Time) ([]proposal, error) {
	name, inUse, _ := strings.Cut(d.name, "@")
	digest, err := output(ctx, tool("crane"), "digest", name+":"+d.version)
	if err != nil || strings.TrimSpace(digest) == inUse {
		return nil, err
	}
	date, err := d.published(ctx, d.version)
	if err != nil || now.Sub(date) < minimumAge {
		return nil, err
	}
	return []proposal{{d.version, date, renewed}}, nil
}

var number = regexp.MustCompile(`\d+`)

// newer returns the versions above the one in use, newest first. Only versions
// of the same form count, so 1.2.3-alpine is not followed by 1.3.0 or 1.3.0-rc1.
func newer(inUse string, versions []string) []string {
	form := number.ReplaceAllString(inUse, "0")
	var found []string
	for _, version := range versions {
		if number.ReplaceAllString(version, "0") == form && compare(version, inUse) > 0 {
			found = append(found, version)
		}
	}
	slices.SortFunc(found, func(a, b string) int { return compare(b, a) })
	return found
}

// compare compares two versions of the same form.
func compare(a, b string) int { return slices.Compare(numbers(a), numbers(b)) }

func numbers(version string) []int {
	var all []int
	for _, digits := range number.FindAllString(version, -1) {
		n, _ := strconv.Atoi(digits)
		all = append(all, n)
	}
	return all
}

// isMajor says whether an update needs a decision: the first number changes, or
// one behind a dash, such as the Postgres version in 1.0.0-pg18. The year in a
// date is no such number.
func isMajor(from, to string) bool {
	a, b := numbers(from), numbers(to)
	if len(a) == 0 || len(a) != len(b) {
		return true
	}
	if a[0] >= 2000 {
		return false
	}
	version, _, _ := strings.Cut(from, "-")
	suffix := len(numbers(version))
	return a[0] != b[0] || !slices.Equal(a[suffix:], b[suffix:])
}

const (
	kindImage   = "image"
	kindModule  = "module"
	kindPackage = "package"
	kindTool    = "tool"
	kindAction  = "action"
	kindOther   = "other"
)

func dependencies() ([]dependency, error) {
	var list []dependency
	for _, find := range []func() ([]dependency, error){images, downloads, modules, packages, tools, actions, others} {
		found, err := find()
		if err != nil {
			return nil, err
		}
		if len(found) == 0 {
			return nil, errors.New("found no dependencies of one kind; the search in updates.go no longer fits the files")
		}
		list = append(list, found...)
	}
	return list, nil
}

func images() ([]dependency, error) {
	refs, err := references(".")
	if err != nil {
		return nil, err
	}
	if found := problems(refs); len(found) > 0 {
		return nil, errors.New(strings.Join(found, "\n"))
	}
	seen := map[string]bool{}
	var list []dependency
	for _, ref := range refs {
		name, tag, digest, _ := split(ref.image)
		if seen[variant(name, tag)] || byHand[name] != "" {
			continue
		}
		seen[variant(name, tag)] = true
		list = append(list, dependency{
			kind: kindImage, name: name + "@" + digest, version: tag, behind: newerBeside(refs, name, tag),
			versions: func(ctx context.Context) ([]string, error) {
				out, err := output(ctx, tool("crane"), "ls", name)
				return strings.Fields(out), err
			},
			published: func(ctx context.Context, version string) (time.Time, error) {
				out, err := output(ctx, tool("crane"), "config", "--platform", platform, name+":"+version)
				if err != nil {
					return time.Time{}, err
				}
				var config struct {
					Created time.Time `json:"created"`
				}
				err = json.Unmarshal([]byte(out), &config)
				if config.Created.Year() < 2000 { // reproducible builds set a fixed date
					return time.Time{}, err
				}
				return config.Created, err
			},
			apply: func(ctx context.Context, version string) error {
				digest, err := output(ctx, tool("crane"), "digest", name+":"+version)
				if err != nil {
					return err
				}
				return replace(refs, ref.image, name+":"+version+"@"+strings.TrimSpace(digest))
			},
		})
	}
	return list, nil
}

// newerBeside says whether the repository has a newer major version of the same
// variant of an image in sideBySide.
func newerBeside(refs []reference, name, tag string) bool {
	return slices.Contains(sideBySide, name) && slices.ContainsFunc(refs, func(r reference) bool {
		other, otherTag, _, _ := split(r.image)
		return other == name && len(newer(tag, []string{otherTag})) == 1 && isMajor(tag, otherTag)
	})
}

const toolchains = "images/toolchains/*.Dockerfile"

var (
	pnpmPin   = regexp.MustCompile(`pnpm@(\d\S*)`)
	pythonPin = regexp.MustCompile(`uv python install (\d\S*)`)
)

// downloads returns what the toolchains get without an image of its own.
func downloads() ([]dependency, error) {
	files, err := filepath.Glob(toolchains)
	if err != nil {
		return nil, err
	}
	var list []dependency
	seen := map[string]bool{}
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		if pin := pnpmPin.FindStringSubmatch(string(content)); pin != nil && !seen[pin[0]] {
			seen[pin[0]] = true
			d := npmPackage(kindTool, "pnpm", pin[1])
			d.apply = func(_ context.Context, version string) error {
				for _, file := range files {
					if err := substitute(file, pin[0], "pnpm@"+version); err != nil {
						return err
					}
				}
				return nil
			}
			list = append(list, d)
		}
		if pin := pythonPin.FindStringSubmatch(string(content)); pin != nil {
			d := gitHubTag(kindTool, "python/cpython", "v"+pin[1], "in "+file+", when the pinned uv knows it")
			line := "v" + pin[1][:strings.LastIndex(pin[1], ".")+1] // another one is a file of its own
			all := d.versions
			d.versions = func(ctx context.Context) ([]string, error) {
				versions, err := all(ctx)
				return slices.DeleteFunc(versions, func(v string) bool { return !strings.HasPrefix(v, line) }), err
			}
			list = append(list, d)
		}
	}
	return list, nil
}

// replace changes an image in every file that names it.
func replace(refs []reference, from, to string) error {
	for _, ref := range refs {
		if ref.image != from {
			continue
		}
		if err := substitute(ref.file, from, to); err != nil {
			return err
		}
	}
	return nil
}

// substitute replaces a text in a file; the file keeps its permissions.
func substitute(file, from, to string) error {
	content, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return os.WriteFile(file, []byte(strings.ReplaceAll(string(content), from, to)), 0o644)
}

// modules returns the modules that tada's code imports itself. The others
// change with them, or when the scan finds something.
func modules() ([]dependency, error) {
	out, err := output(context.Background(), "go", "list", "-m", "-f", "{{if not (or .Main .Indirect)}}{{.Path}} {{.Version}}{{end}}", "all")
	if err != nil {
		return nil, err
	}
	var list []dependency
	for line := range strings.Lines(out) {
		path, version, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok {
			continue
		}
		d := goModule(kindModule, path, version)
		d.apply = func(ctx context.Context, version string) error {
			_, err := output(ctx, "go", "get", path+"@"+version)
			return err
		}
		if slices.Contains([]string{"google.golang.org/protobuf", "connectrpc.com/connect"}, path) {
			d.hint = "then make generate; tools.mk has the same version"
		}
		list = append(list, d)
	}
	return list, nil
}

// goModule asks the Go module proxy, whose answers the checksum database confirms.
func goModule(kind, path, version string) dependency {
	return dependency{
		kind: kind, name: path, version: version,
		versions: func(ctx context.Context) ([]string, error) {
			out, err := output(ctx, "go", "list", "-m", "-versions", "-f", `{{join .Versions " "}}`, path+"@"+version)
			return strings.Fields(out), err
		},
		published: func(ctx context.Context, version string) (time.Time, error) {
			out, err := output(ctx, "go", "list", "-m", "-f", `{{.Time.Format "2006-01-02T15:04:05Z07:00"}}`, path+"@"+version)
			if err != nil {
				return time.Time{}, err
			}
			return time.Parse(time.RFC3339, strings.TrimSpace(out))
		},
	}
}

// packages returns the npm packages that web/ names itself.
func packages() ([]dependency, error) {
	content, err := os.ReadFile("web/package.json")
	if err != nil {
		return nil, err
	}
	var file struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal(content, &file); err != nil {
		return nil, err
	}
	var list []dependency
	for _, group := range []map[string]string{file.Dependencies, file.DevDependencies} {
		for _, name := range slices.Sorted(maps.Keys(group)) {
			d := npmPackage(kindPackage, name, group[name])
			d.apply = func(ctx context.Context, version string) error {
				_, err := output(ctx, "web/node.sh", "npm", "install", name+"@"+version)
				return err
			}
			list = append(list, d)
		}
	}
	return list, nil
}

// npmPackage asks the npm registry.
func npmPackage(kind, name, version string) dependency {
	times := sync.OnceValues(func() (map[string]time.Time, error) { return npmTimes(name) })
	return dependency{
		kind: kind, name: name, version: version,
		versions: func(context.Context) ([]string, error) {
			all, err := times()
			return slices.Collect(maps.Keys(all)), err
		},
		published: func(_ context.Context, version string) (time.Time, error) {
			all, err := times()
			return all[version], err
		},
	}
}

// npmTimes asks the registry when each version appeared.
func npmTimes(name string) (map[string]time.Time, error) {
	client := http.Client{Timeout: time.Minute}
	resp, err := client.Get("https://registry.npmjs.org/" + url.PathEscape(name))
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the npm registry answered %s", resp.Status)
	}
	var about struct {
		Time     map[string]time.Time `json:"time"`
		Versions map[string]struct{}  `json:"versions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&about); err != nil {
		return nil, err
	}
	// Also has the dates of the package itself, and of versions that were withdrawn.
	maps.DeleteFunc(about.Time, func(version string, _ time.Time) bool { _, there := about.Versions[version]; return !there })
	return about.Time, nil
}

const (
	toolsFile     = "tools.mk"
	pilotVersions = "deploy/pilot/common/versions.env"
)

var toolPackage = regexp.MustCompile(`TOOL_PKG := (\S+?)(?:/cmd/\S+)?@\$\((\w+)_VERSION\)`)

// tools returns the tools that are built with `go install`.
func tools() ([]dependency, error) {
	content, err := os.ReadFile(toolsFile)
	if err != nil {
		return nil, err
	}
	var list []dependency
	for _, m := range toolPackage.FindAllStringSubmatch(string(content), -1) {
		path, variable := m[1], m[2]
		pin := regexp.MustCompile(`(?m)^` + variable + `_VERSION\s*:= (\S+)$`).FindStringSubmatch(string(content))
		if pin == nil {
			return nil, fmt.Errorf("%s: %s_VERSION is missing", toolsFile, variable)
		}
		d := goModule(kindTool, path, pin[1])
		d.apply = func(_ context.Context, version string) error {
			return substitute(toolsFile, pin[0], strings.TrimSuffix(pin[0], pin[1])+version)
		}
		list = append(list, d)
	}
	return list, nil
}

var actionUse = regexp.MustCompile(`uses: ([\w.-]+/[\w.-]+)\S*@[0-9a-f]{40} # (v\S+)`)

func actions() ([]dependency, error) {
	files, err := filepath.Glob(".github/workflows/*.yml")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var list []dependency
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		for _, m := range actionUse.FindAllStringSubmatch(string(content), -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				list = append(list, gitHubTag(kindAction, m[1], m[2], "pin the commit of the tag"))
			}
		}
	}
	return list, nil
}

// others returns what is pinned in a way of its own.
func others() ([]dependency, error) {
	var list []dependency
	for _, o := range []struct{ repository, file, pin, prefix, hint string }{
		{"tilt-dev/tilt", toolsFile, `(?m)^TILT_VERSION\s*:= (\S+)$`, "", "with the checksums in tools.mk"},
		{"cilium/cilium", "dev/kind/up.sh", `(?m)^CILIUM_VERSION=(\S+)$`, "v", "in dev/kind/up.sh"},
		{"moby/moby", pilotVersions, `(?m)^DOCKER_VERSION=(\S+)$`, "docker-v", "docs/runbooks/update-pilot.md"},
		{"google/gvisor", pilotVersions, `(?m)^GVISOR_RELEASE=(\S+)$`, "release-", "docs/runbooks/update-pilot.md"},
	} {
		content, err := os.ReadFile(o.file)
		if err != nil {
			return nil, err
		}
		pin := regexp.MustCompile(o.pin).FindStringSubmatch(string(content))
		if pin == nil {
			return nil, fmt.Errorf("%s: the version of %s is missing", o.file, o.repository)
		}
		list = append(list, gitHubTag(kindOther, o.repository, o.prefix+pin[1], o.hint))
	}
	return list, nil
}

// gitHubTag reads the tags with git, which needs no token. They have no date,
// so a person looks at the release first.
func gitHubTag(kind, repository, version, hint string) dependency {
	return dependency{
		kind: kind, name: repository, version: version, hint: "by hand: " + hint,
		versions: func(ctx context.Context) ([]string, error) {
			cmd := exec.CommandContext(ctx, "git", "ls-remote", "--tags", "--refs", "https://github.com/"+repository)
			cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
			out, err := cmd.Output()
			if err != nil {
				return nil, fmt.Errorf("git ls-remote: %w", err)
			}
			return strings.Fields(strings.ReplaceAll(string(out), "refs/tags/", "")), nil
		},
		published: func(context.Context, string) (time.Time, error) { return time.Time{}, nil },
	}
}
