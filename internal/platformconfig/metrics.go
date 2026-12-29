package platformconfig

import (
	"context"
	"errors"
	"fmt"
	"time"

	"tada/internal/gen/db"
)

// Metrics looks at the repository once, as Run does, and returns for Prometheus
// how many tags are refused, how many versions in Postgres are not what the owner
// signed, whether runs can follow the newest one, and its number. Alerts are made from it, so it has no name of a tag:
// whoever made the tag chose it.
func (s *Sync) Metrics(ctx context.Context, now time.Time) (string, error) {
	refused, err := s.Round(ctx)
	if err != nil {
		return "", err
	}
	rows, err := db.New(s.Pool).ListDefinitionVersions(ctx)
	if err != nil {
		return "", err
	}
	newest, changed := 0, 0
	for _, row := range rows {
		newest = max(newest, int(row.Version))
		if _, err := s.Get(ctx, int(row.Version)); errors.Is(err, ErrChanged) {
			changed++
		} else if err != nil {
			return "", err
		}
	}
	unusable := 0
	switch _, err := s.Follow(ctx, 0); {
	case errors.Is(err, ErrChanged): // counted already
	case NeedsPerson(err):
		unusable = 1
	case err != nil:
		return "", err
	}
	return fmt.Sprintf(`# TYPE tada_definitions_refused gauge
tada_definitions_refused %d
# TYPE tada_definitions_changed gauge
tada_definitions_changed %d
# TYPE tada_definitions_unusable gauge
tada_definitions_unusable %d
# TYPE tada_definitions_version gauge
tada_definitions_version %d
# TYPE tada_definitions_checked_seconds gauge
tada_definitions_checked_seconds %d
`, len(refused), changed, unusable, newest, now.Unix()), nil
}
