//go:build migrations

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// appendOnly are the tables that a service can only add to.
var appendOnly = []string{"events", "approvals", "gate_results", "run_manifests", "artifacts", "step_inputs", "definition_versions", "actors", "item_numbers", "item_comments", "backlog_history", "tool_definitions", "run_classifications", "plan_versions", "handed_in_reviews"}

// answers are the tables with what is known about eval cases, which no service
// may read (ADR-0031).
var answers = []string{"eval_suites", "eval_cases", "eval_runs", "eval_repeats"}

const insufficientPrivilege = "42501"

// refused fails the test unless the database says that the right is missing.
func refused(t *testing.T, conn *pgx.Conn, sql string) {
	t.Helper()
	_, err := conn.Exec(t.Context(), sql)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != insufficientPrivilege {
		t.Errorf("%s: %v, want a refusal for lack of rights", sql, err)
	}
}

// TestServiceRole shows what a compromised service can do to the database, and
// that this is enough for its work (threat T28).
func TestServiceRole(t *testing.T) {
	admin := reset(t)
	goose(t, "up")
	service := connect(t, "DATABASE_URL") // the rights of all services together
	exec1(t, admin, fill)
	exec1(t, service, "INSERT INTO step_inputs (step_id, type, artifact_id) VALUES (id(1), 'plan', id(1))")
	exec1(t, service, "INSERT INTO plan_versions (step_id, number, sha256, content) VALUES (id(1), 1, repeat('a', 64), '{}')")

	for _, table := range appendOnly {
		for _, sql := range []string{
			"UPDATE " + table + " SET " + anyColumn[table] + " = " + anyColumn[table],
			"DELETE FROM " + table, "TRUNCATE " + table + " CASCADE", "DROP TABLE " + table,
			"ALTER TABLE " + table + " DISABLE TRIGGER ALL", "ALTER TABLE " + table + " OWNER TO tada_service",
			"CREATE RULE r AS ON INSERT TO " + table + " DO INSTEAD NOTHING",
			"SELECT * FROM " + table + " FOR UPDATE",
		} {
			refused(t, service, sql)
		}
		var rights bool
		if err := service.QueryRow(t.Context(), `SELECT has_table_privilege($1, 'UPDATE, DELETE, TRUNCATE, TRIGGER, REFERENCES, MAINTAIN')
			OR has_any_column_privilege($1, 'UPDATE')`, table).Scan(&rights); err != nil || rights {
			t.Errorf("%s: the service has more than SELECT and INSERT (%v)", table, err)
		}
	}
	for _, role := range []string{"DATABASE_URL", "AUDIT_DATABASE_URL"} {
		for _, table := range answers {
			refused(t, connect(t, role), "SELECT * FROM "+table)
			refused(t, connect(t, role), "DELETE FROM "+table)
		}
	}
	for _, sql := range []string{
		"INSERT INTO events (type, service, occurred_at) VALUES ('x', 'api', '2020-01-01')",
		"INSERT INTO events (id, type, service) OVERRIDING SYSTEM VALUE VALUES (1000, 'x', 'api')",
		"SELECT setval('events_id_seq', 1)",
		"INSERT INTO run_controls DEFAULT VALUES", "DELETE FROM run_controls",
		"INSERT INTO data_rules DEFAULT VALUES", "UPDATE data_rules SET run_days = 45", "DELETE FROM data_rules",
		"INSERT INTO failure_classes VALUES ('mine', 'tada', 'x')", "UPDATE failure_classes SET cause = 'tada'", "DELETE FROM failure_classes",
		"DELETE FROM work_items", "DELETE FROM requests", "DELETE FROM milestones", "DELETE FROM backlogs",
		"INSERT INTO backlog_history (repository_id, field, actor_id, recorded_at) VALUES (id(1), 'x', id(1), '2020-01-01')",
		"SET ROLE tada_migrator", "SET ROLE tada", "SET session_replication_role = replica",
		"CREATE TABLE mine (id int)", "CREATE TEMP TABLE mine (id int)", "SELECT * FROM goose_db_version",
		"COPY events TO PROGRAM 'cat'", "SELECT pg_read_file('/etc/passwd')",
	} {
		refused(t, service, sql)
	}
	var super bool
	if err := service.QueryRow(t.Context(), `SELECT rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls
		FROM pg_roles WHERE rolname = current_user`).Scan(&super); err != nil || super {
		t.Errorf("the service has an attribute of an administrator (%v)", err)
	}
	// The other tables stay usable.
	exec1(t, service, "UPDATE runs SET status = 'running'; DELETE FROM sessions")
}

// anyColumn is a column of each table, to try an UPDATE.
var anyColumn = map[string]string{"events": "data", "approvals": "reason", "gate_results": "outcome", "run_manifests": "model", "artifacts": "type", "step_inputs": "type", "definition_versions": "signed", "actors": "name", "item_numbers": "number", "item_comments": "text", "backlog_history": "field", "tool_definitions": "definition", "run_classifications": "class", "plan_versions": "problem", "handed_in_reviews": "summary"}

// TestOtherDatabases tries every database of the server, with the Temporal and
// Forgejo databases of compose among them.
func TestOtherDatabases(t *testing.T) {
	admin := reset(t)
	rows, err := admin.Query(t.Context(), "SELECT datname FROM pg_database WHERE datallowconn AND datname <> 'tada'")
	if err != nil {
		t.Fatal(err)
	}
	databases, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(databases) < 6 {
		t.Fatalf("databases: %v, %v", databases, err)
	}
	for _, role := range append([]string{"DATABASE_URL", "MIGRATE_DATABASE_URL", "AUDIT_DATABASE_URL"}, addresses...) {
		for _, database := range databases {
			config, err := pgx.ParseConfig(os.Getenv(role))
			if err != nil {
				t.Fatal(err)
			}
			config.Database = database
			conn, err := pgx.ConnectConfig(t.Context(), config)
			if err == nil {
				_ = conn.Close(t.Context())
			}
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != insufficientPrivilege {
				t.Errorf("%s reaches the database %s: %v", config.User, database, err)
			}
		}
	}
}

func TestAuditRole(t *testing.T) {
	admin := reset(t)
	goose(t, "up")
	exec1(t, admin, fill)
	audit := connect(t, "AUDIT_DATABASE_URL")
	exec1(t, audit, "SELECT * FROM events; BEGIN; LOCK TABLE events IN SHARE MODE; COMMIT")
	for _, sql := range []string{
		"INSERT INTO events (type, service) VALUES ('x', 'api')", "UPDATE events SET data = '{}'", "DELETE FROM events", "TRUNCATE events",
		"SELECT * FROM people", "SELECT * FROM sessions",
	} {
		refused(t, audit, sql)
	}
}

// TestLaterTables: a migration that forgets the roles gives nobody a right, and
// TestRolesFitTheQueries then names who needs one.
func TestLaterTables(t *testing.T) {
	admin := reset(t)
	goose(t, "up")
	exec1(t, connect(t, "MIGRATE_DATABASE_URL"), "CREATE TABLE later (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, v text)")
	exec1(t, admin, "CREATE TABLE elsewhere (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, v text)")
	for _, role := range append([]string{"DATABASE_URL", "AUDIT_DATABASE_URL"}, addresses...) {
		for _, table := range []string{"later", "elsewhere"} {
			refused(t, connect(t, role), "SELECT * FROM "+table)
		}
	}
}

// TestExistingDatabase updates a database from before the roles, where the
// administrator owns everything.
func TestExistingDatabase(t *testing.T) {
	admin := reset(t)
	files, err := filepath.Glob("../../db/migrations/*_database_roles.sql")
	if err != nil || len(files) != 1 {
		t.Fatalf("the migration of the roles: %v, %v", files, err)
	}
	number, err := strconv.Atoi(strings.SplitN(filepath.Base(files[0]), "_", 2)[0])
	if err != nil {
		t.Fatal(err)
	}
	exec1(t, admin, "ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON TABLES FROM tada_service")
	gooseAs(t, "ADMIN_DATABASE_URL", "up-to", strconv.Itoa(number-1))
	// 00009_promotion.sql adds this column, and finds the value for old rows.
	exec1(t, admin, strings.NewReplacer("staging_commit, repository_id)", "staging_commit)", "repeat('c', 40), id(1))", "repeat('c', 40))").Replace(fill))

	setUpRoles(t)
	goose(t, "up")
	var events, foreign int
	if err := admin.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM events),
		(SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tableowner <> 'tada_migrator')`).Scan(&events, &foreign); err != nil {
		t.Fatal(err)
	}
	if events != 1 || foreign != 0 {
		t.Errorf("%d events, want 1; %d tables with another owner, want 0", events, foreign)
	}
	service := connect(t, "DATABASE_URL")
	exec1(t, service, "UPDATE runs SET status = 'running'; INSERT INTO events (type, service) VALUES ('x', 'api')")
	refused(t, service, "DELETE FROM events")
	goose(t, "down-to", strconv.Itoa(number-1))
	refused(t, service, "SELECT * FROM public.runs")
	gooseAs(t, "ADMIN_DATABASE_URL", "up") // also when somebody uses the old address
	exec1(t, service, "SELECT * FROM runs")
	exec1(t, connect(t, "MODEL_GATEWAY_DATABASE_URL"), "SELECT * FROM model_calls")
}
