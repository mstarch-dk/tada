// Package packagemirror holds the settings with which package managers use the
// mirror.
package packagemirror

import _ "embed"

//go:embed client.env
var ClientEnv string
