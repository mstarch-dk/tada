package hosts

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNames(t *testing.T) {
	file := filepath.Join(t.TempDir(), "hosts.yaml")
	env := func(name string) string { return map[string]string{"PRODUCT_HOSTS": file}[name] }
	names, err := Names(func(string) string { return "" })
	require.NoError(t, err)
	require.Equal(t, []string{"github"}, names, "an installation from before the file")

	_, err = Names(env)
	require.Error(t, err, "a file that is missing is no reason to take the default")

	const good = "hosts:\n  - {name: github, kind: github, api: 'https://api.github.com', git: 'https://github.com', app: {id: a, installation: '7', key: /run/key}}\n" +
		"  - {name: git.example, kind: forgejo, api: 'https://git.example/api/v1', git: 'https://git.example', token_file: /run/token}\n"
	require.NoError(t, os.WriteFile(file, []byte(good), 0o600))
	names, err = Names(env)
	require.NoError(t, err)
	require.Equal(t, []string{"github", "git.example"}, names)

	for content, want := range map[string]string{
		"": "no host", "hosts: []": "no host",
		"hosts:\n  - {name: A, kind: x, api: 'https://a', git: 'https://a'}":                                                             "small letters",
		"hosts:\n  - {name: a, api: 'https://a', git: 'https://a'}":                                                                      "no kind",
		"hosts:\n  - {name: a, kind: x, api: 'https://a/', git: 'https://a'}":                                                            "slash",
		"hosts:\n  - {name: a, kind: x, api: 'https://a'}":                                                                               "want an address",
		"hosts:\n  - {name: a, kind: x, api: 'https://u:p@a', git: 'https://a'}":                                                         "credential",
		"hosts:\n  - {name: a, kind: x, api: 'https://a', git: 'https://a', token: secret}":                                              "field token not found",
		"hosts:\n  - {name: a, kind: x, api: 'https://a', git: 'https://a'}\n  - {name: a, kind: x, api: 'https://b', git: 'https://b'}": "two hosts",
	} {
		_, err := parse([]byte(content))
		require.ErrorContains(t, err, want, content)
	}
}
