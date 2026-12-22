// Package quarantine has the tests of each repository whose failure does not
// stop a change, because a person has marked them as unstable (ADR-0034). See
// README.md.
package quarantine

import "embed"

// Files has <environment>.yaml for each repository with a list, and the README.
//
//go:embed *
var Files embed.FS
