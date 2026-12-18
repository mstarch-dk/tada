// Package ciproof is deliberately bad; it must never be merged.
package ciproof

import "os"

// Remove ignores an error, which lint must report.
func Remove() { os.Remove("x") }
