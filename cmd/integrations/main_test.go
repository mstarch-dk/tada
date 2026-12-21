package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/promotion"
)

func TestCredential(t *testing.T) {
	key := filepath.Join(t.TempDir(), "key.pem")
	require.NoError(t, os.WriteFile(key, []byte("x"), 0o600))
	const github, standin = "https://api.github.com", "http://github-standin:3000/api/v1"
	for name, test := range map[string]struct {
		env  map[string]string
		want string // a part of the error; empty for none
	}{
		"app":                 {map[string]string{"GITHUB_API_URL": github, "GITHUB_APP_ID": "1", "GITHUB_APP_INSTALLATION": "2", "GITHUB_APP_KEY": key}, ""},
		"stand-in":            {map[string]string{"GITHUB_API_URL": standin, "GITHUB_TOKEN": "x"}, ""},
		"a person's token":    {map[string]string{"GITHUB_API_URL": github, "GITHUB_TOKEN": "x"}, "only for a stand-in"},
		"nothing":             {map[string]string{"GITHUB_API_URL": github}, "set either"},
		"both":                {map[string]string{"GITHUB_API_URL": standin, "GITHUB_TOKEN": "x", "GITHUB_APP_ID": "1"}, "set either"},
		"no installation":     {map[string]string{"GITHUB_API_URL": github, "GITHUB_APP_ID": "1", "GITHUB_APP_KEY": key}, "GITHUB_APP_INSTALLATION"},
		"the key is not here": {map[string]string{"GITHUB_API_URL": github, "GITHUB_APP_ID": "1", "GITHUB_APP_INSTALLATION": "2", "GITHUB_APP_KEY": key + "x"}, "no such file"},
	} {
		t.Run(name, func(t *testing.T) {
			tokens, err := credential(func(name string) string { return test.env[name] })
			if test.want != "" {
				require.ErrorContains(t, err, test.want)
				return
			}
			require.NoError(t, err)
			require.IsType(t, map[bool]promotion.Tokens{true: &promotion.App{}, false: promotion.Fixed("")}[test.env["GITHUB_APP_ID"] != ""], tokens)
		})
	}
}
