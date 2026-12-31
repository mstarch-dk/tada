package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	root   = "../.."
	digest = "@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

// TestImagesArePinned is the check on the repository itself (threat T16).
func TestImagesArePinned(t *testing.T) {
	refs, err := references(root)
	require.NoError(t, err)

	// Without these, a mistake in the search would look like success.
	files := map[string]bool{}
	for _, ref := range refs {
		files[ref.file] = true
	}
	for _, file := range []string{
		"deploy/Dockerfile", "deploy/helm/tada-deps/charts/postgres/values.yaml", pilotList,
		"dev/baseline/images/proxy.Dockerfile", "dev/compose/compose.yaml", "dev/kind/cluster.yaml", "dev/kind/up.sh", "dev/live/kind.Dockerfile",
	} {
		assert.True(t, files[file], "no image found in %s", file)
	}
	for _, problem := range problems(refs) {
		t.Error(problem)
	}
}

// TestPilotListHasTheCharts finds an image that a chart or the pilot installs
// on a server, but that nobody scans.
func TestPilotListHasTheCharts(t *testing.T) {
	list, err := os.ReadFile(filepath.Join(root, pilotList))
	require.NoError(t, err)
	refs, err := references(root)
	require.NoError(t, err)
	for _, ref := range refs {
		if strings.HasPrefix(ref.file, "deploy/helm/") || ref.file == "deploy/pilot/platform/compose.yaml" {
			assert.Contains(t, string(list), ref.image, "%s:%d is missing from %s", ref.file, ref.line, pilotList)
		}
	}
}

func TestFindsUnpinnedImages(t *testing.T) {
	const template = "deploy/helm/x/templates/a.yaml"
	for name, test := range map[string]struct {
		file, content string
		want          []string // found and not pinned
	}{
		"tag":            {"a/compose.yaml", "services: {db: {image: postgres:18}}", []string{"postgres:18"}},
		"own name":       {"a/compose.yaml", "services: {db: {image: \"${DB_IMAGE:?}\"}}", []string{"${DB_IMAGE:?}"}},
		"own, optional":  {"a/compose.yaml", "services: {db: {image: \"${TADA_IMAGE:-x}\"}}", []string{"${TADA_IMAGE:-x}"}},
		"own, by digest": {"a/compose.yaml", "services: {db: {image: \"${TADA_IMAGE:?}\"}}", nil},
		"no tag":         {"a/compose.yaml", "image: postgres", []string{"postgres"}},
		"digest, no tag": {"a/compose.yaml", "image: postgres" + digest, []string{"postgres" + digest}},
		"short digest":   {"a/compose.yaml", "image: postgres:18@sha256:abc", []string{"postgres:18@sha256:abc"}},
		"variable":       {"a/compose.yaml", "image: ${DB:-postgres:18}", []string{"${DB:-postgres:18}"}},
		"pinned":         {"a/compose.yaml", "image: localhost:5001/a/postgres:18" + digest, nil},
		"anchor":         {"a/compose.yaml", "a: {image: &x node:1}\nb: {image: *x}", []string{"node:1"}},
		"second document": {
			"a/kind.yaml", "a: 1\n---\nspec: [{image: alpine:3}]", []string{"alpine:3"},
		},
		"chart value":       {"deploy/helm/x/values.yaml", "uiImage: ui:1", []string{"ui:1"}},
		"set at install":    {"deploy/helm/x/values.yaml", `image: ""`, nil},
		"template":          {template, "          image: busybox:1 # x", []string{"busybox:1"}},
		"template, flow":    {template, "  - {name: a, image: busybox:1}", []string{"busybox:1"}},
		"template, value":   {template, "  image: {{ .Values.uiImage }}", nil},
		"template, default": {template, `  image: {{ default "a:1" .Values.x }}`, []string{`{{ default "a:1" .Values.x }}`}},
		"template, policy":  {template, "  imagePullPolicy: Always", nil},
		"dockerfile":        {"Dockerfile", "from --platform=linux/amd64 golang:1 as Build\nFROM scratch\nCOPY --from=build /a /a", []string{"golang:1"}},
		"argument":          {"a.Dockerfile", "ARG V=1\nFROM golang:$V", []string{"golang:$V"}},
		"copy":              {"a.Dockerfile", "FROM a:1" + digest + "\nCOPY --from=b:1 /x /x\nCOPY --from=0 /y /y", []string{"b:1"}},
		"mount":             {"a.Dockerfile", "FROM scratch\nRUN --mount=type=bind,from=b:1,target=/b true", []string{"b:1"}},
		"syntax":            {"a.Dockerfile", "# syntax=docker/dockerfile:1\nFROM scratch", []string{"docker/dockerfile:1"}},
		"script":            {"a.sh", "REGISTRY_IMAGE=registry:3\n  node_image=node:22\nimage=$1", []string{"registry:3", "node:22"}},
	} {
		t.Run(name, func(t *testing.T) {
			refs, err := inFile(test.file, test.content)
			require.NoError(t, err)
			var got []string
			for _, ref := range refs {
				if _, _, _, ok := split(ref.image); !ok {
					got = append(got, ref.image)
				}
			}
			assert.Equal(t, test.want, got)
		})
	}
}

func TestProblems(t *testing.T) {
	other := strings.Replace(digest, "0", "f", 1)
	assert.Empty(t, problems([]reference{{"a", 1, "x:1" + digest}, {"b", 2, "x:1" + digest}}))
	assert.Len(t, problems([]reference{{"a", 1, "x:1"}}), 1)
	assert.Len(t, problems([]reference{{"a", 1, "x:1" + digest}, {"b", 2, "x:1" + other}}), 1, "two digests of one image")
	assert.Len(t, problems([]reference{{"a", 1, "x:1.2" + digest}, {"b", 2, "x:1.3" + digest}}), 1, "two versions of one image")
	assert.Empty(t, problems([]reference{{"a", 1, "x:1.2" + digest}, {"b", 2, "x:1.2-alpine" + other}}), "two variants of one image")
	assert.Empty(t, problems([]reference{{"a", 1, "node:22.1.0-slim" + digest}, {"b", 2, "node:26.1.0-slim" + other}}), "two that stand side by side")
	assert.Len(t, problems([]reference{{"a", 1, "node:22.1.0-slim" + digest}, {"b", 2, "node:22.2.0-slim" + other}}), 1, "two versions of the same line")
	assert.Len(t, problems([]reference{
		{"a", 1, "temporalio/server:1.2.3" + digest}, {"b", 2, "temporalio/admin-tools:1.2.4" + digest},
	}), 1, "versions that do not fit together")
}
