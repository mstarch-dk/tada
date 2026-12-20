// Package environments holds the specification of the environment of each
// repository, so that a binary uses exactly what was reviewed with it.
package environments

import "embed"

//go:embed *.yaml
var Files embed.FS
