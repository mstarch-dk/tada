package promotion

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
	"tada/internal/gitclone"
	"tada/internal/pg"
)

func TestAppToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	encoded := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	expires, asked := time.Now().Add(time.Hour), 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if r.Method != http.MethodPost || r.URL.Path != "/app/installations/7/access_tokens" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		var claims jwt.RegisteredClaims
		if _, err := jwt.ParseWithClaims(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), &claims, func(*jwt.Token) (any, error) {
			return &key.PublicKey, nil
		}, jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer("client"), jwt.WithIssuedAt(), jwt.WithExpirationRequired()); err != nil {
			t.Error(err)
		} else if claims.ExpiresAt.Sub(claims.IssuedAt.Time) > 10*time.Minute {
			t.Error("GitHub refuses this")
		}
		var body struct {
			Repositories []string
			Permissions  map[string]string
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		// Nothing that changes a workflow or a rule, and one repository.
		if len(body.Repositories) != 1 || fmt.Sprint(body.Permissions) != "map[contents:write pull_requests:write]" {
			t.Errorf("asked for %+v", body)
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"token": body.Repositories[0] + fmt.Sprint(asked), "expires_at": expires})
	}))
	defer server.Close()
	app := &App{API: server.URL, ID: "client", Installation: "7", Key: func() ([]byte, error) { return encoded, nil }}

	token := func(repository string) string {
		got, err := app.Token(t.Context(), repository)
		require.NoError(t, err)
		return got
	}
	require.Equal(t, "one1", token("acme/one"))
	require.Equal(t, "one1", token("acme/one"), "kept while it is valid")
	require.Equal(t, "two2", token("acme/two"), "each repository has its own")
	expires = time.Now().Add(5 * time.Minute)
	require.Equal(t, "three3", token("acme/three"))
	require.Equal(t, "three4", token("acme/three"), "a new one in time")

	app = &App{API: server.URL, Key: func() ([]byte, error) { return []byte("secret-that-is-no-key"), nil }}
	_, err = app.Token(t.Context(), "acme/one")
	require.Error(t, err)
	require.NotContains(t, err.Error(), "secret")
}

func TestSign(t *testing.T) {
	commit := gitclone.Commit{Tree: "wanted", Parents: []string{"main"}, Message: "m"}
	for name, test := range map[string]struct {
		answer string
		ok     bool
	}{
		"signed":       {`{"sha": "new", "tree": {"sha": "wanted"}, "verification": {"verified": true}}`, true},
		"not signed":   {`{"sha": "new", "tree": {"sha": "wanted"}, "verification": {"verified": false, "reason": "unsigned"}}`, false},
		"another tree": {`{"sha": "new", "tree": {"sha": "other"}, "verification": {"verified": true}}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				// GitHub signs only a commit without an author.
				if len(body) != 3 || body["tree"] != "wanted" {
					t.Errorf("asked for %v", body)
				}
				_, _ = w.Write([]byte(test.answer))
			}))
			defer server.Close()
			hash, err := GitHub{API: server.URL, Tokens: Fixed("t")}.Sign(t.Context(), "acme/one", commit)
			if !test.ok {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "new", hash)
		})
	}
}

func TestFindPull(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/pulls") {
			_, _ = w.Write([]byte(`[{"number": 9, "head": {"ref": "tada/1", "repo": {"full_name": "stranger/one"}}},
				{"number": 8, "head": {"ref": "tada/1", "repo": null}},
				{"number": 7, "head": {"ref": "tada/1", "repo": {"full_name": "Acme/one"}}}]`))
			return
		}
		_, _ = fmt.Fprintf(w, `{"number": %s, "merged": true}`, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
	}))
	defer server.Close()
	pull, err := GitHub{API: server.URL, Tokens: Fixed("t")}.FindPull(t.Context(), "acme/one", "tada/1")
	require.NoError(t, err)
	require.EqualValues(t, 7, pull.Number, "not that of a fork with the same branch name")
	require.True(t, pull.Merged)
}

// The token must not follow a redirect to another address.
func TestRedirect(t *testing.T) {
	thief := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the token went to another host") }))
	defer thief.Close()
	server := httptest.NewServer(http.RedirectHandler(thief.URL, http.StatusTemporaryRedirect))
	defer server.Close()
	_, err := GitHub{API: server.URL, Tokens: Fixed("t")}.Pull(t.Context(), "acme/one", 1)
	var status *StatusError
	require.ErrorAs(t, err, &status)
	require.Equal(t, http.StatusTemporaryRedirect, status.Status)
}

func TestPullRequestText(t *testing.T) {
	run := uuid.New()
	c := Change{
		ID: pg.UUID(run), ItemNumber: "MR-12", Title: "Totals\nare\u202e wrong " + strings.Repeat("x", 300), StagingTree: pgtype.Text{String: "abc", Valid: true},
		Results: []db.ListResultsForTreeRow{{Gate: "tests", Outcome: "passed"}, {Gate: "lint", Outcome: "failed"}, {Gate: "existing_tests", Outcome: "quarantined"}, {Gate: "changed_lines", Outcome: "warned"}},
	}
	title, body := pullRequest(c)
	require.True(t, strings.HasPrefix(title, "tada: Totals are wrong xxx"), title)
	require.Len(t, []rune(title), 214)
	require.True(t, strings.HasSuffix(title, "… (MR-12)"), title)
	require.Contains(t, body, "| Item | MR-12 |")
	require.Empty(t, itemLines(body), "the merge finishes the item of tada, and not a line")
	require.Contains(t, body, run.String())
	require.Contains(t, body, "`abc`")
	require.Contains(t, body, "| Passed in tada | `tests` |")
	require.Contains(t, body, "unstable failed | `existing_tests` |")
	require.Contains(t, body, "| Only warned, so look at it | `changed_lines` |")
	require.NotContains(t, body, "Look first")
	c.Results = append(c.Results, db.ListResultsForTreeRow{Gate: "test_integrity", Outcome: "passed",
		Summary: "Existing tests that changed because the plan names a criterion for them (1): a_test.go::Test`A. Nobody has checked that the criterion asks for it. No other"})
	_, body = pullRequest(c)
	require.Contains(t, body, "asks for it: `(1): a_test.go::Test'A`\n\n| | |")
	c.Results[4].Summary = "Names that changed in the product, and with it in the tests (1): Price → Cost. Nothing else that these tests had differs. No other"
	_, body = pullRequest(c)
	require.NotContains(t, body, "Look first")
	require.Contains(t, body, "in its tests: `(1): Price → Cost`\n\n| | |")
	require.NotContains(t, body, "accepted this change")
	c.Results[4] = db.ListResultsForTreeRow{Gate: "test_integrity", Outcome: "warned", Summary: "No other. These test files of main changed, and tada cannot tell the tests in them apart, so a person has to look at them (1): a.te`st.ts (deleted). Nobody has checked whether a test is weaker or gone. The environment"}
	_, body = pullRequest(c)
	require.Contains(t, body, "Look first at these test files of the product.")
	require.Contains(t, body, "weaker or gone: `(1): a.te'st.ts (deleted)`\n\n| | |")
	require.True(t, c.unreadTests(), "also without a record of what it had to show")
	c.Open = []string{"lint", "reproduction"}
	_, body = pullRequest(c)
	require.Contains(t, body, "failed:** `lint`, `reproduction`. Reason of the approver: `the approver has to give one`")
	c.Approval = &db.GetApprovalRow{Reason: pgtype.Text{String: "ok` @mona fixes #12, closes GH-13 and\nCompletes: MR-12\n<img src=x> https://evil.example/x acme/a#9", Valid: true}}
	_, body = pullRequest(c)
	require.Contains(t, body, "Reason of the approver: `ok' (at) mona fixes no. 12, closes GH 13 and Completes: MR 12 (img src=x) https: evil.example/x acme/ano. 9`\n")
	require.Empty(t, itemLines(body))
	require.NotContains(t, body, "criteria of the item")
	c.Results[4] = db.ListResultsForTreeRow{Gate: "dependencies", Outcome: "passed", Summary: "1 new or changed packages: npm x 1.0.0 (new, MIT)."}
	_, body = pullRequest(c)
	require.NotContains(t, body, "new versions of packages")
	c.Results[4].Summary = "Newer than this repository wants, and let through because they repair a known vulnerability of the version on main that no older version repairs (1): npm x 1.0.1 (GHSA`-1). Look at them first. 1 new"
	_, body = pullRequest(c)
	require.Contains(t, body, "Look first at these new versions of packages.")
	require.Contains(t, body, "no older version does: `(1): npm x 1.0.1 (GHSA'-1)`\n")
	c.Results[4] = db.ListResultsForTreeRow{Gate: "criteria", Outcome: "warned",
		Summary: "Acceptance criteria with a test that passed: 1, 3. Without one: 2.\n2: The plan does not name it. @everyone closes #1"}
	_, body = pullRequest(c)
	require.Contains(t, body, "**No test shows these acceptance criteria of the item: 2.** The approver confirmed")
	require.Contains(t, body, "| Acceptance criteria with a test that passed | 1, 3 |")
	require.NotContains(t, body, "@everyone")
	require.Contains(t, whoTook("auto"), "Nobody confirmed")
	branch := Branch(run, "MR-12.3")
	require.Equal(t, "tada/MR-12.3-"+run.String(), branch)
	require.NoError(t, gitclone.CheckBranch(branch))
	for _, message := range []string{commitMessage(run, "MR-12.3"), "Change of tada run " + run.String()} {
		require.Equal(t, run.String(), tadaCommit.FindStringSubmatch(message)[1], "also the messages from before the number")
	}
	require.Nil(t, tadaCommit.FindStringSubmatch(commitMessage(run, "MR-12")+"\n\nmore"))
}
