//go:build migrations

// Tests of db/migrations on a real Postgres. Run them with `make migrations-test`,
// which starts a throwaway one: they delete everything in ADMIN_DATABASE_URL.
package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	treeA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	treeB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// fill puts at least one row in every table up to 00011. A new table needs one
// in filled.
const fill = `
INSERT INTO hello_runs (workflow_id, greeting) VALUES ('w', 'hello') ON CONFLICT DO NOTHING;
INSERT INTO people (id, issuer, subject, login) VALUES (id(1), 'dex', '1', 'owner');
INSERT INTO role_bindings (person_id, role) VALUES (id(1), 'admin');
INSERT INTO sessions (token_sha256, person_id) VALUES (sha256('token'), id(1));
INSERT INTO repositories (id, staging_name, product_name) VALUES (id(1), 'acme/a', 'acme/a');
INSERT INTO work_items (id, repository_id, type, title, body, created_by) VALUES (id(1), id(1), 'bug_fix', 't', 'b', id(1));
INSERT INTO runs (id, work_item_id, title, body, base_commit, cost_limit_microeuro, started_by)
    VALUES (id(1), id(1), 't', 'b', repeat('a', 40), 1000000, id(1));
INSERT INTO steps (id, run_id, name) VALUES (id(1), id(1), 'implement');
INSERT INTO run_manifests (step_id, tada_version, executor, executor_version, model, gateway_mode, data_level,
        image_digest, environment_sha256, prompt_sha256)
    VALUES (id(1), 'dev', 'fake', '1', 'fake', 'fake', 'none', 'sha256:0', repeat('a', 64), repeat('a', 64));
INSERT INTO model_calls (id, step_id, provider, endpoint, model, status) VALUES (id(1), id(1), 'fake', 'local', 'fake', 'pending');
INSERT INTO recorded_activities (step_id, model_call_id, kind, object_key, sha256, size_bytes, match_sha256)
    VALUES (id(1), id(1), 'model_request', 'r/1', repeat('a', 64), 1, repeat('a', 64));
INSERT INTO artifacts (id, step_id, type, object_key, sha256, size_bytes) VALUES (id(1), id(1), 'patch', 'a/1', repeat('a', 64), 1);
INSERT INTO agent_runs (step_id, executor, reason, patch_artifact_id, ended_at) VALUES (id(1), 'fake', 'finished', id(1), now());
INSERT INTO agent_events (step_id, number, type, occurred_at, data) VALUES (id(1), 1, 'answer', now(), '{}');
INSERT INTO gate_results (step_id, gate, tree_hash, outcome, summary, not_checked, evidence_artifact_id)
    VALUES (id(1), 'tests', repeat('a', 40), 'passed', 's', '{coverage}', id(1));
INSERT INTO approvals (id, run_id, tree_hash, decision, is_exception, decided_by)
    VALUES (id(1), id(1), repeat('a', 40), 'approved', true, id(1));
INSERT INTO approvals (id, run_id, tree_hash, decision, reason, is_exception, decided_by)
    VALUES (id(2), id(1), repeat('b', 40), 'rejected', 'wrong', true, id(1));
INSERT INTO promotions (id, run_id, approval_id, tree_hash, staging_commit, repository_id)
    VALUES (id(1), id(1), id(1), repeat('a', 40), repeat('c', 40), id(1));
INSERT INTO events (type, service, run_id) VALUES ('run.started', 'api', id(1));
INSERT INTO outcome_metrics (promotion_id) VALUES (id(1));`

// filled is fill, and the tables that TestExistingDatabase does not have yet
// when it fills a database from before the roles.
const filled = fill + `
INSERT INTO outcome_signals (repository_id, kind, commit_sha, commits, target_commits, occurred_at, event_id, promotion_id)
    SELECT id(1), 'revert', repeat('d', 40), ARRAY[repeat('d', 40)], ARRAY[repeat('c', 40)], now(), max(id), id(1) FROM events;
INSERT INTO outcome_watch (repository_id, main_commit, pulls_until) VALUES (id(1), repeat('d', 40), now());
INSERT INTO run_messages (step_id, person_id, text, delivered_at) VALUES (id(1), id(1), 'Look at the last page.', now());
INSERT INTO step_inputs (step_id, type, artifact_id) VALUES (id(1), 'plan', id(1));
INSERT INTO plan_versions (step_id, number, sha256, content) VALUES (id(1), 1, repeat('a', 64), '{"assumptions": ["a"]}');
INSERT INTO tool_definitions (id, server, tool, sha256, definition) VALUES (id(1), 's', 'a', repeat('a', 64), '{}'), (id(2), 's', 'b', repeat('b', 64), '{}');
INSERT INTO tools (server, tool, offered_id, approved_id, approved_by, approved_at) VALUES ('s', 'a', id(1), id(1), id(1), now());
INSERT INTO tool_calls (step_id, server, tool, definition_id, arguments, argument_bytes, status, trace_id) VALUES (id(1), 's', 'a', id(1), '{}', 2, 'pending', repeat('a', 32));
INSERT INTO assistant_tokens (token_sha256, person_id, name) VALUES (sha256('assistant'), id(1), 'claude');
INSERT INTO role_models (repository_id, role, model, set_by) VALUES (NULL, 'implementer', 'm', id(1)), (id(1), 'implementer', 'n', id(1));
INSERT INTO planning_work (id, repository_id, item_id, kind, cost_limit_microeuro) VALUES (id(1), id(1), id(1), 'criteria', 1);
INSERT INTO model_calls (planning_id, provider, endpoint, model, status) VALUES (id(1), 'fake', 'local', 'fake', 'pending');
INSERT INTO criteria_questions (planning_id, person_id, given) VALUES (id(1), id(1), '{}');
INSERT INTO definition_versions (version, sha256, commit_sha, files, signed) VALUES (1, repeat('a', 64), repeat('a', 40), '{}', 's');
INSERT INTO eval_suites (id, name, sha256) VALUES (id(1), 's', repeat('a', 64)), (id(2), 's', repeat('b', 64));
INSERT INTO eval_cases (id, suite_id, name, title, body, base_commit, environment, snapshot_sha256, patch, guard_checks, verdict)
    SELECT id(n), id(n), 'c', 't', 'b', repeat('a', 40), 'e', repeat('a', 64), 'p', '[]', 'wrong' FROM generate_series(1, 2) n;
INSERT INTO eval_runs (id, suite_id, reviewer, reviewer_sha256, mode, repeats, tada_version) VALUES (id(1), id(1), 'r', repeat('a', 64), 'fake', 3, 'dev');
INSERT INTO eval_repeats (eval_run_id, suite_id, case_id, repeat, run_id, answer, reason, seconds) VALUES (id(1), id(1), id(1), 1, id(1), 'stopped', '', 1);
INSERT INTO gate_results (step_id, gate, tree_hash, outcome, summary, not_checked, evidence_artifact_id)
    VALUES (id(1), 'existing_tests', repeat('a', 40), 'quarantined', 's', '{}', id(1)),
        (id(1), 'changed_lines', repeat('a', 40), 'warned', 's', '{}', id(1));
INSERT INTO milestones (id, repository_id, key, title) VALUES (id(1), id(1), 'm-0', 'm');
INSERT INTO work_items (id, repository_id, title, body) VALUES (id(2), id(1), 'by a run', 'b');
INSERT INTO repositories (id, staging_name, product_name) VALUES (id(2), 'acme/b', 'acme/b');
INSERT INTO work_items (id, repository_id, title, body) VALUES (id(3), id(2), 'elsewhere', 'b');
INSERT INTO item_relations (repository_id, item_id, kind, other_id) VALUES (id(1), id(2), 'blocked_by', id(1));
INSERT INTO item_assignees (item_id, name) VALUES (id(2), '@claude');
INSERT INTO item_criteria (item_id, list, number, text) VALUES (id(2), 'acceptance', 1, 'c');
INSERT INTO item_questions (item_id, number, text, asked_by) VALUES (id(2), 1, 'q', current_actor());
INSERT INTO item_comments (item_id, number, text, author) VALUES (id(2), 1, 'c', current_actor());
INSERT INTO requests (id, repository_id, number, question, reason, item_id, asked_by) VALUES (id(1), id(1), 1, 'q', 'r', id(2), current_actor());
INSERT INTO item_waits (repository_id, item_id, request_id) VALUES (id(1), id(2), id(1));
INSERT INTO run_notes (step_id, run_id, item_id, done, decided, not_checked) VALUES (id(1), id(1), id(1), 'a', 'b', 'c');
INSERT INTO plans (epic_id, specification_id, specification) VALUES (id(2), id(1), 's');
INSERT INTO plan_rounds (run_id, epic_id, number, request, started_by, faults_before) VALUES (id(1), id(2), 1, 'r', id(1), 0);
INSERT INTO item_pulls (repository_id, pull_request_number, item_number, completes, author, merged_at, result) VALUES (id(1), 1, 'A-1', true, 'x', now(), 'waits');
INSERT INTO run_waits (run_id, number, step_id, kind) VALUES (id(1), 1, id(1), 'plan');
INSERT INTO takeovers (run_id, number) VALUES (id(1), 1);
INSERT INTO run_holds (run_id, asked_by) VALUES (id(1), id(1));
INSERT INTO item_pull_watch (repository_id, since, pulls_until) VALUES (id(1), now(), now());
INSERT INTO run_classifications (run_id, class, source, step_id, rule) VALUES (id(1), 'budget_timeout', 'rule', id(1), 'over-limit');
INSERT INTO failure_checks (run_id, rules_sha256) VALUES (id(1), repeat('a', 64));
INSERT INTO product_looks (repository_id, looked_at, private, obstacles) VALUES (id(1), now(), false, '{}');
INSERT INTO repository_languages (repository_id, commit_sha, files) VALUES (id(1), repeat('a', 40), '{}');
INSERT INTO unattended_permissions (repository_id, allowed_by, reason, private) VALUES (id(1), id(1), 'r', false);
INSERT INTO row_places (run_id, repository_id, position, state, base_commit, base_tree, commit_hash, tree_hash) VALUES (id(1), id(1), 1, 'testing', 'a', 'b', 'c', 'd');
INSERT INTO row_checks (id, run_id, number, base_commit, base_tree, commit_hash, tree_hash, image, environment) VALUES (id(1), id(1), 1, 'a', 'b', 'c', 'd', 'i', 'e');
INSERT INTO pull_watch (repository_id, pull_request_number) VALUES (id(1), 1);
INSERT INTO runs (id, work_item_id, title, body, cost_limit_microeuro, started_by, status, ended_at) VALUES (id(2), id(1), 't', 'b', 1000000, id(1), 'failed', now());
INSERT INTO pull_followups (run_id, of_run_id, repository_id, pull_request_number, number, rounds, head_commit) VALUES (id(2), id(1), id(1), 1, 1, 5, repeat('e', 40));
INSERT INTO pull_feedback (repository_id, pull_request_number, kind, source_id, counts, author, text, followup_run_id) VALUES (id(1), 1, 'comment', '1', true, 'octo-dev', 'Why?', id(2));
INSERT INTO review_rounds (run_id, of_run_id, first_run_id, number, head_commit, asked_by) VALUES (id(1), NULL, id(2), 1, repeat('a', 40), id(1));
INSERT INTO handed_in_reviews (run_id, tree_hash, person_id, summary, findings, not_checked) VALUES (id(1), repeat('a', 40), id(1), 's', '[]', '{}');`

func TestEmptyDatabase(t *testing.T) {
	conn := reset(t)
	goose(t, "up")
	goose(t, "down-to", "0")
	if left := tables(t, conn); len(left) != 0 {
		t.Errorf("left after going down: %v", left)
	}
	goose(t, "up")
}

func TestFilledDatabase(t *testing.T) {
	conn := reset(t)

	// Data from before the core schema survives it, up and down.
	goose(t, "up-to", "2")
	exec1(t, conn, "INSERT INTO hello_runs (workflow_id, greeting) VALUES ('old', 'hello')")
	goose(t, "up")
	exec1(t, conn, filled)
	for _, name := range tables(t, conn) {
		var filled bool
		if err := conn.QueryRow(t.Context(), "SELECT EXISTS (SELECT FROM "+name+")").Scan(&filled); err != nil {
			t.Fatal(err)
		}
		if !filled {
			t.Errorf("%s is empty: add a row to filled", name)
		}
	}
	goose(t, "down-to", "2")
	if left := tables(t, conn); len(left) != 1 || left[0] != "hello_runs" {
		t.Errorf("tables at version 2: %v, want only hello_runs", left)
	}
	var old int
	if err := conn.QueryRow(t.Context(), "SELECT count(*) FROM hello_runs WHERE workflow_id = 'old'").Scan(&old); err != nil || old != 1 {
		t.Errorf("the old row of hello_runs is gone: %d rows, %v", old, err)
	}

	goose(t, "up")
	exec1(t, conn, filled)
	goose(t, "down-to", "0")
	if left := tables(t, conn); len(left) != 0 {
		t.Errorf("left after going down: %v", left)
	}
}

// TestNoPatch: a reviewer, a planner or a question that finished does not stop
// 00019, 00033, 00037, 00038 and 00043 from going down and up again.
func TestNoPatch(t *testing.T) {
	for result, version := range map[string]string{
		"output_file = '/workspace/out.json'": "18", "output_tool = 'backlog/plan'": "32", "ended_with = 'question'": "36", "ended_with = 'unchanged'": "36",
		"ended_with = 'plan'; UPDATE runs SET status = 'waiting', mode = 'plan', admitted_at = NULL, deadline = NULL WHERE id = id(1)": "36",
	} {
		conn := reset(t)
		goose(t, "up")
		exec1(t, conn, filled+"UPDATE agent_runs SET patch_artifact_id = NULL, "+result)
		goose(t, "down-to", version)
		goose(t, "up")
		var reason string
		if err := conn.QueryRow(t.Context(), "SELECT reason FROM agent_runs").Scan(&reason); err != nil || reason != "failed" {
			t.Errorf("%s: the reason is %q, %v; want failed", result, reason, err)
		}
	}
}

// TestItemsFromBeforeTheBacklog: the work items and runs that exist stay valid,
// and get what a backlog needs.
func TestItemsFromBeforeTheBacklog(t *testing.T) {
	conn := reset(t)
	goose(t, "up-to", "20")
	exec1(t, conn, fill+`
INSERT INTO work_items (id, repository_id, type, state, title, body, created_by, created_at) VALUES
    (id(2), id(1), 'bug_fix', 'done', 'older', 'b', id(1), now() - interval '1 year'),
    (id(3), id(1), 'bug_fix', 'declined', 'newer', 'b', id(1), now() + interval '1 minute');
UPDATE work_items SET state = 'in_progress' WHERE id = id(1);`)
	var runs string
	const allRuns = "SELECT string_agg((to_jsonb(r) - 'backlog' - 'pull_packages' - 'end_kind' - 'waits' - 'work_type' - 'review' - 'requirements' - 'without_approval' - 'mode' - 'reads_elsewhere' - 'notes' - 'too_hard' - 'tier' - 'review_policy' - 'review_from' - 'review_skipped_at')::text, ',' ORDER BY id) FROM runs r" // these are new
	if err := conn.QueryRow(t.Context(), allRuns).Scan(&runs); err != nil {
		t.Fatal(err)
	}
	goose(t, "up")
	var after, items string
	if err := conn.QueryRow(t.Context(), allRuns).Scan(&after); err != nil || after != runs {
		t.Errorf("the runs changed (%v): %s, before %s", err, after, runs)
	}
	if err := conn.QueryRow(t.Context(), `SELECT string_agg(concat_ws(' ', number, type, state, title, a.kind), ', ' ORDER BY number)
		FROM work_items w LEFT JOIN actors a ON a.id = w.taken_by`).Scan(&items); err != nil {
		t.Fatal(err)
	}
	if want := "A-1 bug done older, A-2 bug in_progress t tada, A-3 bug declined newer"; items != want {
		t.Errorf("the items are %s; want %s", items, want)
	}
	exec1(t, connect(t, "DATABASE_URL"), "INSERT INTO work_items (repository_id, title, body) VALUES (id(1), 'next', 'b')")
	var next, history int
	if err := conn.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM work_items WHERE number = 'A-4'),
		(SELECT count(*) FROM backlog_history h JOIN actors a ON a.id = h.actor_id JOIN work_items w ON w.id = h.item_id
		 WHERE h.field = 'created' AND a.person_id = id(1) AND h.imported AND h.occurred_at = w.created_at)`).Scan(&next, &history); err != nil || next != 1 || history != 2 {
		t.Errorf("%d items A-4, want 1; %d first entries with the person, want 2 (%v)", next, history, err)
	}
	// A service from before the update still works.
	exec1(t, connect(t, "DATABASE_URL"), "INSERT INTO work_items (repository_id, type, title, body, created_by) VALUES (id(1), 'bug_fix', 't', 'b', id(1))")
	goose(t, "down-to", "20")
	exec1(t, conn, "UPDATE work_items SET type = 'bug_fix', created_by = created_by WHERE created_by IS NOT NULL")
}

// TestTypeOfOldRuns: a run that fixed a bug counts for the estimate of the next
// one, and a run without an agent that changes code does not.
func TestTypeOfOldRuns(t *testing.T) {
	for settings, want := range map[string]string{
		`{"executor": "openhands"}`: "bug_fix", `{"executor": "openhands", "pipeline": "planner"}`: "", `{"gateway_mode": "live"}`: "",
	} {
		conn := reset(t)
		goose(t, "up-to", "39")
		exec1(t, conn, fill+"UPDATE runs SET settings = '"+settings+"'")
		goose(t, "up")
		var workType string
		if err := conn.QueryRow(t.Context(), "SELECT coalesce(work_type, '') FROM runs").Scan(&workType); err != nil || workType != want {
			t.Errorf("%s: the type is %q, %v; want %q", settings, workType, err, want)
		}
	}
}

// TestRefused checks the rules that the database enforces by itself.
func TestRefused(t *testing.T) {
	conn := reset(t)
	goose(t, "up")
	exec1(t, conn, filled)

	for _, test := range []struct{ name, constraint, sql string }{
		{"promote a tree that was not approved", "promotes_the_approved_tree",
			"UPDATE promotions SET tree_hash = '" + treeB + "'"},
		{"promote a rejected tree", "promotes_the_approved_tree",
			"UPDATE promotions SET approval_id = id(2), tree_hash = '" + treeB + "'"},
		{"promote with the decision of a rejection", "promotions_approval_decision_check",
			"UPDATE promotions SET approval_id = id(2), tree_hash = '" + treeB + "', approval_decision = 'rejected'"},
		{"change the approved tree afterwards", "promotes_the_approved_tree",
			"UPDATE approvals SET tree_hash = repeat('c', 40) WHERE id = id(1)"},
		{"test two states of the row at a time", "one_row_check_at_a_time",
			"INSERT INTO row_checks (run_id, number, base_commit, base_tree, commit_hash, tree_hash, image, environment) VALUES (id(1), 2, 'a', 'b', 'c', 'd', 'i', 'e')"},
		{"a conflict in the row with a tree", "conflict_has_no_tree",
			"UPDATE row_places SET state = 'conflict'"},
		{"promote the same approval twice", "promotions_approval_id_key",
			"INSERT INTO promotions (run_id, approval_id, tree_hash, staging_commit, repository_id, status) VALUES (id(1), id(1), '" + treeA + "', '" + treeA + "', id(1), 'closed')"},
		{"two promotions of one run at a time", "one_active_promotion_for_each_run",
			`WITH second AS (INSERT INTO approvals (run_id, tree_hash, decision, is_exception, decided_by)
				VALUES (id(1), repeat('d', 40), 'approved', true, id(1)) RETURNING id)
			INSERT INTO promotions (run_id, approval_id, tree_hash, staging_commit, repository_id)
				SELECT id(1), id, repeat('d', 40), repeat('d', 40), id(1) FROM second`},
		{"say what a change had to show without a change", "requirements_of_a_change",
			"UPDATE runs SET staging_tree = NULL, staging_commit = NULL, review = NULL, requirements = '{}'"},
		{"withdraw a change without a reason", "withdrawn_has_reason",
			"UPDATE runs SET withdrawn_at = now()"},
		{"reject without a reason", "rejection_has_reason",
			"UPDATE approvals SET reason = NULL WHERE id = id(2)"},
		{"approve in spite of a gate without a reason", "in_spite_of_has_reason",
			"UPDATE approvals SET in_spite_of = '{lint}', reason = NULL WHERE id = id(1)"},
		{"reject in spite of a gate", "in_spite_of_has_reason",
			"UPDATE approvals SET in_spite_of = '{lint}' WHERE id = id(2)"},
		{"leave a gate that passed to a person", "only_a_failure_is_for_a_person",
			"UPDATE gate_results SET outcome = 'passed', for_person = true"},
		{"a gate result without a tree", "gate_results_tree_hash_check",
			"UPDATE gate_results SET tree_hash = ''"},
		{"merge without the commits", "merged_has_commits",
			"UPDATE promotions SET status = 'merged', merged_at = now(), pull_request_number = 1"},
		{"a data level without name, date and reason", "data_level_is_explained",
			"UPDATE repositories SET data_level = 'standard'"},
		{"a real model in the general pipeline without name, date and reason", "real_model_is_explained",
			"UPDATE repositories SET real_model_in_work = true"},
		{"a live run at data level none", "level_none_stays_here",
			"UPDATE run_manifests SET gateway_mode = 'live'"},
		{"a recorded request that cannot be found again", "requests_can_be_found",
			"UPDATE recorded_activities SET match_sha256 = NULL"},
		{"a second active run on a work item", "one_active_run",
			"INSERT INTO runs (work_item_id, title, body, base_commit, cost_limit_microeuro, started_by) VALUES (id(1), 't', 'b', '" + treeA + "', 1, id(1))"},
		{"a limit for a day below that of a run", "a_run_fits_in_a_day",
			"UPDATE run_controls SET day_cost_microeuro = 1"},
		{"a limit above its ceiling", "runs_at_once_below_ceiling",
			"UPDATE run_controls SET runs_at_once = 3"},
		{"a pause without a reason", "pause_has_reason",
			"UPDATE repositories SET paused_at = now()"},
		{"a pause of everything without a reason", "everything_pause_has_reason",
			"UPDATE run_controls SET paused_at = now()"},
		{"an end that is no failure for a run that failed", "end_kind_is_no_failure",
			"UPDATE runs SET status = 'failed', ended_at = now(), end_kind = 'question'"},
		{"a second class from tada for one run", "one_class_from_tada",
			"INSERT INTO run_classifications (run_id, class, source, model) VALUES (id(1), 'model_error', 'model', 'm')"},
		{"a class of a person without the person", "source_is_named",
			"INSERT INTO run_classifications (run_id, class, source) VALUES (id(1), 'model_error', 'person')"},
		{"large data in an event", "events_data_check",
			"INSERT INTO events (type, service, data) VALUES ('x', 'api', jsonb_build_object('log', repeat('x', 20000)))"},
		{"a session with its token in clear text", "sessions_token_sha256_check",
			"UPDATE sessions SET token_sha256 = 'token'"},
		{"an agent that finished without a patch", "finished_has_result",
			"UPDATE agent_runs SET patch_artifact_id = NULL"},
		{"two plans of one step", "one_of_each_kind",
			"INSERT INTO artifacts (step_id, type, object_key, sha256, size_bytes) SELECT id(1), 'plan', 'p/' || n, repeat('a', 64), 1 FROM generate_series(1, 2) n"},
		{"count a case of another suite", "case_of_the_suite",
			"UPDATE eval_repeats SET case_id = id(2)"},
		{"an evaluation whose majority can be a tie", "eval_runs_repeats_check",
			"UPDATE eval_runs SET repeats = 4"},
		{"use a number twice", "item_numbers_pkey",
			"INSERT INTO work_items (repository_id, number, title, body) VALUES (id(1), 'A-1', 't', 'b')"},
		{"give an item another number", "item_keeps_its_number",
			"UPDATE work_items SET number = 'A-9' WHERE id = id(1)"},
		{"an item that is blocked by what waits for it", "no_circle_of_relations",
			"INSERT INTO item_relations (repository_id, item_id, kind, other_id) VALUES (id(1), id(1), 'blocked_by', id(2))"},
		{"a circle of parents, in one statement", "no_circle_of_parents",
			"UPDATE work_items SET parent_id = CASE id WHEN id(1) THEN id(2) ELSE id(1) END WHERE id IN (id(1), id(2))"},
		{"link to an item of another repository", "other_in_the_repository",
			"INSERT INTO item_relations (repository_id, item_id, kind, other_id) VALUES (id(1), id(1), 'related', id(3))"},
		{"a parent in another repository", "parent_in_the_repository",
			"UPDATE work_items SET parent_id = id(3) WHERE id = id(1)"},
		{"release an item that is for a person", "not_released_for_a_person",
			"UPDATE work_items SET for_person = true, state = 'ready', released_at = now(), released_by = id(1), release_type = 'bug_fix', release_mode = 'auto' WHERE id = id(2)"},
		{"decline without a reason", "declined_has_reason",
			"UPDATE work_items SET state = 'declined' WHERE id = id(2)"},
		{"an answer without a person", "answer_is_complete",
			"UPDATE requests SET answer = 'yes'"},
		{"let an item wait for a request about another one", "request_covers_the_item",
			"INSERT INTO item_waits (repository_id, item_id, request_id) VALUES (id(1), id(1), id(1))"},
		{"a history entry that is dated back", "only_imports_are_dated_back",
			"INSERT INTO backlog_history (repository_id, field, actor_id, occurred_at) SELECT id(1), 'x', id, '2020-01-01' FROM actors LIMIT 1"},
		{"approve a tool without a person", "approved_by_somebody",
			"UPDATE tools SET approved_by = NULL"},
		{"approve the definition of another tool", "tools_server_tool_approved_id_fkey",
			"UPDATE tools SET approved_id = id(2)"},
		{"refuse a tool call without a reason", "refused_has_reason",
			"UPDATE tool_calls SET status = 'refused', ended_at = now()"},
		{"delete a run that has steps", "steps_run_id_fkey",
			"DELETE FROM runs"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := conn.Exec(t.Context(), test.sql)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) {
				t.Fatalf("not refused: %v", err)
			}
			if pgErr.ConstraintName != test.constraint {
				t.Errorf("refused by %q, want %q: %v", pgErr.ConstraintName, test.constraint, err)
			}
		})
	}
}

// reset empties the database and leaves it as the administrator hands it over.
// It returns a connection of the administrator. The function id makes readable
// keys for fill.
func reset(t *testing.T) *pgx.Conn {
	t.Helper()
	conn := connect(t, "ADMIN_DATABASE_URL")
	exec1(t, conn, `DROP SCHEMA public CASCADE; CREATE SCHEMA public AUTHORIZATION pg_database_owner;
		CREATE FUNCTION id(n integer) RETURNS uuid LANGUAGE sql IMMUTABLE
			RETURN lpad(n::text, 32, '0')::uuid;`)
	setUpRoles(t)
	return conn
}

// setUpRoles runs the script of the administrator, which creates the extension too.
func setUpRoles(t *testing.T) {
	t.Helper()
	if out, err := exec.Command("sh", "-c", os.Getenv("SET_UP_ROLES")).CombinedOutput(); err != nil {
		t.Fatalf("roles.sh: %v\n%s", err, out)
	}
}

// connect uses the address in a variable of dev/schema/database-urls.sh.
func connect(t *testing.T, variable string) *pgx.Conn {
	t.Helper()
	config, err := pgx.ParseConfig(os.Getenv(variable))
	if err != nil {
		t.Fatal(err)
	}
	// Plans and types must not be cached while tables come and go.
	config.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	conn, err := pgx.ConnectConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

func exec1(t *testing.T, conn *pgx.Conn, sql string) {
	t.Helper()
	if _, err := conn.Exec(t.Context(), sql); err != nil {
		t.Fatal(err)
	}
}

// goose runs the migrations with their own role, which is not a superuser.
func goose(t *testing.T, args ...string) {
	t.Helper()
	gooseAs(t, "MIGRATE_DATABASE_URL", args...)
}

func gooseAs(t *testing.T, variable string, args ...string) {
	t.Helper()
	cmd := exec.Command(os.Getenv("GOOSE"), args...)
	cmd.Env = append(os.Environ(), "GOOSE_DRIVER=postgres", "GOOSE_DBSTRING="+os.Getenv(variable),
		"GOOSE_MIGRATION_DIR=../../db/migrations")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("goose %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// tables returns the tables of tada, without the one of goose.
func tables(t *testing.T, conn *pgx.Conn) []string {
	t.Helper()
	rows, err := conn.Query(t.Context(),
		"SELECT tablename FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'goose_db_version' ORDER BY 1")
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return names
}
