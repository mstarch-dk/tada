// Package pg makes the values that the generated queries of internal/gen/db take.
package pg

import (
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// UUID is an id that is there.
func UUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

// MaybeUUID is NULL for uuid.Nil.
func MaybeUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: id != uuid.Nil} }

// Text is NULL for an empty text.
func Text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

// Clean removes what Postgres refuses in a text: a zero byte, and bytes that are
// not UTF-8.
func Clean(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "")
}
