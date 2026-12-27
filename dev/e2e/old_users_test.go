//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// TestMain first removes the users of old runs from Forgejo. tada keeps them,
// blocked, as long as their run is in the database. On a stack that lives for
// weeks they become a thousand, and orchestrator-worker reads them all every
// two seconds.
func TestMain(m *testing.M) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	removed, err := removeOldUsers(ctx)
	cancel()
	if err != nil { // the next run goes on with it
		log.Printf("not all users of old runs were removed: %v", err)
	}
	if removed > 0 {
		log.Printf("removed %d users of runs that ended more than a day ago", removed)
	}
	os.Exit(m.Run())
}

var runUser = regexp.MustCompile(`^run-([0-9a-f]{32})-[0-9]+$`) // internal/runcreds

func removeOldUsers(ctx context.Context) (int32, error) {
	call := func(ctx context.Context, method, path string, answer any) error {
		req, err := http.NewRequestWithContext(ctx, method, os.Getenv("FORGEJO_URL")+"/api/v1/admin/users"+path, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "token "+os.Getenv("FORGEJO_ADMIN_TOKEN"))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode/100 != 2 && resp.StatusCode != http.StatusNotFound { // somebody else removed it
			return fmt.Errorf("%s %s: %s", method, path, resp.Status)
		}
		if answer == nil {
			return nil
		}
		return json.NewDecoder(resp.Body).Decode(answer)
	}

	conn, err := pgx.Connect(ctx, os.Getenv("ADMIN_DATABASE_URL"))
	if err != nil {
		return 0, err
	}
	defer func() { _ = conn.Close(context.Background()) }()
	rows, err := conn.Query(ctx, "SELECT id FROM runs WHERE ended_at < now() - interval '1 day'")
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[[16]byte])
	if err != nil {
		return 0, err
	}
	old := map[uuid.UUID]bool{}
	for _, id := range ids {
		old[id] = true
	}

	var names []string
	for page := 1; ; page++ {
		var users []struct {
			Login   string `json:"login"`
			Blocked bool   `json:"prohibit_login"`
		}
		if err := call(ctx, http.MethodGet, fmt.Sprintf("?sort=oldest&limit=50&page=%d", page), &users); err != nil {
			return 0, err
		}
		for _, u := range users {
			if parts := runUser.FindStringSubmatch(u.Login); parts != nil && u.Blocked && old[uuid.MustParse(parts[1])] {
				names = append(names, u.Login)
			}
		}
		if len(users) < 50 {
			break
		}
	}

	var removed atomic.Int32
	var failed error
	var once sync.Once
	next := make(chan string)
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			for name := range next {
				if err := call(ctx, http.MethodDelete, "/"+name+"?purge=true", nil); err != nil {
					once.Do(func() { failed = err })
					continue
				}
				removed.Add(1)
			}
		})
	}
	for _, name := range names {
		next <- name
	}
	close(next)
	workers.Wait()
	return removed.Load(), failed
}
