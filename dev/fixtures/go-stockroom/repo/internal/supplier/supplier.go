// Package supplier fetches price lists from suppliers.
package supplier

import (
	"errors"
	"fmt"
)

// MaxAttempts is how often Fetch tries before it gives up.
const MaxAttempts = 3

// ErrUnavailable marks a failure that may go away by itself.
var ErrUnavailable = errors.New("supplier unavailable")

// Fetch calls get until it succeeds, at most MaxAttempts times. It retries only
// when the error is ErrUnavailable.
func Fetch(get func() ([]byte, error)) ([]byte, error) {
	var err error
	for range MaxAttempts {
		var body []byte
		body, err = get()
		if err == nil {
			return body, nil
		}
		if !errors.Is(err, ErrUnavailable) {
			return nil, err
		}
	}
	return nil, fmt.Errorf("gave up after %d attempts: %w", MaxAttempts, err)
}
