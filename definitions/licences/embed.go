// Package licences has the licences that a new package may have. The owner
// decides them (internal/gates/README.md#licences).
package licences

import "embed"

//go:embed *.yaml
var Files embed.FS
