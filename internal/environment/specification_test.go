package environment

import (
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"tada/definitions/products"
)

// Every specification must be valid, and have a report.
func TestSpecifications(t *testing.T) {
	require.Subset(t, Names(), []string{"market-radar", "go-stockroom", "node-invoicing", "go-postgres-ledger", "dotnet-node-bookings"})
	for _, name := range Names() {
		spec, err := Load(name)
		require.NoError(t, err)
		if strings.HasPrefix(spec.Repository, githubPrefix) {
			require.NotEmpty(t, spec.RequiredChecks, "%s: compare the required checks on GitHub with the commands", name)
		}
		require.FileExists(t, "../../docs/readiness/"+name+".md")
	}
	fixtures, err := os.ReadDir("../../dev/fixtures")
	require.NoError(t, err)
	for _, fixture := range fixtures {
		if _, err := os.Stat("../../dev/fixtures/" + fixture.Name() + "/repo"); err == nil {
			require.Contains(t, Names(), fixture.Name())
		}
	}
	_, err = Load("../../go")
	require.ErrorContains(t, err, "no environment with the name")
}

const valid = `
repository: https://example.com/x
host: example.com
toolchains: {go: "1.27"}
libraries: [libfontconfig1]
date: 2026-12-18
install: [a]
keep: [web/node_modules]
build: [b]
lint: [c]
tests: [{run: d >$RESULTS, results: go}]
test_files: [/tests]
services: [{name: db, image: "postgres:18@sha256:8b91ad9fee480dd9c050dd82285299bd6922db2a7cf19afb00fdb936ec561ce5", port: 5432, user: 70, limits: {cpu: 1, memory_mb: 64, processes: 10}}]
limits: {cpu: 1, memory_mb: 64, processes: 10, disk_mb: 10}
rounds: 1
timeout_minutes: 1
`

func TestRefusedSpecifications(t *testing.T) {
	_, err := parse("x", []byte(valid))
	require.NoError(t, err)
	for name, change := range map[string][2]string{
		"unknown field":          {"rounds: 1", "rounds: 1\nsecrets: [x]"},
		"plain address":          {"https://", "http://"},
		"no toolchain":           {`toolchains: {go: "1.27"}`, ""},
		"unknown toolchain":      {"{go:", "{cobol:"},
		"version not reviewed":   {`"1.27"`, `"1.26"`},
		"exact version":          {`"1.27"`, `"1.27.5"`},
		"version with a path":    {`"1.27"`, `"1.27/../node-22"`},
		"library with version":   {"libfontconfig1", "libfontconfig1=1.0"},
		"library to remove":      {"libfontconfig1", "git-"},
		"option as library":      {"libfontconfig1", "--allow-unauthenticated"},
		"command as library":     {"[libfontconfig1]", `['x"; id; "']`},
		"library twice":          {"[libfontconfig1]", "[libfontconfig1, libfontconfig1]"},
		"no date":                {"date: 2026-12-18", ""},
		"wrong date":             {"2026-12-18", "18-12-2026"},
		"no lint":                {"lint: [c]", ""},
		"no test files":          {"test_files: [/tests]", ""},
		"outside the checkout":   {"web/node_modules", "../home"},
		"option as directory":    {"web/node_modules", "/etc"},
		"no results":             {"d >$RESULTS", "d"},
		"unknown results":        {"results: go", "results: tap"},
		"service without digest": {"@sha256:8b91ad9fee480dd9c050dd82285299bd6922db2a7cf19afb00fdb936ec561ce5", ""},
		"service as root":        {"user: 70", "user: 0"},
		"no limit on disk":       {", disk_mb: 10", ""},
		"no rounds":              {"rounds: 1", ""},
		"check without text":     {"rounds: 1", "rounds: 1\nrequired_checks: {ci: ['']}"},
		"finding without commit": {"rounds: 1", "rounds: 1\nharmless: [{rule: a, file: b, line: 1, commit: abc, why: c}]"},
		"no timeout":             {"timeout_minutes: 1", ""},
	} {
		t.Run(name, func(t *testing.T) {
			require.Contains(t, valid, change[0])
			_, err := parse("x", []byte(replaceOnce(valid, change)))
			require.Error(t, err)
		})
	}
}

// Of a product, tada sets the required checks from definitions/products, and the
// environment says of each what tada does not do.
func TestChecksOfProducts(t *testing.T) {
	files, err := products.Files.ReadDir(".")
	require.NoError(t, err)
	for _, file := range files {
		content, err := products.Files.ReadFile(file.Name())
		require.NoError(t, err)
		var product struct {
			Repository string
			Checks     []string
		}
		require.NoError(t, yaml.Unmarshal(content, &product))
		spec, ok, err := Of("github", product.Repository)
		require.NoError(t, err)
		require.True(t, ok, file.Name())
		require.ElementsMatch(t, product.Checks, slices.Collect(maps.Keys(spec.RequiredChecks)), file.Name())
	}
	spec, ok, err := Of("github", "acme/go-stockroom")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "go-stockroom", spec.Name)
	for _, other := range [][2]string{{"github", "somebody/go-stockroom"}, {"git.example", "acme/go-stockroom"}, {"git.example", "mstarch-dk/market-radar"}, {"", ""}} {
		_, ok, err = Of(other[0], other[1])
		require.NoError(t, err)
		require.False(t, ok, other)
	}
}

func TestHostOfAProduct(t *testing.T) {
	for _, test := range []struct{ repository, host, on, name string }{
		{"https://github.com/acme/one", "", "github", "acme/one"},
		{"https://github.com/acme/one", "github", "github", "acme/one"},
		{"https://git.example/acme/one", "git.example", "git.example", "acme/one"},
		{"https://git.example/group/team/one.git", "git.example", "git.example", "group/team/one"},
		{"fixture:one", "", "", ""},
	} {
		on, name := Specification{Repository: test.repository, Host: test.host}.product()
		require.Equal(t, []string{test.on, test.name}, []string{on, name}, test.repository)
	}
	good, err := Load("sharpquill")
	require.NoError(t, err)
	for _, wrong := range [][2]string{{"https://git.example/acme/one", ""}, {"https://git.example/acme/one", "github"}, {"https://github.com/acme/one", "git.example"}, {"fixture:one", "git.example"}} {
		good.Repository, good.Host = wrong[0], wrong[1]
		require.ErrorContains(t, good.check(), "is not on the host", wrong)
	}
	good.Repository, good.Host = "https://git.example/acme/one", "git.example"
	require.NoError(t, good.check())
}

func TestClock(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	for date, want := range map[string]string{"2026-12-18": "-172800", "commit": "-86400", "real": ""} {
		clock, err := Snapshot{Specification: Specification{Date: date}, Day: "2026-12-19"}.Clock(now)
		require.NoError(t, err)
		require.Equal(t, want, clock["FAKETIME"])
	}
}

// Without the right to pull, nothing may wait for a mirror that is not there.
func TestSandbox(t *testing.T) {
	spec, err := Load("go-postgres-ledger")
	require.NoError(t, err)
	snapshot := Snapshot{Specification: spec, Image: "sha256:x"}
	with, without := snapshot.Sandbox(time.Hour, true), snapshot.Sandbox(time.Hour, false)
	require.True(t, with.PullPackages)
	require.Equal(t, "http://package-mirror:8080/go", with.Env["GOPROXY"])
	require.False(t, without.PullPackages)
	require.Equal(t, "off", without.Env["GOPROXY"])
	require.Equal(t, "postgres", without.Sidecars[0].Name)
	require.Empty(t, without.Services)
}
