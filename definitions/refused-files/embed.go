// Package refusedfiles has the kinds of files that tada does not change, because
// no check of it sees their risk
// (docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md).
package refusedfiles

import "embed"

//go:embed *.yaml
var files embed.FS
