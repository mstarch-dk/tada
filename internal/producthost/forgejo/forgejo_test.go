package forgejo

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPullAddress(t *testing.T) {
	require.Equal(t, "http://forgejo/acme/one/pulls/7", New("http://forgejo/api/v1", "http://forgejo", "t").PullAddress("acme/one", 7))
}
