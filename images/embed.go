// Package images holds the parts of the toolchains, so that a binary builds
// exactly what was reviewed with it.
package images

import "embed"

//go:embed toolchains/*.Dockerfile
var Files embed.FS
