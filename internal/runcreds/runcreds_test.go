package runcreds

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestUserName(t *testing.T) {
	want := user{run: uuid.New(), number: 999}
	if got, ok := parseUser(want.name()); !ok || got != want || len(want.name()) != 40 {
		t.Errorf("%s: %+v, %t", want.name(), got, ok)
	}
	id := strings.Repeat("a", 32)
	for _, name := range []string{
		"run", "run-someone", "run-" + id, "run-" + id + "-0", "run-" + id + "-01", "run-" + id + "-1000",
		"run-" + id + "-1x", "xrun-" + id + "-1", "run-" + strings.ToUpper(id) + "-1", "tada-bot",
	} {
		if _, ok := parseUser(name); ok {
			t.Errorf("%s was taken for a user of a run", name)
		}
	}
}

// TestCredentialsAreNotShown covers the ways in which they could reach a log or
// the history of Temporal.
func TestCredentialsAreNotShown(t *testing.T) {
	c := Credentials{ModelToken: "secret", ArtifactToken: "secret", ToolToken: "secret", ForgejoToken: "secret"}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x"} {
		for _, value := range []any{c, &c, struct{ C Credentials }{c}} {
			if text := fmt.Sprintf(verb, value); strings.Contains(text, "secret") || strings.Contains(text, "736563726574") {
				t.Errorf("%s shows %s", verb, text)
			}
		}
	}
	for _, value := range []any{c, &c, map[string]any{"c": c}} {
		if out, err := json.Marshal(value); err == nil {
			t.Errorf("encoded as %s", out)
		}
	}
}

// TestRunOf: only the branches that tada makes for a run name one.
func TestRunOf(t *testing.T) {
	run := uuid.New()
	for _, name := range []string{Branch(run), "conflict/" + run.String() + "/0123456789ab"} {
		if got, ok := runOf(name); !ok || got != run {
			t.Errorf("%s: %s, %t", name, got, ok)
		}
	}
	for _, name := range []string{
		"main", "run/" + run.String() + "/x", "run/" + strings.ToUpper(run.String()), "run/protected-paths-1",
		"xrun/" + run.String(), "conflict/" + run.String(), "conflict/" + run.String() + "/", "conflict/" + run.String() + "/x/y",
		"tada/" + run.String(), "run/" + strings.ReplaceAll(run.String(), "-", ""),
	} {
		if got, ok := runOf(name); ok {
			t.Errorf("%s names the run %s", name, got)
		}
	}
}
