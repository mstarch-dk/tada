//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"tada/internal/gen/db"
)

// TestMain first removes from Forgejo what tests of more than a day ago left
// there: the branches and the users of their runs. tada keeps both for as long
// as the run is in the database, which is at least 45 days. On a stack that
// lives for weeks they become a thousand, and orchestrator-worker reads them.
func TestMain(m *testing.M) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	branches, users, err := removeOld(ctx)
	cancel()
	if err != nil { // the next run goes on with it
		log.Printf("not everything of old runs was removed from Forgejo: %v", err)
	}
	if branches+users > 0 {
		log.Printf("removed %d branches and %d users of runs that ended more than a day ago", branches, users)
	}
	os.Exit(m.Run())
}

const oldRepository = "acme/go-stockroom" // where the tests start their runs

var (
	runUser   = regexp.MustCompile(`^run-([0-9a-f]{32})-[0-9]+$`) // internal/runcreds
	errLogins = errors.New("a run can log in, so the branches stay")
)

type oldUser struct {
	Login   string `json:"login"`
	Blocked bool   `json:"prohibit_login"`
}

func removeOld(ctx context.Context) (branches, users int32, err error) {
	conn, err := pgx.Connect(ctx, os.Getenv("ADMIN_DATABASE_URL"))
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = conn.Close(context.Background()) }()
	all, err := forgejoPages[oldUser](ctx, "/admin/users?sort=oldest")
	if err != nil {
		return 0, 0, err
	}
	branches, failed := removeOldBranches(ctx, conn)

	ended, err := oldNames(ctx, conn, "SELECT 'run-' || replace(id::text, '-', '') FROM runs WHERE ended_at < now() - interval '1 day'")
	if err != nil {
		return branches, 0, errors.Join(failed, err)
	}
	var paths []string
	for _, u := range all {
		if runUser.MatchString(u.Login) && u.Blocked && ended[u.Login[:strings.LastIndex(u.Login, "-")]] {
			paths = append(paths, "/admin/users/"+u.Login+"?purge=true")
		}
	}
	users, err = forgejoDelete(ctx, paths)
	return branches, users, errors.Join(failed, err)
}

// removeOldBranches does as Keeper.DeleteBranches of internal/runcreds, which
// deletes only what the audit log names as deleted. Forgejo deletes no branch
// that a rule matches, so the rule for all branches goes away for a moment:
// under the lock of tada, and only while no run can log in.
func removeOldBranches(ctx context.Context, conn *pgx.Conn) (removed int32, err error) {
	// Not what a person has taken over, or what is on its way to the product.
	old, err := oldNames(ctx, conn, `SELECT 'run/' || id FROM runs WHERE ended_at < now() - interval '1 day'
			AND id NOT IN (SELECT run_id FROM takeovers) AND id NOT IN (SELECT run_id FROM open_changes) AND id NOT IN (SELECT run_id FROM row_places)
		UNION ALL SELECT 'tada/' || workflow_id FROM hello_runs WHERE created_at < now() - interval '1 day'`)
	if err != nil {
		return 0, err
	}
	path := "/repos/" + oldRepository
	found, err := forgejoPages[struct{ Name string }](ctx, path+"/branches")
	if err != nil {
		return 0, err
	}
	var rules, branches []string
	for _, b := range found {
		if old[b.Name] {
			rules = append(rules, path+"/branch_protections/"+url.PathEscape(b.Name))
			branches = append(branches, path+"/branches/"+url.PathEscape(b.Name))
		}
	}
	if len(branches) == 0 {
		return 0, nil
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := db.New(tx).LockStagingBranches(ctx, oldRepository); err != nil {
		return 0, err
	}
	// Under the lock no run gets a login. Those of before count.
	users, err := forgejoPages[oldUser](ctx, "/admin/users?sort=oldest")
	if err != nil {
		return 0, err
	}
	for _, u := range users {
		if runUser.MatchString(u.Login) && !u.Blocked {
			return 0, fmt.Errorf("%w: %s", errLogins, u.Login)
		}
	}
	// The rule for all branches still protects them without their own.
	if _, err := forgejoDelete(ctx, rules); err != nil {
		return 0, err
	}
	// The same rule goes back, because the seed allows more than tada's own. If
	// this process dies before, the next run that gets a login puts tada's back.
	every := path + "/branch_protections/" + url.PathEscape("**")
	var rule map[string]any
	if err := forgejoCall(ctx, http.MethodGet, every, nil, &rule); err != nil {
		return 0, err
	}
	defer func() {
		err = errors.Join(err, forgejoCall(context.WithoutCancel(ctx), http.MethodPost, path+"/branch_protections", rule, nil))
	}()
	if err := forgejoCall(ctx, http.MethodDelete, every, nil, nil); err != nil {
		return 0, err
	}
	return forgejoDelete(ctx, branches)
}

func oldNames(ctx context.Context, conn *pgx.Conn, query string) (map[string]bool, error) {
	rows, err := conn.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	found := map[string]bool{}
	for _, name := range names {
		found[name] = true
	}
	return found, err
}

func forgejoCall(ctx context.Context, method, path string, body, answer any) error {
	var content bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&content).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, os.Getenv("FORGEJO_URL")+"/api/v1"+path, &content)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "token "+os.Getenv("FORGEJO_ADMIN_TOKEN"))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	gone := method == http.MethodDelete && resp.StatusCode == http.StatusNotFound // somebody else removed it
	if resp.StatusCode/100 != 2 && !gone {
		return fmt.Errorf("%s %s: %s", method, path, resp.Status)
	}
	if answer == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(answer)
}

func forgejoPages[T any](ctx context.Context, path string) (all []T, err error) {
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	for page := 1; ; page++ {
		var some []T
		if err := forgejoCall(ctx, http.MethodGet, fmt.Sprintf("%s%slimit=50&page=%d", path, separator, page), nil, &some); err != nil {
			return nil, err
		}
		all = append(all, some...)
		if len(some) < 50 {
			return all, nil
		}
	}
}

// forgejoDelete goes on after an error, and returns the first one.
func forgejoDelete(ctx context.Context, paths []string) (int32, error) {
	var removed atomic.Int32
	var failed error
	var once sync.Once
	next := make(chan string)
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			for path := range next {
				if err := forgejoCall(ctx, http.MethodDelete, path, nil, nil); err != nil {
					once.Do(func() { failed = err })
					continue
				}
				removed.Add(1)
			}
		})
	}
	for _, path := range paths {
		next <- path
	}
	close(next)
	workers.Wait()
	return removed.Load(), failed
}

// TestRuleIsBack: TestMain takes the rule for all branches away for a moment.
func TestRuleIsBack(t *testing.T) {
	var rules []struct {
		Name string `json:"rule_name"`
	}
	if err := forgejoCall(t.Context(), http.MethodGet, "/repos/"+oldRepository+"/branch_protections", nil, &rules); err != nil {
		t.Fatal(err)
	}
	for _, rule := range rules {
		if rule.Name == "**" {
			return
		}
	}
	t.Fatal("the rule for all branches is missing")
}
