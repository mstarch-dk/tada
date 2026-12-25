package main

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

func TestPrintUnattended(t *testing.T) {
	shown := func(u *tadav1.Unattended) string {
		u.Repository = "acme/a"
		var out bytes.Buffer
		printUnattended(&out, u)
		return out.String()
	}
	require.Contains(t, shown(&tadav1.Unattended{Missing: []string{"no rules\u202e"}}), "missing: no rules<U+202E>")
	require.Contains(t, shown(&tadav1.Unattended{}), "the owner can allow it")
	allowed := &tadav1.Unattended{Allowed: true, AllowedBy: "owner", AllowedAt: timestamppb.Now(), Reason: "nights", OnlyPublicItems: true, ReleasedWithoutMark: 2}
	require.Contains(t, shown(allowed), "allowed  acme/a")
	require.Contains(t, shown(allowed), "2 released items wait")
	allowed.Missing = []string{"a rule is gone"}
	require.Contains(t, shown(allowed), "MANUAL   acme/a needs an approval for now")
	require.Contains(t, shown(allowed), "missing: a rule is gone")
}
