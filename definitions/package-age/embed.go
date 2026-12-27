// Package packageage says how old a new version of a package must be. The owner
// decides it (internal/gates/README.md#the-age-of-a-version).
package packageage

import "embed"

//go:embed *.yaml
var Files embed.FS
