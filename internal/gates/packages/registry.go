package packages

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"time"
)

// Info is what is known about one version of a package.
type Info struct {
	// Known is false for a package or version that does not exist, or that is
	// only some hours old.
	Known      bool
	Published  time.Time
	Licences   []string // each of them applies
	Advisories []string // about known vulnerabilities
}

// Registry knows packages.
type Registry interface {
	Find(ctx context.Context, p Package) (Info, error)
}

// Mirror asks deps.dev through the package mirror (ADR-0044). deps.dev has the
// licences and the advisories of OSV for all three systems.
type Mirror struct {
	Address string // host:port
	// Pause before the first repeat. 0: a second.
	Pause time.Duration
}

// What the mirror sends on; see deploy/package-mirror/nginx.conf.
var (
	namePatterns = map[string]*regexp.Regexp{
		Go:   regexp.MustCompile(`^[a-z0-9.-]+(/[A-Za-z0-9_~-][A-Za-z0-9._~-]*)*$`),
		NPM:  regexp.MustCompile(`^(@[A-Za-z0-9._~-]+/)?[A-Za-z0-9_~][A-Za-z0-9._~-]*$`),
		PyPI: regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`),
	}
	versionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._~+!-]{0,199}$`)
)

var mirrorClient = &http.Client{
	Timeout:       90 * time.Second, // more than the mirror waits
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Find implements Registry. An error means that nobody could answer, and says
// nothing about the package.
func (m Mirror) Find(ctx context.Context, p Package) (Info, error) {
	if pattern := namePatterns[p.System]; pattern == nil || len(p.Name) > 300 || !pattern.MatchString(p.Name) || !versionPattern.MatchString(p.Version) {
		return Info{}, nil // no registry has such a name
	}
	address := fmt.Sprintf("http://%s/deps/%s/%s/%s", m.Address, p.System, url.QueryEscape(p.Name), url.QueryEscape(p.Version))
	pause := m.Pause
	if pause == 0 {
		pause = time.Second
	}
	for attempt := 0; ; attempt++ {
		info, again, err := find(ctx, address)
		if err == nil || !again || attempt == 3 {
			return info, err
		}
		select {
		case <-ctx.Done():
			return Info{}, errors.Join(err, ctx.Err())
		case <-time.After(pause << attempt):
		}
	}
}

func find(ctx context.Context, address string) (info Info, again bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return Info{}, false, err
	}
	answer, err := mirrorClient.Do(req)
	if err != nil {
		return Info{}, true, err
	}
	defer func() { _ = answer.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(answer.Body, 4<<20))
	switch {
	case err != nil:
		return Info{}, true, err
	case answer.StatusCode == http.StatusNotFound:
		return Info{}, false, nil
	case answer.StatusCode != http.StatusOK:
		return Info{}, answer.StatusCode == http.StatusTooManyRequests || answer.StatusCode >= 500,
			fmt.Errorf("%s: %s: %.200q", address, answer.Status, body)
	}
	var found struct {
		PublishedAt  time.Time `json:"publishedAt"`
		Licenses     []string  `json:"licenses"`
		AdvisoryKeys []struct {
			ID string `json:"id"`
		} `json:"advisoryKeys"`
	}
	if err := json.Unmarshal(body, &found); err != nil {
		return Info{}, false, fmt.Errorf("%s: %w", address, err)
	}
	info = Info{Known: true, Published: found.PublishedAt, Licences: found.Licenses}
	for _, advisory := range found.AdvisoryKeys {
		info.Advisories = append(info.Advisories, advisory.ID)
	}
	slices.Sort(info.Advisories)
	return info, false, nil
}
