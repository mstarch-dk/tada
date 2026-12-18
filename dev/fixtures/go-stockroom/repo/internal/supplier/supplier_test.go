package supplier

import (
	"errors"
	"os"
	"strconv"
	"testing"
)

// busyFeed returns a supplier that is unavailable for the first few calls. How
// many depends on how busy it is, which FLAKY_SEED simulates (default 0).
func busyFeed(t *testing.T) func() ([]byte, error) {
	t.Helper()
	var seed uint64
	if s := os.Getenv("FLAKY_SEED"); s != "" {
		var err error
		if seed, err = strconv.ParseUint(s, 10, 64); err != nil {
			t.Fatalf("FLAKY_SEED: %v", err)
		}
	}
	refusals := seed % 4
	return func() ([]byte, error) {
		if refusals > 0 {
			refusals--
			return nil, ErrUnavailable
		}
		return []byte("B-200,0.12"), nil
	}
}

func TestFetchFromBusySupplier(t *testing.T) {
	body, err := Fetch(busyFeed(t))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(body), "B-200,0.12"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestFetchDoesNotRetryPermanentErrors(t *testing.T) {
	calls := 0
	denied := errors.New("access denied")
	_, err := Fetch(func() ([]byte, error) {
		calls++
		return nil, denied
	})
	if !errors.Is(err, denied) || calls != 1 {
		t.Errorf("err = %v after %d calls, want %v after 1", err, calls, denied)
	}
}
