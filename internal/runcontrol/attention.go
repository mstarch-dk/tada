package runcontrol

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/gen/db"
)

// Attention returns, as metrics for Prometheus, what a person should get a
// message about: a repository that tada paused itself, and tools that are blocked
// because their server changed them. Alerts and mails are made from it, so it has
// no text of an agent or a stranger: not the reason of a pause, which can quote
// one, and not the name of a tool, which its server chooses.
func Attention(ctx context.Context, pool *pgxpool.Pool, now time.Time) (string, error) {
	q := db.New(pool)
	pauses, err := q.ListOwnPauses(ctx)
	if err != nil {
		return "", err
	}
	tools, err := q.CountChangedTools(ctx)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	out.WriteString("# TYPE tada_repository_paused gauge\n")
	for _, p := range pauses {
		kind := p.Kind
		if kind != pauseCost && kind != pauseFailures {
			kind = "other"
		}
		fmt.Fprintf(&out, "tada_repository_paused{repository=%q,kind=%q} 1\n", p.StagingName, kind)
	}
	out.WriteString("# TYPE tada_tools_changed gauge\n")
	for _, t := range tools {
		fmt.Fprintf(&out, "tada_tools_changed{mcp_server=%q} %d\n", t.Server, t.Tools)
	}
	fmt.Fprintf(&out, "# TYPE tada_attention_checked_seconds gauge\ntada_attention_checked_seconds %d\n", now.Unix())
	return out.String(), nil
}
