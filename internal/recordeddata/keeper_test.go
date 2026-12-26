package recordeddata

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestOnlyOneRunOrStep: a prefix that is too short would delete the data of
// others. The keeper has no client here, so a request would fail the test.
func TestOnlyOneRunOrStep(t *testing.T) {
	for _, prefix := range []string{"", "/", "changes/", uuid.NewString(), uuid.NewString()[:8] + "/"} {
		err := (&Keeper{}).remove(t.Context(), "recordings", prefix)
		require.ErrorContains(t, err, "does not name one run or step", "%q", prefix)
	}
}
