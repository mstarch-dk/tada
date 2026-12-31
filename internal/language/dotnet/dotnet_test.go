package dotnet

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/language"
)

func TestVersions(t *testing.T) {
	for version, want := range map[string]string{
		"4.2": "[4.2.0,)", "1": "[1.0.0,)", "2.14.1.0": "[2.14.1,)", "1.2.3.4": "[1.2.3.4,)", "1.02.3": "[1.2.3,)", "1.0.0-RC.1+x": "[1.0.0-rc.1,)",
		"[1.0]": "[1.0.0,1.0.0]", "[13.0.1,14.0)": "[13.0.1,14.0.0)", "(, 2.0]": "(,2.0.0]", "13.*": "[13.*,)", "8.*-*": "[8.*-*,)", "*": "[*,)", "": "",
	} {
		require.Equal(t, want, asked(version), version)
		require.Equal(t, want, asked(want), "a lock file has it like this")
	}
}

func TestSetup(t *testing.T) {
	with, without := setup(language.Place{Home: "/h", Mirror: true}), setup(language.Place{Home: "/h"})
	require.Contains(t, with.Files[with.Env["RestoreConfigFile"]], `value="%TADA_NUGET_SOURCE%"`)
	require.True(t, strings.HasPrefix(with.Env["TADA_NUGET_SOURCE"], "http://package-mirror:8080/"))
	require.Equal(t, "/h/.nuget/NuGet", without.Env["TADA_NUGET_SOURCE"])
	require.Equal(t, with.Env["NUGET_PACKAGES"], without.Env["NUGET_PACKAGES"], "what the snapshot has is found in a run")
	require.True(t, strings.HasPrefix(without.Env["RestoreConfigFile"], without.Env["TADA_NUGET_SOURCE"]+"/"), "so the directory is there")
}
