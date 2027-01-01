//go:build migrations

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// copied is what a query of sqlc for COPY does; its SQL is not in the code.
var copied = map[string]string{
	"CreateAgentEvents": "INSERT INTO agent_events (step_id, number, type, occurred_at, data) VALUES ($1, $2, $3, $4, $5)",
}

// The functions of the database run with the rights of who calls them, unless
// they are SECURITY DEFINER. EXPLAIN does not look into them, so this is what
// they do, for the queries and tables that call them.
var (
	asActor = []string{
		"SELECT id FROM actors WHERE kind = '' AND person_id IS NULL AND run_id IS NULL AND name = ''",
		"INSERT INTO actors (kind, person_id, run_id, name) VALUES ('', NULL, NULL, '') ON CONFLICT DO NOTHING",
	}
	logged = append([]string{
		"INSERT INTO backlog_history (repository_id, item_id, request_id, milestone_id, field, before, after, actor_id) VALUES (NULL, NULL, NULL, NULL, '', NULL, NULL, NULL)",
	}, asActor...)
	loggedPart   = append([]string{"SELECT repository_id, number FROM work_items"}, logged...)
	holdsBacklog = "SELECT item_prefix FROM backlogs FOR NO KEY UPDATE"

	inTriggers = []struct {
		writes     string // INSERT, UPDATE or DELETE and the table, as a pattern for the SQL of a query
		statements []string
	}{
		{`(INSERT INTO|UPDATE) work_items`, append([]string{"SELECT number, parent_id FROM work_items", "SELECT key FROM milestones"}, logged...)},
		{`UPDATE work_items`, []string{"SELECT work_item_id, status FROM runs"}},
		{`INSERT INTO work_items`, []string{holdsBacklog, "SELECT number FROM item_numbers", "INSERT INTO item_numbers (repository_id, number) VALUES (NULL, '')"}},
		{`UPDATE work_items\b[^;]*\bparent_id = `, []string{holdsBacklog}},
		{`(INSERT INTO|UPDATE) (requests|milestones)|UPDATE backlogs`, logged},
		{`(INSERT INTO|UPDATE|DELETE FROM) item_(relations|waits|assignees|criteria|questions)|INSERT INTO item_comments`, loggedPart},
		{`(INSERT INTO|UPDATE) item_relations`, []string{holdsBacklog, "SELECT other_id FROM item_relations"}},
		{`(INSERT INTO|UPDATE|DELETE FROM) item_waits`, []string{"SELECT number, item_id FROM requests"}},
		{`INSERT INTO repositories`, []string{"INSERT INTO backlogs (repository_id, item_prefix) VALUES (NULL, '')"}},
		{`\b(act_as|actor_id|current_actor)\(`, asActor},
		{`UPDATE runs\b[^;]*\bwithdrawn_at = `, []string{"UPDATE run_notes SET approved_sha256 = NULL, approved_by = NULL, approved_at = NULL WHERE run_id IS NULL"}},
		{`UPDATE outcome_metrics\b[^;]*\breverted_at = `, []string{"UPDATE run_notes SET reverted = NULL WHERE run_id IN (SELECT o.run_id FROM promotions o WHERE o.repository_id IS NULL AND o.pull_request_number IS NULL AND o.status IS NULL)"}},
		{`UPDATE runs\b[^;]*\bended_at = `, []string{"UPDATE plan_rounds r SET outcome = NULL, outcome_reason = NULL, ended_at = NULL, faults_after = (SELECT jsonb_array_length(p.faults) FROM plans p WHERE p.epic_id = r.epic_id) WHERE r.run_id IS NULL"}},
	}
)

// roleOf is the role of a service.
func roleOf(service string) string { return "tada_" + strings.ReplaceAll(service, "-", "_") }

// statementsOfServices returns what each service sends to the database, by the
// name of the query. The name of what a trigger does begins with that query.
func statementsOfServices(t *testing.T) map[string]map[string]string {
	t.Helper()
	content, err := os.ReadFile(queriesFile)
	if err != nil {
		t.Fatal(err)
	}
	var services map[string][]string
	if err := json.Unmarshal(content, &services); err != nil {
		t.Fatal(err)
	}
	statements, err := loadCode(t).statements()
	if err != nil {
		t.Fatal(err)
	}
	maps.Copy(statements, copied)
	all := map[string]map[string]string{}
	for service, queries := range services {
		all[service] = map[string]string{}
		for _, query := range queries {
			sql := statements[query]
			if sql == "" {
				t.Fatalf("no SQL of the query %s", query)
			}
			all[service][query] = sql
			for i, trigger := range inTriggers {
				if regexp.MustCompile(trigger.writes).MatchString(sql) {
					for j, inside := range trigger.statements {
						all[service][fmt.Sprintf("%s, trigger %d.%d", query, i, j)] = inside
					}
				}
			}
		}
	}
	// It locks the log, to copy no entry too early (internal/auditlog).
	all["audit-copier"]["the lock"] = "LOCK TABLE events IN SHARE MODE"
	// Without the right for it, pg_sequence_last_value gives no error but NULL.
	all["audit-copier"]["the last number"] = "SELECT last_value FROM events_id_seq"
	return all
}

// allowed says whether the current role may run the statement. It is only
// planned: Postgres checks the rights then too.
func allowed(t *testing.T, tx pgx.Tx, sql string) (bool, string) {
	t.Helper()
	if !strings.HasPrefix(sql, "LOCK") {
		sql = "EXPLAIN (GENERIC_PLAN) " + sql
	}
	if _, err := tx.Exec(t.Context(), "SAVEPOINT one"); err != nil {
		t.Fatal(err)
	}
	_, failed := tx.Conn().PgConn().Exec(t.Context(), sql).ReadAll()
	if _, err := tx.Exec(t.Context(), "ROLLBACK TO one"); err != nil {
		t.Fatal(err)
	}
	var pgErr *pgconn.PgError
	if errors.As(failed, &pgErr) && pgErr.Code == insufficientPrivilege {
		return false, pgErr.Message
	}
	if failed != nil {
		t.Fatalf("%v\n%s", failed, sql)
	}
	return true, ""
}

// right is one that a role has. Column is empty for the whole table.
type right struct{ Table, Right, Column string }

func (r right) String() string {
	if r.Column == "" {
		return r.Right + " ON " + r.Table
	}
	return r.Right + " (" + r.Column + ") ON " + r.Table
}

func rightsOf(t *testing.T, conn *pgx.Conn, role string) []right {
	t.Helper()
	rows, err := conn.Query(t.Context(), `SELECT c.relname AS "table", a.privilege_type AS "right", '' AS "column"
		FROM pg_class c, aclexplode(c.relacl) a WHERE c.relnamespace = 'public'::regnamespace AND a.grantee = $1::regrole
		UNION ALL SELECT c.relname, a.privilege_type, t.attname
		FROM pg_class c JOIN pg_attribute t ON t.attrelid = c.oid, aclexplode(t.attacl) a WHERE c.relnamespace = 'public'::regnamespace AND a.grantee = $1::regrole
		UNION ALL SELECT p.oid::regprocedure::text, a.privilege_type, ''
		FROM pg_proc p, aclexplode(p.proacl) a WHERE p.pronamespace = 'public'::regnamespace AND a.grantee = $1::regrole
		ORDER BY 1, 2, 3`, role)
	if err != nil {
		t.Fatal(err)
	}
	rights, err := pgx.CollectRows(rows, pgx.RowToStructByName[right])
	if err != nil {
		t.Fatal(err)
	}
	return rights
}

// addresses are the variables with the address of each service.
var addresses = []string{
	"API_DATABASE_URL", "ORCHESTRATOR_WORKER_DATABASE_URL", "MODEL_GATEWAY_DATABASE_URL",
	"MCP_GATEWAY_DATABASE_URL", "BACKLOG_TOOLS_DATABASE_URL", "INTEGRATIONS_DATABASE_URL",
}

// TestRolesFitTheQueries: each service has the rights for its queries, and no
// other one.
func TestRolesFitTheQueries(t *testing.T) {
	admin := reset(t)
	goose(t, "up")
	for service, statements := range statementsOfServices(t) {
		role := roleOf(service)
		if service == "audit-copier" {
			role = "tada_audit"
		}
		tx, err := admin.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		run := func(sql string) {
			if _, err := tx.Exec(t.Context(), sql); err != nil {
				t.Fatalf("%s: %v", sql, err)
			}
		}
		run("SET LOCAL ROLE " + role)
		names, complete := slices.Sorted(maps.Keys(statements)), true
		for _, name := range names {
			if ok, why := allowed(t, tx, statements[name]); !ok {
				t.Errorf("%s needs a right for the query %s: %s", role, name, why)
				complete = false
			}
		}
		if !complete {
			t.Log("give the missing rights in the migration of the table or the column, see db/migrations/README.md")
			_ = tx.Rollback(t.Context())
			continue
		}
		run("RESET ROLE")
		for _, r := range rightsOf(t, tx.Conn(), role) {
			name, _, isFunction := strings.Cut(r.Table, "(")
			mentions := regexp.MustCompile(`\b` + name + `\b`)
			if isFunction {
				name = "FUNCTION " + r.Table
			}
			right := r.Right
			if r.Column != "" {
				right += ` ("` + r.Column + `")`
			}
			run("SAVEPOINT without")
			run("REVOKE " + right + " ON " + name + " FROM " + role)
			run("SET LOCAL ROLE " + role)
			needed := slices.ContainsFunc(names, func(name string) bool {
				if !mentions.MatchString(statements[name]) {
					return false
				}
				ok, _ := allowed(t, tx, statements[name])
				return !ok
			})
			run("ROLLBACK TO without")
			if !needed {
				t.Errorf("%s has %s, and none of its queries needs that: take it away in a migration", role, r)
			}
		}
		_ = tx.Rollback(t.Context())
	}
}

// TestEachServiceIsRefused shows, for each service, what somebody who took it
// over cannot do with its role (threat T24). A right for one of these needs a
// decision about the threat, and not only a line here.
func TestEachServiceIsRefused(t *testing.T) {
	admin := reset(t)
	goose(t, "up")
	exec1(t, admin, fill)
	const (
		approve     = "INSERT INTO approvals (id, run_id, tree_hash, decision, is_exception, decided_by) VALUES (id(9), id(1), repeat('d', 40), 'approved', true, id(1))"
		passGate    = "INSERT INTO gate_results (step_id, gate, tree_hash, outcome, summary) VALUES (id(1), 'lint', repeat('a', 40), 'passed', 's')"
		promote     = "INSERT INTO promotions (id, run_id, approval_id, tree_hash, staging_commit, repository_id) VALUES (id(9), id(1), id(1), repeat('a', 40), repeat('c', 40), id(1))"
		logIn       = "INSERT INTO sessions (token_sha256, person_id) VALUES (sha256('mine'), id(1))"
		seeSessions = "SELECT * FROM sessions"
		seeTokens   = "SELECT * FROM assistant_tokens"
		becomeAdmin = "INSERT INTO role_bindings (person_id, role) VALUES (id(1), 'operator')"
		noApproval  = "UPDATE runs SET mode = 'auto'" // then nobody has to approve the change
		permit      = "INSERT INTO unattended_permissions DEFAULT VALUES"
		openData    = "UPDATE repositories SET data_level = 'public'"
		realModel   = "UPDATE repositories SET real_model_in_work = true"
		approveTool = "UPDATE tools SET approved_id = offered_id"
		moreMoney   = "UPDATE run_controls SET day_cost_ceiling_microeuro = 1"
		longerRuns  = "UPDATE run_controls SET run_cost_microeuro = 1"
		forgetCost  = "UPDATE model_calls SET cost_microeuro = 0"
		forgeRecord = "INSERT INTO recorded_activities (step_id, kind, object_key, sha256, size_bytes) VALUES (id(1), 'x', 'r/9', repeat('a', 64), 1)"
		transcripts = "SELECT * FROM agent_events"
		readEvents  = "SELECT * FROM events"
		deleteItem  = "SELECT delete_work_item(id(1), id(1), 'x')"
		deleteRun   = "SELECT delete_expired_run(id(1))"
		signVersion = "INSERT INTO definition_versions DEFAULT VALUES"
	)
	for address, attempts := range map[string][]string{
		"API_DATABASE_URL":                 {passGate, promote, moreMoney, longerRuns, forgetCost, forgeRecord, deleteRun, signVersion},
		"ORCHESTRATOR_WORKER_DATABASE_URL": {approve, promote, logIn, seeSessions, seeTokens, becomeAdmin, noApproval, permit, openData, realModel, approveTool, forgetCost, deleteItem},
		"INTEGRATIONS_DATABASE_URL":        {approve, passGate, logIn, seeSessions, seeTokens, becomeAdmin, noApproval, permit, openData, realModel, approveTool, moreMoney, forgetCost, transcripts, deleteItem, deleteRun, signVersion},
		"BACKLOG_TOOLS_DATABASE_URL":       {approve, passGate, promote, logIn, seeSessions, seeTokens, becomeAdmin, noApproval, permit, openData, realModel, approveTool, moreMoney, forgetCost, transcripts, readEvents, deleteItem, deleteRun, signVersion},
		"MCP_GATEWAY_DATABASE_URL":         {approve, passGate, promote, logIn, seeSessions, seeTokens, becomeAdmin, noApproval, permit, openData, realModel, approveTool, moreMoney, forgetCost, transcripts, readEvents, deleteItem, deleteRun, signVersion, "UPDATE runs SET status = 'running'", "UPDATE work_items SET state = 'ready'", "SELECT * FROM people"},
		"MODEL_GATEWAY_DATABASE_URL":       {approve, passGate, promote, logIn, seeSessions, seeTokens, becomeAdmin, noApproval, permit, openData, realModel, approveTool, moreMoney, transcripts, readEvents, deleteItem, deleteRun, signVersion, "UPDATE runs SET status = 'running'", "UPDATE work_items SET state = 'ready'", "SELECT * FROM people", "INSERT INTO events (type, service) VALUES ('x', 'api')"},
	} {
		service := connect(t, address)
		for _, sql := range attempts {
			refused(t, service, sql)
		}
		for _, table := range appendOnly {
			refused(t, service, "UPDATE "+table+" SET "+anyColumn[table]+" = "+anyColumn[table])
			refused(t, service, "DELETE FROM "+table)
			refused(t, service, "TRUNCATE "+table+" CASCADE")
		}
		if address != "API_DATABASE_URL" {
			// Only people read which languages were found: nothing that judges a change
			// may (ADR-0053). integrations writes it.
			refused(t, service, "SELECT files FROM repository_languages")
			// Advice of an assistant reaches only the approver: no gate, no agent and
			// no pull request (ADR-0037).
			refused(t, service, "SELECT run_id FROM handed_in_reviews")
			refused(t, service, "INSERT INTO handed_in_reviews (run_id) VALUES (NULL)")
		}
		for _, table := range answers {
			refused(t, service, "SELECT * FROM "+table)
		}
		for _, sql := range []string{
			"INSERT INTO events (type, service, occurred_at) VALUES ('x', 'api', '2020-01-01')",
			"SET ROLE tada_migrator", "SET ROLE tada_service", "SET ROLE tada", "CREATE TABLE mine (id int)", "CREATE TEMP TABLE mine (id int)",
			"SELECT * FROM goose_db_version", "SELECT pg_read_file('/etc/passwd')", "SET session_replication_role = replica",
		} {
			refused(t, service, sql)
		}
	}
}

// TestApiStaysBelowCeilings: api changes four limits for an administrator, and
// Postgres stops it at what the server administrator allowed (threat T24).
func TestApiStaysBelowCeilings(t *testing.T) {
	reset(t)
	goose(t, "up")
	api := connect(t, "API_DATABASE_URL")
	exec1(t, api, "UPDATE run_controls SET day_cost_microeuro = 5000000, planning_cost_microeuro = 1, runs_at_once = 1, open_changes = 1")
	exec1(t, api, "UPDATE run_controls SET day_cost_microeuro = 10000000")
	for _, column := range []string{"day_cost_ceiling_microeuro", "planning_cost_ceiling_microeuro", "runs_at_once_ceiling", "open_changes_ceiling"} {
		refused(t, api, "UPDATE run_controls SET "+column+" = 1000000000")
		limit := strings.Replace(column, "_ceiling", "", 1)
		_, err := api.Exec(t.Context(), "UPDATE run_controls SET "+limit+" = "+column+" + 1")
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23514" || !strings.HasSuffix(pgErr.ConstraintName, "_below_ceiling") {
			t.Errorf("%s above its ceiling: %v", limit, err)
		}
	}
}

// TestDownGivesTheOldRights: the version before this one works again after
// migrate-down, with tada_service.
func TestDownGivesTheOldRights(t *testing.T) {
	admin := reset(t)
	goose(t, "up-to", "51")
	before := rightsOf(t, admin, "tada_service")
	goose(t, "up-to", "53")
	if left := rightsOf(t, admin, "tada_service"); len(left) > 0 {
		t.Errorf("tada_service still has %v", left)
	}
	goose(t, "down-to", "51")
	if after := rightsOf(t, admin, "tada_service"); len(before) < 100 || !slices.Equal(before, after) {
		t.Errorf("after the way back tada_service has %d rights, and not the same %d as before", len(after), len(before))
	}
	for _, address := range addresses {
		refused(t, connect(t, address), "SELECT * FROM public.runs")
	}
}

// TestNoPasswordNoLogin: tada_service, and the role of a service that is not
// installed, exist and are closed. They were open before.
func TestNoPasswordNoLogin(t *testing.T) {
	admin := reset(t)
	t.Cleanup(func() { setUpRoles(t) })
	command := strings.Replace(os.Getenv("SET_UP_ROLES"), " bash ", " env -u TADA_SERVICE_PASSWORD -u TADA_MCP_GATEWAY_PASSWORD bash ", 1)
	if out, err := exec.Command("sh", "-c", command).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var open, member int
	if err := admin.QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE rolcanlogin), (SELECT count(*) FROM pg_auth_members WHERE member = 'tada_service'::regrole)
		FROM pg_roles WHERE rolname IN ('tada_service', 'tada_mcp_gateway')`).Scan(&open, &member); err != nil || open != 0 || member != 0 {
		t.Errorf("%d of the 2 can log in, and tada_service is a member of %d roles (%v)", open, member, err)
	}
	if err := connects(t, "MCP_GATEWAY_DATABASE_URL"); err == nil {
		t.Error("tada_mcp_gateway can log in with its old password")
	}
	if err := connects(t, "MODEL_GATEWAY_DATABASE_URL"); err != nil {
		t.Errorf("another service cannot: %v", err)
	}
}

func connects(t *testing.T, address string) error {
	conn, err := pgx.Connect(t.Context(), os.Getenv(address))
	if err == nil {
		_ = conn.Close(t.Context())
	}
	return err
}
