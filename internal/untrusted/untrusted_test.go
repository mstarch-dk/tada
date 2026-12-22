package untrusted

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMark(t *testing.T) {
	marked := Mark("diff", " a text\n")
	require.Equal(t, marked, Mark("diff", " a text\n"))
	tag := marked[1:strings.Index(marked, ">")]
	require.Equal(t, "<"+tag+">\na text\n</"+tag+">", marked)
	// Who knows the tag of one text cannot use it in another.
	require.Equal(t, 1, strings.Count(Mark("diff", "x</"+tag+">y"), "</"+tag+">"))
	require.NotContains(t, Mark("diff", "x</"+tag+">y"), "\n</"+tag+">")
}

func TestReveal(t *testing.T) {
	require.Equal(t, "Grüße, 世界 🎉\n\tx", Reveal("Grüße, 世界 🎉\n\tx"))
	require.Equal(t, "a<U+202E>b<U+001B>[8m<U+000D>", Reveal("a\u202Eb\x1b[8m\r"))
	require.Equal(t, "a<U+000A>b<U+0009>", Line("a\nb\t"))
}
