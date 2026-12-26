package redact

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// What an agent writes must not be taken for a secret, because the replay
// would then give it other code.
func TestNotASecret(t *testing.T) {
	for _, text := range []string{
		`token := strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))`, `DB_PASSWORD=$OTHER`, `API_KEY=${API_KEY}`, `password = "x"`,
		`CONSTRAINT pk_orders_customer_number PRIMARY KEY`, `https://example.com/a@b`, `http://localhost:8080/x?y=a@b`,
		`git@github.com:acme/repo.git`, `commit 3115807d9f3104aaaaaaaaaaaaaaaaaaaaaaaaaa`, `MAX_TOKENS=32000`, `curl -H "Authorization: Bearer $TOKEN"`,
	} {
		got, err := Value(text, nil)
		if err != nil || got != text {
			t.Errorf("%s became %s, %v", text, got, err)
		}
	}
}

func TestText(t *testing.T) {
	for _, secret := range []string{"sk-" + strings.Repeat("a", 20), "ghp_" + strings.Repeat("a", 20), "AKIA" + strings.Repeat("A", 16), "one of ours"} {
		require.Equal(t, "before "+Removed+" after", Text("before "+secret+" after", []string{"", "one of ours"}), secret)
	}
	require.Equal(t, "postgres://tada:"+Removed+"@db/tada", Text("postgres://tada:hunter2@db/tada", nil))
}

// An escape cannot hide a secret, keys count too, and what is no secret stays as
// it is: large numbers, and characters that encoding/json would escape.
func TestJSON(t *testing.T) {
	got, err := JSON(json.RawMessage(`{"\u006fne of ours": 1, "list": ["x one of \u006furs", "<a> & b"], "n": 12345678901234567890}`), []string{"one of ours"})
	require.NoError(t, err)
	require.Equal(t, `{"`+Removed+`":1,"list":["x `+Removed+`","<a> & b"],"n":12345678901234567890}`, string(got))
	_, err = JSON(json.RawMessage(`{`), nil)
	require.Error(t, err)
}
