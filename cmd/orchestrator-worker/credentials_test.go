package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCleanUpIntervalOnlyGetsShorter(t *testing.T) {
	for value, want := range map[string]time.Duration{"": 0, "1s": time.Second, "30s": 30 * time.Second} {
		got, err := cleanUpInterval(value)
		require.NoError(t, err, value)
		require.Equal(t, want, got, value)
	}
	for _, value := range []string{"31s", "1h", "0", "0s", "-5s", "10ms", "5", "soon"} {
		_, err := cleanUpInterval(value)
		require.Error(t, err, value)
	}
}
