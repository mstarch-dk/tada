// Package packagemirror holds the settings with which package managers use the
// mirror.
package packagemirror

import _ "embed"

//go:embed client.env
var ClientEnv string

// NuGetConfig is for the variable RestoreConfigFile. The variable TADA_NUGET_SOURCE
// says where packages come from.
//
//go:embed nuget.config
var NuGetConfig string
