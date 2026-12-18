package page

import (
	"slices"
	"testing"
)

func TestCount(t *testing.T) {
	for _, tc := range []struct{ total, size, want int }{
		{0, 10, 0},
		{10, 10, 1},
		{40, 10, 4},
	} {
		if got := Count(tc.total, tc.size); got != tc.want {
			t.Errorf("Count(%d, %d) = %d, want %d", tc.total, tc.size, got, tc.want)
		}
	}
}

func TestSlice(t *testing.T) {
	entries := []string{"a", "b", "c", "d"}
	if got, want := Slice(entries, 2, 2), []string{"c", "d"}; !slices.Equal(got, want) {
		t.Errorf("Slice(page 2) = %v, want %v", got, want)
	}
	if got := Slice(entries, 3, 2); got != nil {
		t.Errorf("Slice(page 3) = %v, want nil", got)
	}
}
