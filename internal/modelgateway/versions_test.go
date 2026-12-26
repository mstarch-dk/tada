package modelgateway

import (
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func catalog(version string) string {
	return `{"object":"list","data":[{"id":"other/model","hugging_face_id":"x"},{"id":"` + deepseek + `","hugging_face_id":"` + version + `","created":1}]}`
}

func TestVersions(t *testing.T) {
	b := newBench(t)
	list := always(http.StatusOK, catalog("deepseek-ai/V-1"))
	provider := always(http.StatusOK, chatAnswerBody)
	b.answer = func(n int, r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet {
			if r.URL.String() != "https://api.openscale.so/v1/models" || strings.Contains(r.Header.Get("Authorization"), canary) {
				t.Errorf("asked %s with %v", r.URL, r.Header)
			}
			return list(n, r)
		}
		return provider(n, r)
	}
	version := func() string {
		t.Helper()
		b.call(t, ask(deepseek))
		return b.store.last().Version
	}
	if got := version(); got != "" {
		t.Errorf("before the catalog was read: %q", got)
	}
	b.readVersions(t.Context())
	if got := version(); got != "deepseek-ai/V-1" {
		t.Errorf("first version: %q", got)
	}
	list = always(http.StatusOK, catalog("deepseek-ai/V-2"))
	if got := version(); got != "deepseek-ai/V-1" {
		t.Errorf("a call asked the catalog itself: %q", got)
	}
	b.readVersions(t.Context())
	if got := version(); got != "deepseek-ai/V-2" {
		t.Errorf("after a change: %q", got)
	}

	// The last known version stays, and no call fails.
	for name, broken := range map[string]func(int, *http.Request) (*http.Response, error){
		"down":      func(int, *http.Request) (*http.Response, error) { return nil, errors.New("no network") },
		"failure":   always(http.StatusBadGateway, "busy"),
		"not JSON":  always(http.StatusOK, "<html>"),
		"no models": always(http.StatusOK, `{"data":[]}`),
	} {
		list = broken
		b.readVersions(t.Context())
		if got := version(); got != "deepseek-ai/V-2" || b.store.last().Status != "succeeded" {
			t.Errorf("%s: version %q, %+v", name, got, b.store.last())
		}
	}

	// A call that fails has it too.
	provider = always(http.StatusBadRequest, "no")
	if got := version(); got != "deepseek-ai/V-2" || b.store.last().Status != "failed" {
		t.Errorf("failed call: %q, %+v", got, b.store.last())
	}

	// The catalog no longer says it, or in a way that does not fit.
	provider = always(http.StatusOK, chatAnswerBody)
	for name, body := range map[string]string{
		"gone": `{"data":[{"id":"other/model","hugging_face_id":"x"}]}`, "too long": catalog(strings.Repeat("v", maxVersion+1)),
	} {
		list = always(http.StatusOK, body)
		b.readVersions(t.Context())
		if got := version(); got != "" || b.store.last().Status != "succeeded" {
			t.Errorf("%s: %q, %+v", name, got, b.store.last())
		}
	}

	// Other providers have no catalog.
	b.answer = always(http.StatusOK, messagesAnswer)
	b.call(t, ask(sonnet))
	if got := b.store.last().Version; got != "" {
		t.Errorf("a version of %s: %q", sonnet, got)
	}
}

// A deployment that does not use a provider sends it nothing.
func TestVersionsWithoutKey(t *testing.T) {
	b := newBench(t)
	b.Keys = filepath.Join(t.TempDir(), "none")
	b.readVersions(t.Context())
	if len(b.sent) != 0 {
		t.Errorf("sent %+v", b.sent)
	}
}
