package environment

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/images"
)

func TestDockerfile(t *testing.T) {
	spec := Specification{Toolchains: map[string]string{"node": "26", "go": "1.27"}, Libraries: []string{"libfontconfig1", "gcc"}}
	tag, text, err := ToolchainTag(spec)
	require.NoError(t, err)
	require.Regexp(t, `^go-1\.27_node-26_[0-9a-f]{12}$`, tag)
	require.Equal(t, 1, strings.Count(text, "\nFROM "), "one image, from the base")
	require.Contains(t, text, `ARG PACKAGES="g++ gcc libatomic1 libc6-dev libfontconfig1 media-types netbase pkgconf"`, "of the parts and the repository, each one once")
	require.Less(t, strings.Index(text, "--from=golang:"), strings.Index(text, "--from=node:26"))
	require.True(t, strings.HasSuffix(text, "\nUSER 10001:10001\n"), "root only while it is built")

	// The tag covers all of it.
	tags := map[string]bool{tag: true}
	for _, change := range []func(*Specification){
		func(s *Specification) { s.Toolchains = map[string]string{"node": "22", "go": "1.27"} },
		func(s *Specification) { s.Toolchains = map[string]string{"go": "1.27"} },
		func(s *Specification) { s.Libraries = nil },
	} {
		other := spec
		change(&other)
		tag, _, err := ToolchainTag(other)
		require.NoError(t, err)
		require.False(t, tags[tag], tag)
		tags[tag] = true
	}
	spec.Libraries = []string{"gcc", "libfontconfig1"}
	same, _, err := ToolchainTag(spec)
	require.NoError(t, err)
	require.Equal(t, tag, same, "the order of the libraries does not matter")
}

// Every part has the version in its name, pins what it copies, and names its
// packages as a specification must. After an update to another version, such as
// from 1.27 to 1.28, the file needs another name, or stays next to a new one.
func TestToolchains(t *testing.T) {
	require.NotEmpty(t, Toolchains())
	for _, name := range Toolchains() {
		content, err := images.Files.ReadFile(parts + name + ".Dockerfile")
		require.NoError(t, err)
		part, version, _ := strings.Cut(name, "-")
		require.Regexp(t, `(?m)^(COPY --from=\S+:|RUN .* install )`+regexp.QuoteMeta(version)+`\.[0-9]`, string(content), name)
		require.NotRegexp(t, `(?m)^\s*(FROM|USER|ADD) `, string(content), "%s: a part only adds to the base", name)
		for _, image := range regexp.MustCompile(`--from=(\S+)`).FindAllStringSubmatch(string(content), -1) {
			require.Regexp(t, digestPattern, image[1], name)
		}
		if line := needs.FindSubmatch(content); line != nil {
			for one := range strings.FieldsSeq(string(line[1])) {
				require.Regexp(t, packagePattern, one, name)
			}
		}
		require.NoError(t, Specification{Toolchains: map[string]string{part: version}}.checkToolchains())
	}
}

// A snapshot of before, or with a version that tada has no longer, still opens:
// a repeat of a run needs it.
func TestOldSnapshots(t *testing.T) {
	spec, err := Load("go-stockroom")
	require.NoError(t, err)
	spec.Toolchains = map[string]string{"go": "1.2"}
	require.Error(t, spec.checkToolchains())
	require.NoError(t, spec.check())
	spec.Toolchains = nil
	require.NoError(t, spec.check())
}
