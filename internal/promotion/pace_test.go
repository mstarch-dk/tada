package promotion

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestPace: often while a person may wait, and never so often that the limit of
// GitHub is in danger.
func TestPace(t *testing.T) {
	for pulls, want := range map[int64]time.Duration{0: time.Minute, 1: 10 * time.Second, 5: 10 * time.Second, 10: 20 * time.Second, 25: 50 * time.Second, 100: time.Minute} {
		assert.Equal(t, want, pace(pulls, time.Minute), "%d open", pulls)
		if every := pace(pulls, time.Minute); pulls > 0 && every < time.Minute {
			assert.LessOrEqual(t, pulls*int64(time.Hour/every), int64(1800), "calls in an hour")
		}
	}
	assert.Equal(t, time.Second, pace(3, time.Second), "a shorter interval, for development")
}
