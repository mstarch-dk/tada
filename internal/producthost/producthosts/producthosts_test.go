package producthosts

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tada/internal/gitclone"
	"tada/internal/producthost"
	"tada/internal/producthost/forgejo"
	"tada/internal/producthost/github"
)

func TestOpen(t *testing.T) {
	key := filepath.Join(t.TempDir(), "key.pem")
	require.NoError(t, os.WriteFile(key, []byte("x"), 0o600))
	const hub, standin = "https://api.github.com", "http://github-standin:3000/api/v1"
	for name, test := range map[string]struct {
		env  map[string]string
		want string // a part of the error; empty for none
	}{
		"app":                 {map[string]string{"GITHUB_API_URL": hub, "GITHUB_APP_ID": "1", "GITHUB_APP_INSTALLATION": "2", "GITHUB_APP_KEY": key}, ""},
		"stand-in":            {map[string]string{"GITHUB_API_URL": standin, "GITHUB_TOKEN": "x"}, ""},
		"a person's token":    {map[string]string{"GITHUB_API_URL": hub, "GITHUB_TOKEN": "x"}, "only for a stand-in"},
		"a real Forgejo":      {map[string]string{"GITHUB_API_URL": "https://git.example/api/v1", "GITHUB_TOKEN": "x"}, "PRODUCT_HOSTS"},
		"one without TLS":     {map[string]string{"GITHUB_API_URL": "http://git.example/api/v1", "GITHUB_TOKEN": "x"}, "PRODUCT_HOSTS"},
		"one by its number":   {map[string]string{"GITHUB_API_URL": "http://192.168.1.7/api/v1", "GITHUB_TOKEN": "x"}, "PRODUCT_HOSTS"},
		"on this machine":     {map[string]string{"GITHUB_API_URL": "http://127.0.0.1:3001/api/v1", "GITHUB_TOKEN": "x"}, ""},
		"nothing":             {map[string]string{"GITHUB_API_URL": hub}, "set either"},
		"both":                {map[string]string{"GITHUB_API_URL": standin, "GITHUB_TOKEN": "x", "GITHUB_APP_ID": "1"}, "set either"},
		"no installation":     {map[string]string{"GITHUB_API_URL": hub, "GITHUB_APP_ID": "1", "GITHUB_APP_KEY": key}, "GITHUB_APP_INSTALLATION"},
		"the key is not here": {map[string]string{"GITHUB_API_URL": hub, "GITHUB_APP_ID": "1", "GITHUB_APP_INSTALLATION": "2", "GITHUB_APP_KEY": key + "x"}, "no such file"},
	} {
		t.Run(name, func(t *testing.T) {
			test.env["GITHUB_GIT_URL"] = "http://git"
			hosts, err := Open(func(name string) string { return test.env[name] })
			if test.want != "" {
				require.ErrorContains(t, err, test.want)
				return
			}
			require.NoError(t, err)
			require.IsType(t, map[bool]producthost.Host{true: &github.Host{}, false: &forgejo.Host{}}[test.env["GITHUB_APP_ID"] != ""], hosts["github"])
			require.Len(t, hosts, 1)
		})
	}
}

func TestOpenFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		return path
	}
	key, token, empty := write("key.pem", "x"), write("token", "secret\n"), write("empty", "\n")
	openFile := func(hosts ...string) (map[string]producthost.Host, error) {
		path := write("hosts.yaml", "hosts:\n  - "+strings.Join(hosts, "\n  - ")+"\n")
		return Open(func(name string) string {
			return map[string]string{"PRODUCT_HOSTS": path, "GITHUB_TOKEN": "not used"}[name]
		})
	}
	hub := "{name: github, kind: github, api: 'https://api.github.com', git: 'https://github.com', app: {id: a, installation: '7', key: " + key + "}}"
	forge := func(credential string) string {
		return "{name: git.example, kind: forgejo, api: 'https://git.example/api/v1', git: 'https://git.example'" + credential + "}"
	}
	hosts, err := openFile(hub, forge(", token_file: "+token))
	require.NoError(t, err)
	require.IsType(t, &github.Host{}, hosts["github"])
	require.IsType(t, &forgejo.Host{}, hosts["git.example"])
	remote, err := hosts["git.example"].Remote(t.Context(), "acme/one", "main")
	require.NoError(t, err)
	require.Equal(t, "secret", remote.Token)
	require.Equal(t, "https://git.example/acme/one.git", remote.URL)

	for want, host := range map[string]string{
		"it needs a token_file": forge(""), "is empty": forge(", token_file: " + empty), "no such file": forge(", token_file: " + token + "x"),
		"it needs an app":                        strings.Replace(hub, "key: "+key, "key: ''", 1),
		`there is no kind "gitlab"`:              strings.Replace(hub, "kind: github", "kind: gitlab", 1),
		"GitHub itself needs an app":             "{name: a, kind: forgejo, api: 'https://api.github.com', git: 'https://github.com', token_file: " + token + "}",
		"the product host github: it needs an a": strings.Replace(hub, "app: {", "token_file: x, app: {", 1),
	} {
		_, err := openFile(host)
		require.ErrorContains(t, err, want)
		require.NotContains(t, err.Error(), "secret")
	}
}

// tokens is a credential for a server of a test.
type tokens string

func (t tokens) Token(context.Context, string) (string, error)  { return string(t), nil }
func (t tokens) Reader(context.Context, string) (string, error) { return string(t), nil }

// writers has for each provider how to open it, and the only calls that it may
// write with. No merge, no review and no auto-merge is among them, and also not
// another branch than those of tada.
var writers = map[string]struct {
	open   func(address string) producthost.Host
	writes *regexp.Regexp
}{
	"github": {
		func(address string) producthost.Host { return github.New(address, address, tokens("t")) },
		regexp.MustCompile(`^(POST /pulls|PATCH /pulls/7|POST /issues/7/comments|POST /git/commits|PATCH /git/refs/heads/tada/one)$`),
	},
	"forgejo": {
		func(address string) producthost.Host { return forgejo.New(address+"/api/v1", address, "t") },
		regexp.MustCompile(`^(POST /pulls|PATCH /pulls/7|POST /issues/7/comments)$`),
	},
}

// TestWrites calls everything that a provider has, and looks at what it changes.
func TestWrites(t *testing.T) {
	require.Len(t, writers, len(All), "each provider needs its own list")
	for _, p := range All {
		t.Run(p.Name, func(t *testing.T) {
			writer, known := writers[p.Name]
			require.True(t, known)
			var wrote []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				path := r.URL.Path
				if _, rest, found := strings.Cut(path, "/repos/acme/one"); found {
					path = rest
				}
				if r.Method != http.MethodGet {
					wrote = append(wrote, r.Method+" "+path)
				}
				answer := any(map[string]any{"number": 7, "draft": true, "sha": "x", "tree": map[string]any{"sha": "x"}, "verification": map[string]any{"verified": true}})
				if last := path[strings.LastIndex(path, "/")+1:]; r.Method == http.MethodGet && slices.Contains([]string{"pulls", "comments", "commits", "annotations", "rulesets"}, last) {
					answer = []any{}
				} else if last == "reviews" {
					answer = []any{map[string]any{"id": 1, "body": "x"}}
				}
				_ = json.NewEncoder(w).Encode(answer)
			}))
			defer server.Close()
			host := writer.open(server.URL)
			called := map[string]bool{}
			for _, contract := range []reflect.Type{reflect.TypeFor[producthost.Host](), reflect.TypeFor[producthost.Signer]()} {
				if !reflect.TypeOf(host).Implements(contract) {
					continue
				}
				for method := range contract.Methods() {
					call(t, host, method)
					called[method.Name] = true
				}
			}
			require.True(t, called["OpenPull"] && called["ClosePull"] && called["Comment"])
			require.NotEmpty(t, wrote)
			for _, one := range wrote {
				require.Regexp(t, writer.writes, one, "%s changes something that it must not", p.Name)
			}
			for _, bad := range []string{"POST /pulls/7/merge", "PUT /pulls/7/merge", "POST /pulls/7/reviews", "POST /merges", "POST /git/refs", "POST /tags", "PATCH /git/refs/heads/main", "DELETE /branch_protections/main"} {
				require.NotRegexp(t, writer.writes, bad)
			}
		})
	}
}

// call calls a method with arguments that fit. Its answer does not matter here.
func call(t *testing.T, host producthost.Host, method reflect.Method) {
	t.Helper()
	var in []reflect.Value
	texts := 0
	for argument := range method.Type.Ins() {
		switch argument {
		case reflect.TypeFor[context.Context]():
			in = append(in, reflect.ValueOf(t.Context()))
		case reflect.TypeFor[string]():
			text := "tada/one" // a branch, a commit or a text
			if texts++; texts == 1 && method.Name != "Reverts" && method.Name != "ValidLogin" {
				text = "acme/one"
			}
			in = append(in, reflect.ValueOf(text))
		case reflect.TypeFor[int32]():
			in = append(in, reflect.ValueOf(int32(7)))
		case reflect.TypeFor[int]():
			in = append(in, reflect.ValueOf(1))
		case reflect.TypeFor[bool]():
			in = append(in, reflect.ValueOf(true))
		case reflect.TypeFor[time.Time]():
			in = append(in, reflect.ValueOf(time.Now()))
		case reflect.TypeFor[producthost.Pull]():
			in = append(in, reflect.ValueOf(producthost.Pull{Number: 7}))
		case reflect.TypeFor[producthost.Check]():
			in = append(in, reflect.ValueOf(producthost.Check{}))
		case reflect.TypeFor[gitclone.Commit]():
			in = append(in, reflect.ValueOf(gitclone.Commit{Tree: "x"}))
		case reflect.TypeFor[*gitclone.Clone]():
			clone, err := gitclone.Open(t.Context(), t.TempDir())
			require.NoError(t, err)
			in = append(in, reflect.ValueOf(clone))
		default:
			t.Fatalf("%s wants a %s: say here what it gets", method.Name, argument)
		}
	}
	reflect.ValueOf(host).MethodByName(method.Name).Call(in)
}

// core is where no product host may be named, seen from the root of the repository.
var core = []string{"internal", "cmd", "definitions"}

// notCore is where one may be: the providers, and what is made by a generator.
var notCore = []string{"internal/producthost", "internal/gen"}

// Why something else may still name a host.
const (
	words = "words for people, until 68.7 [Pages and words name the host]"
	rules = "the rules, and what CI can reach, with credentials of their own, until 68.4 and 68.5 [Abilities, Forgejo provider]"
	other = "not about a product host"
)

// exceptions are files with a part of each name or text in them that may stay, and
// why. An empty part is for the whole file.
var exceptions = map[string][]struct{ part, why string }{
	"internal/agentrun/agentrun.go":      {{"You work in the git repository", words}},
	"internal/auth/oidc.go":              {{"FIRST_ADMIN must be", other}}, // the login
	"internal/backlog/earlier.go":        {{"ClosedOnGitHub", words}, {"closed on GitHub without a merge", words}},
	"internal/definition/trifecta.go":    {{"writes to GitHub or an issue tracker", words}},
	"internal/environment/checks.go":     {{"", rules}},
	"internal/environment/readiness.go":  {{"", rules}},
	"internal/environment/secrets.go":    {{"", rules}},
	"internal/language/dotnet/dotnet.go": {{"nuget.pkg.github.com", other}}, // a registry of packages
	"internal/language/node/node.go":     {{"npm.pkg.github.com", other}},
	"internal/pipeline/followup.go":      {{"tada saw on GitHub", words}, {"failed on GitHub", words}},
	"internal/pipeline/round.go":         {{"this change goes to GitHub without a decision", words}},
	"internal/promotion/api.go":          {{"this change goes to GitHub without an approval", words}},
	"internal/promotion/change.go":       {{"use the button of GitHub", words}},
	"internal/promotion/keeper.go":       {{"ClosedOnGitHub", words}},
	"internal/protection/github.go":      {{"", rules}},
	"internal/redact/redact.go":          {{"", other}}, // what a credential looks like
	"internal/runcontrol/unattended.go":  {{"", words}},
	"internal/scoreboard/scoreboard.go":  {{"ClosedOnGitHub", words}},
	"cmd/env-builder/main.go":            {{"", rules}},
	"cmd/protection/main.go":             {{"", rules}},
	"cmd/tada/change.go":                 {{"", words}},
	"cmd/tada/import.go":                 {{"on staging or on GitHub", words}},
	"cmd/tada/item.go":                   {{"on staging or on GitHub", words}},
	"cmd/tada/main.go":                   {{"", words}},
	"cmd/tada/repository_checks.go":      {{"", words}},
	"cmd/tada/show.go":                   {{"merges it on GitHub", words}},
	"cmd/tada/unattended.go":             {{"", words}},
}

// named returns each name and text in a file that has a word of a provider.
// Comments may name a host.
func named(content any, name string) ([]string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), name, content, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var found []string
	look := func(text string) {
		for _, p := range All {
			if slices.ContainsFunc(p.Words, func(w string) bool { return strings.Contains(strings.ToLower(text), w) }) {
				found = append(found, text)
				return
			}
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ImportSpec:
			if path, err := strconv.Unquote(n.Path.Value); err == nil && strings.HasPrefix(path, "tada/internal/producthost/") && path != "tada/internal/producthost/producthosts" && path != "tada/internal/producthost/hosts" {
				found = append(found, path) // the core knows the contract, the list and the configuration
			}
			return false
		case *ast.Ident:
			look(n.Name)
		case *ast.BasicLit:
			if text, err := strconv.Unquote(n.Value); err == nil && n.Kind == token.STRING {
				look(text)
			}
		}
		return true
	})
	return found, nil
}

// TestCore: the core names no product host, and uses no provider directly.
func TestCore(t *testing.T) {
	root, used, files := "../../..", map[string]int{}, 0
	for _, directory := range core {
		require.NoError(t, filepath.WalkDir(filepath.Join(root, directory), func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			relative, err := filepath.Rel(root, name)
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if slices.Contains(notCore, relative) {
					return fs.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				return nil
			}
			files++
			content, err := os.ReadFile(name)
			if err != nil {
				return err
			}
			found, err := named(content, name)
			for _, text := range found {
				at := -1
				for i, exception := range exceptions[relative] {
					if strings.Contains(text, exception.part) {
						at = i
						used[relative] |= 1 << i
					}
				}
				if at < 0 {
					t.Errorf("%s names a product host: %.120q. Put it into a provider in internal/producthost", relative, text)
				}
			}
			return err
		}))
	}
	require.Greater(t, files, 100)
	for name, allowed := range exceptions {
		require.Equal(t, 1<<len(allowed)-1, used[name], "%s: an exception is not needed any more", name)
	}
}

// TestNamed: what the test above finds, and what it leaves alone.
func TestNamed(t *testing.T) {
	for code, want := range map[string]bool{
		`var x = "https://github.com/"`: true, `func onGitHub() {}`: true, `var x = "see GitHub"`: true, `func standIn() bool { return true }`: true,
		`import "tada/internal/producthost/rest"`: true, `import "tada/internal/producthost/forgejo"`: true,
		`import "tada/internal/producthost/producthosts"`: false, `import "tada/internal/producthost"`: false, `import "github.com/google/uuid"`: false,
		`// GitHub does that`: false, `var x = "git push"`: false, `var forgejo = "staging"`: false,
	} {
		found, err := named("package x\n"+code, "x.go")
		require.NoError(t, err, code)
		require.Equal(t, want, len(found) > 0, code)
	}
}
