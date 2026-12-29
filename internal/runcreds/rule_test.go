package runcreds

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	protectedpaths "tada/definitions/protected-paths"
)

// TestRuleHasTheListOfTheRepository: in tada's own repository, Forgejo also has
// to refuse the files that only tada.txt names (ADR-0016).
func TestRuleHasTheListOfTheRepository(t *testing.T) {
	var got struct {
		Protected string `json:"protected_file_patterns"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		_, _ = w.Write([]byte("{}"))
	}))
	defer server.Close()
	f := Forgejo{URL: server.URL, Token: "t"}
	for repository, own := range map[string]bool{"mstarch-dk/tada": true, "mstarch-dk/market-radar": false} {
		require.NoError(t, f.open(t.Context(), user{}, repository, "run/x"))
		if own {
			require.Contains(t, got.Protected, ";internal/gates/**")
		} else {
			require.NotContains(t, got.Protected, "internal/gates")
		}
		require.Contains(t, got.Protected, protectedpaths.Forgejo("any"))
	}
}
