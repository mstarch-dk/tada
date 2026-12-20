// Package images holds the Dockerfiles of the toolchains, so that a binary
// builds exactly what was reviewed with it.
package images

import "embed"

//go:embed *.Dockerfile
var Files embed.FS
