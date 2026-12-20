//go:build !devauth

package auth

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestReleaseHasNoDevelopmentLogin is for a build without the tag devauth.
func TestReleaseHasNoDevelopmentLogin(t *testing.T) {
	_, err := NewMethod(settings(map[string]string{"AUTH": "dev", "ENVIRONMENT": "dev"}))
	require.ErrorContains(t, err, `AUTH is "dev", which this build does not know; it must be oidc`)
}
