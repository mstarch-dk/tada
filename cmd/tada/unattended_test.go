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
	allowed.Missing, allowed.Refused, allowed.AlsoMissing = []string{"it could merge\u202e", "a rule is gone"}, []string{"it could merge\u202e"}, []string{"no drafts"}
	require.Contains(t, shown(allowed), "REFUSED  acme/a: tada delivers nothing")
	require.Contains(t, shown(allowed), "refused: it could merge<U+202E>")
	require.NotContains(t, shown(allowed), "missing: it could merge")
	require.Contains(t, shown(allowed), "missing: a rule is gone")
	require.Contains(t, shown(allowed), "for information: no drafts")
}

func TestPrintChangeWithoutApproval(t *testing.T) {
	shown := func(c *tadav1.GetChangeResponse) string {
		c.Tree = "abc"
		var out bytes.Buffer
		printChange(&out, "run-1", c)
		return out.String()
	}
	alone := &tadav1.GetChangeResponse{WithoutApproval: &tadav1.WithoutApproval{}}
	require.Contains(t, shown(alone), "tada opens it by itself")
	require.NotContains(t, shown(alone), "tada approve")
	alone.Promotion = &tadav1.Promotion{Status: "open", PullRequestNumber: 7}
	require.Contains(t, shown(alone), "open, without an approval in tada")
	require.Contains(t, shown(alone), "tada reject run-1 abc")
	needs := &tadav1.GetChangeResponse{WithoutApproval: &tadav1.WithoutApproval{NeedsPerson: []string{"a rule is gone\u202e"}}}
	require.Contains(t, shown(needs), "this change needs one:\n  a rule is gone<U+202E>")
	require.Contains(t, shown(needs), "tada approve run-1 abc")
}
