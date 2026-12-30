package environment

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"tada/images"
)

const (
	parts = "toolchains/" // in images
	base  = "base"        // the part that every image begins with
)

var (
	// versionPattern is that of a part, such as 26 or 1.27.
	versionPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)
	// packagePattern is that of a package of Debian. apt would read a name with a
	// dash at the end as "remove", and one with = or / as a version of its own.
	packagePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]*[a-z0-9+]$`)
	// needs is the line in a part with the packages of Debian that it needs.
	needs = regexp.MustCompile(`(?m)^# packages: (.+)$`)
)

const noPackages = `ARG PACKAGES=""`

// Toolchains returns the reviewed parts, as name and version: go-1.27.
func Toolchains() []string {
	files, err := fs.Glob(images.Files, parts+"*.Dockerfile")
	if err != nil {
		panic(err) // the pattern is constant
	}
	var names []string
	for _, file := range files {
		if name := strings.TrimSuffix(path.Base(file), ".Dockerfile"); name != base {
			names = append(names, name)
		}
	}
	return names
}

// checkToolchains says whether tada has reviewed what a specification names. It
// is no part of check: a snapshot stays usable when its version is no longer
// here, because a repeat of a run needs it.
func (s Specification) checkToolchains() error {
	if len(s.Toolchains) == 0 {
		return errors.New("toolchains is required")
	}
	for name, version := range s.Toolchains {
		if !versionPattern.MatchString(version) || !slices.Contains(Toolchains(), name+"-"+version) {
			return fmt.Errorf("toolchain %s %q: tada has not reviewed it; there are: %s", name, version, strings.Join(Toolchains(), ", "))
		}
	}
	for i, library := range s.Libraries {
		if !packagePattern.MatchString(library) || slices.Contains(s.Libraries[:i], library) {
			return fmt.Errorf("library %q: want the name of a package of Debian, once and without a version", library)
		}
	}
	return nil
}

// dockerfile puts the image of a specification together: the base, with all
// packages of Debian, and the parts in the order of their names. The same
// toolchains and libraries always give the same text. It is tada's own, needs
// no context, and downloads only what it names with a version or a digest.
func (s Specification) dockerfile() (string, error) {
	if err := s.checkToolchains(); err != nil {
		return "", err
	}
	packages := slices.Clone(s.Libraries)
	var text strings.Builder
	for _, name := range slices.Sorted(maps.Keys(s.Toolchains)) {
		part, err := images.Files.ReadFile(parts + name + "-" + s.Toolchains[name] + ".Dockerfile")
		if err != nil {
			return "", err
		}
		if line := needs.FindSubmatch(part); line != nil {
			packages = append(packages, strings.Fields(string(line[1]))...)
		}
		text.Write(part)
	}
	slices.Sort(packages)
	begin, err := images.Files.ReadFile(parts + base + ".Dockerfile")
	if err != nil {
		return "", err
	}
	before, after, ok := strings.Cut(string(begin), noPackages)
	if !ok {
		return "", fmt.Errorf("the base of the toolchains has no line %s", noPackages)
	}
	return before + `ARG PACKAGES="` + strings.Join(slices.Compact(packages), " ") + `"` + after +
		text.String() + fmt.Sprintf("USER %d:%d\n", user, user), nil
}

// ToolchainTag is the tag of the image with the toolchains and libraries of a
// specification, which changes with everything in it, and its Dockerfile. A
// registry has the image under this tag in the repository tada-toolchain, so
// that a cluster finds it.
func ToolchainTag(spec Specification) (tag, dockerfile string, err error) {
	if dockerfile, err = spec.dockerfile(); err != nil {
		return "", "", err
	}
	for _, name := range slices.Sorted(maps.Keys(spec.Toolchains)) {
		tag += name + "-" + spec.Toolchains[name] + "_"
	}
	hash := sha256.Sum256([]byte(dockerfile))
	return tag + hex.EncodeToString(hash[:6]), dockerfile, nil
}
