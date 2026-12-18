// Package page splits lists into pages.
package page

// Count returns how many pages of the given size are needed for total entries.
func Count(total, size int) int {
	return total / size
}

// Slice returns the entries on page n, counted from 1. It returns nil when there
// is no such page.
func Slice[T any](entries []T, n, size int) []T {
	if n < 1 || n > Count(len(entries), size) {
		return nil
	}
	start := (n - 1) * size
	return entries[start:min(start+size, len(entries))]
}
