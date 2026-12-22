// Package definitions holds the agents, pipelines, gates and prompts that were
// reviewed with this binary, and the schemas of the language (ADR-0030).
// internal/definition reads and checks them.
package definitions

import "embed"

// Files has a directory for each kind of definition.
//
//go:embed agents gates pipelines prompts
var Files embed.FS

// Schemas has <kind>.schema.json for each kind, and what they share.
//
//go:embed schemas/*.json
var Schemas embed.FS
