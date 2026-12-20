package main

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var now = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

func TestNewer(t *testing.T) {
	for _, test := range []struct {
		inUse     string
		published []string
		want      []string
	}{
		{"1.9.0", []string{"1.10.0", "1.9.1", "1.8.9", "1.9.0", "latest", "1.11", "1.12.0-rc.1"}, []string{"1.10.0", "1.9.1"}},
		{"15.0.14-rootless", []string{"15.0.15", "15.0.15-rootless", "17.0.4-rootless"}, []string{"17.0.4-rootless", "15.0.15-rootless"}},
		{"RELEASE.2026-08-04T00-00-00Z", []string{"RELEASE.2026-12-01T10-00-00Z"}, []string{"RELEASE.2026-12-01T10-00-00Z"}},
		{"nonroot", []string{"nonroot", "debug"}, nil},
	} {
		assert.Equal(t, test.want, newer(test.inUse, test.published), test.inUse)
	}
}

func TestIsMajor(t *testing.T) {
	for _, test := range []struct {
		from, to string
		want     bool
	}{
		{"1.9.0", "1.10.0", false},
		{"v1.9.0", "v2.0.0", true},
		{"1.0.0-pg18-trixie", "1.0.1-pg18-trixie", false},
		{"1.0.0-pg18-trixie", "1.0.0-pg19-trixie", true},
		{"RELEASE.2026-08-04T00-00-00Z", "RELEASE.2027-01-04T00-00-00Z", false},
	} {
		assert.Equal(t, test.want, isMajor(test.from, test.to), "%s to %s", test.from, test.to)
	}
}

// TestPropose: a new major version must not hide a small update, and a release
// that is too young is passed over for an older one.
func TestPropose(t *testing.T) {
	ages := map[string]int{"v2.0.0": 30, "v1.3.0": 2, "v1.2.0": 8, "v1.1.0": 40}
	proposals, err := propose(context.Background(), dependency{
		kind: kindModule, version: "v1.1.0",
		versions: func(context.Context) ([]string, error) { return []string{"v1.1.0", "v1.2.0", "v1.3.0", "v2.0.0"}, nil },
		published: func(_ context.Context, version string) (time.Time, error) {
			return now.AddDate(0, 0, -ages[version]), nil
		},
	}, now)
	require.NoError(t, err)
	require.Len(t, proposals, 2)
	assert.Equal(t, proposal{"v2.0.0", now.AddDate(0, 0, -30), major}, proposals[0])
	assert.Equal(t, proposal{"v1.2.0", now.AddDate(0, 0, -8), small}, proposals[1])
}

func TestDue(t *testing.T) {
	assert.NoError(t, due("2026-12-20\n", now))
	assert.NoError(t, due("2026-12-07\n", now))
	assert.ErrorContains(t, due("2026-12-05\n", now), "make supply-chain")
	assert.Error(t, due("", now))
}

func TestActOn(t *testing.T) {
	fixed := finding{severity: "High", fix: "2"}
	critical := finding{severity: "Critical", fix: "2"}
	unfixed := finding{severity: "Critical"}
	exploited := finding{severity: "Low", known: true}
	for _, test := range []struct {
		role string
		f    finding
		want bool
	}{
		{roleOwn, fixed, true}, {roleOwn, unfixed, false}, {roleOwn, exploited, true},
		{rolePlatform, fixed, false}, {rolePlatform, critical, true}, {rolePlatform, unfixed, false}, {rolePlatform, exploited, true},
		{roleSandbox, critical, false}, {roleSandbox, exploited, true},
	} {
		assert.Equal(t, test.want, actOn(test.role, test.f), "%s: %s", test.role, test.f)
	}
}

func TestParseGrype(t *testing.T) {
	const match = `{"vulnerability": {"id": "GO-1", "severity": "Critical", "fix": {"state": "fixed", "versions": ["1.2"]}},
		"relatedVulnerabilities": [{"id": "CVE-1", "knownExploited": [{"cve": "CVE-1"}]}], "artifact": {"name": "a", "version": "1.1"}}`
	findings, err := parseGrype(`{"matches": [` + match + `,` + match + `]}`)
	require.NoError(t, err)
	assert.Equal(t, []finding{{"GO-1", []string{"CVE-1"}, "Critical", "a", "1.1", "1.2", true}}, findings)

	_, err = parseGrype(`{}`)
	assert.Error(t, err, "a report of another form must not look like a clean image")
}

func TestParseAccepted(t *testing.T) {
	list, err := parseAccepted("# comment\n\nCVE-1 dex 2027-01-31 # waits for a release\nCVE-2 dex 2026-12-20 # today\nCVE-3 dex 2026-12-19 # over\n", now)
	require.NoError(t, err)
	assert.Equal(t, []acceptance{{"CVE-1", "dex"}, {"CVE-2", "dex"}}, list, "an acceptance ends after its date")

	for _, bad := range []string{"CVE-1 dex 2027-01-31", "CVE-1 dex # reason", "CVE-1 dex soon # reason", "CVE-1 dex 2027-12-31 # too long"} {
		_, err := parseAccepted(bad, now)
		assert.Error(t, err, bad)
	}
}
