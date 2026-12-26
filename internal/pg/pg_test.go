package pg

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
)

func TestValues(t *testing.T) {
	id := uuid.New()
	require.Equal(t, pgtype.UUID{Bytes: id, Valid: true}, UUID(id))
	require.Equal(t, UUID(id), MaybeUUID(id))
	require.False(t, MaybeUUID(uuid.Nil).Valid)
	require.Equal(t, pgtype.Text{String: "a", Valid: true}, Text("a"))
	require.False(t, Text("").Valid)
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "a\nb\t…": "a\nb\t…", "a\x00b\x00": "ab", "a\xffb": "a\uFFFDb", "a\xe2\x82": "a\uFFFD", "\xe2\x00\x82": "\uFFFD\uFFFD",
	} {
		require.Equal(t, want, Clean(in), "%q", in)
	}
}
