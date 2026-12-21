// Package products says for each product on GitHub what its rules need to know
// (docs/adr/0016-protected-paths-and-dogfooding-rules.md).
package products

import "embed"

//go:embed *.yaml
var Files embed.FS
