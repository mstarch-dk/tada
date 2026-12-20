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
	c := Credentials{ModelToken: "secret", ForgejoToken: "secret"}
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
