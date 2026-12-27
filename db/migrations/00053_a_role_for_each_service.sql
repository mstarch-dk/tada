-- Each service has a role of its own, with only the rights that its queries need
-- (TASK-42). The administrator has created the roles with
-- deploy/helm/tada-deps/charts/postgres/files/roles.sh; without that, this fails.
--
-- Nobody but tada_migrator has rights on a new table by itself: its migration
-- gives them, see README.md. `make migrations-test` names what is missing, and
-- what no query needs.
--
-- Changing is given by column. A role that only locks rows, with FOR UPDATE,
-- has that right on a column of the key, because Postgres wants one.

-- +goose Up
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM tada_service;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA public FROM tada_service;
REVOKE USAGE ON SCHEMA public FROM tada_service;
ALTER DEFAULT PRIVILEGES FOR ROLE tada_migrator IN SCHEMA public
    REVOKE SELECT, INSERT, UPDATE, DELETE ON TABLES FROM tada_service;

GRANT USAGE ON SCHEMA public TO tada_api, tada_orchestrator_worker, tada_integrations, tada_backlog_tools, tada_mcp_gateway, tada_model_gateway;

-- People and their assistants: logins, the backlog, starting and stopping runs,
-- approvals. It cannot write what a run did, such as the result of a gate.
GRANT SELECT ON
    actors, agent_events, agent_items, agent_runs, approvals, artifacts, assistant_tokens, backlog_history, backlogs, events, failure_checks,
    failure_classes, gate_results, item_assignees, item_comments, item_criteria, item_numbers, item_pulls, item_questions, item_readiness,
    item_relations, item_waits, milestones, model_calls, only_public_items, open_changes, outcome_metrics, outcome_signals, people, plan_rounds,
    plan_versions, plans, product_looks, promotions, repositories, requests, role_bindings, role_models, row_places, run_classes, run_classifications,
    run_controls, run_ends, run_holds, run_manifests, run_messages, run_notes, run_results, run_waits, runs, sessions, steps, tool_calls,
    tool_definitions, tools, unattended_permissions, work_items
    TO tada_api;
GRANT INSERT ON
    actors, approvals, assistant_tokens, backlogs, item_assignees, item_comments, item_criteria, item_numbers, item_questions, item_relations,
    item_waits, milestones, people, plan_rounds, plans, repositories, requests, role_bindings, role_models, run_classifications, run_holds,
    run_messages, runs, sessions, unattended_permissions, work_items
    TO tada_api;
GRANT INSERT (type, service, person_id, repository_id, work_item_id, run_id, data) ON events TO tada_api;
GRANT INSERT (repository_id, item_id, request_id, milestone_id, field, before, after, actor_id, occurred_at, imported) ON backlog_history TO tada_api;
GRANT DELETE ON assistant_tokens, item_assignees, item_criteria, item_relations, item_waits, role_bindings, role_models, run_holds, sessions TO tada_api;
GRANT UPDATE (interrupt_requested_at, for_pause) ON agent_runs TO tada_api;
GRANT UPDATE (last_used_at) ON assistant_tokens TO tada_api;
GRANT UPDATE (item_prefix, done_defaults, default_mode) ON backlogs TO tada_api;
GRANT UPDATE (text, met) ON item_criteria TO tada_api;
GRANT UPDATE (answer, answered_by, answered_at) ON item_questions TO tada_api;
GRANT UPDATE (title, body, due_date, archived_at) ON milestones TO tada_api;
GRANT UPDATE (login) ON people TO tada_api;
GRANT UPDATE (faults_after, outcome, outcome_reason, ended_at) ON plan_rounds TO tada_api;
GRANT UPDATE (specification, not_covered, noted, faults, head, approved_at, approved_by) ON plans TO tada_api;
GRANT UPDATE (data_level, data_level_set_by, data_level_set_at, data_level_reason, paused_at, paused_reason, failures_count_from) ON repositories TO tada_api;
GRANT UPDATE (widens, answer, answered_by, answered_at, answer_reason) ON requests TO tada_api;
GRANT UPDATE (model, set_by, set_at) ON role_models TO tada_api;
GRANT UPDATE (paused_at, paused_reason) ON run_controls TO tada_api;
GRANT UPDATE (approved_sha256, approved_by, approved_at) ON run_notes TO tada_api;
GRANT UPDATE (answer, answered_by, answered_at) ON run_waits TO tada_api;
GRANT UPDATE (status, end_reason, ended_at, withdrawn_at, withdrawn_reason, mode) ON runs TO tada_api;
GRANT UPDATE (last_used_at) ON sessions TO tada_api;
GRANT UPDATE (status, end_reason, ended_at) ON steps TO tada_api;
GRANT UPDATE (approved_id, approved_by, approved_at) ON tools TO tada_api;
GRANT UPDATE (ended_at) ON unattended_permissions TO tada_api;
GRANT UPDATE (
    type, state, title, body, updated_at, parent_id, milestone_id, for_person, labels, priority, rank, due_date, plan, notes, final_summary,
    "references", documentation, decisions, changed_files, decline_reason, taken_by, taken_at, released_at, released_by, release_type, release_mode,
    planned, public, rule_wrong
) ON work_items TO tada_api;
GRANT EXECUTE ON FUNCTION delete_work_item(uuid, uuid, text) TO tada_api;

-- Runs, their steps, gates and evidence, and the clean-up. It cannot approve,
-- log somebody in or give a role.
GRANT SELECT ON
    actors, agent_events, agent_items, agent_runs, approvals, artifacts, backlog_history, backlogs, definition_versions, events, failure_checks,
    failure_classes, gate_results, hello_runs, item_assignees, item_comments, item_criteria, item_numbers, item_questions, item_readiness,
    item_relations, item_waits, milestones, model_calls, only_public_items, open_changes, people, plan_rounds, plan_versions, plans, product_looks,
    promotions, recorded_activities, repositories, requests, role_bindings, role_models, row_checks, row_places, run_classifications, run_controls,
    run_ends, run_holds, run_manifests, run_messages, run_notes, run_results, run_waits, runs, step_inputs, steps, tool_calls, tools,
    unattended_permissions, work_items
    TO tada_orchestrator_worker;
GRANT INSERT ON
    actors, agent_events, agent_runs, artifacts, backlogs, definition_versions, failure_checks, gate_results, hello_runs, item_assignees,
    item_comments, item_criteria, item_numbers, item_questions, item_relations, item_waits, people, plan_rounds, plan_versions, plans,
    recorded_activities, repositories, row_checks, run_classifications, run_manifests, run_waits, runs, step_inputs, steps, work_items
    TO tada_orchestrator_worker;
GRANT INSERT (type, service, person_id, repository_id, work_item_id, run_id, data) ON events TO tada_orchestrator_worker;
GRANT INSERT (repository_id, item_id, request_id, milestone_id, field, before, after, actor_id) ON backlog_history TO tada_orchestrator_worker;
GRANT DELETE ON agent_events, item_assignees, item_criteria, item_relations, item_waits, recorded_activities, run_holds, run_messages TO tada_orchestrator_worker;
GRANT UPDATE (
    position, event_count, sandbox_created_at, interrupt_requested_at, reason, detail, patch_artifact_id, ended_at, progress_at, output_file,
    output_tool, ended_with, for_pause
) ON agent_runs TO tada_orchestrator_worker;
GRANT UPDATE (repository_id) ON backlogs TO tada_orchestrator_worker;
GRANT UPDATE (rules_sha256, checked_at, asked_at, question_run_id, problem) ON failure_checks TO tada_orchestrator_worker;
GRANT UPDATE (text, met) ON item_criteria TO tada_orchestrator_worker;
GRANT UPDATE (answer, answered_by, answered_at) ON item_questions TO tada_orchestrator_worker;
GRANT UPDATE (login) ON people TO tada_orchestrator_worker;
GRANT UPDATE (faults_after, outcome, outcome_reason, ended_at) ON plan_rounds TO tada_orchestrator_worker;
GRANT UPDATE (specification, not_covered, noted, faults, head) ON plans TO tada_orchestrator_worker;
GRANT UPDATE (staging_name, paused_at, paused_reason, failures_count_from, start_settings) ON repositories TO tada_orchestrator_worker;
GRANT UPDATE (status, reason, ended_at) ON row_checks TO tada_orchestrator_worker;
GRANT UPDATE (
    run_cost_microeuro, unusual_cost_microeuro, day_cost_microeuro, runs_at_once, step_limit, try_seconds, quiet_seconds, run_seconds, lost_seconds,
    failures_in_a_row, paused_at, paused_reason
) ON run_controls TO tada_orchestrator_worker;
GRANT UPDATE (signalled_at) ON run_holds TO tada_orchestrator_worker;
GRANT UPDATE (delivered_at) ON run_messages TO tada_orchestrator_worker;
GRANT UPDATE (resumed_at, moved) ON run_waits TO tada_orchestrator_worker;
GRANT UPDATE (
    status, base_commit, cost_limit_microeuro, end_reason, ended_at, staging_commit, staging_tree, admitted_at, deadline, transcript_deleted_at,
    pull_packages, end_kind, review, requirements
) ON runs TO tada_orchestrator_worker;
GRANT UPDATE (status, end_reason, ended_at, untrusted, cost_limit_microeuro, call_limit, only_plan) ON steps TO tada_orchestrator_worker;
GRANT UPDATE (arguments) ON tool_calls TO tada_orchestrator_worker;
GRANT UPDATE (
    type, state, title, body, updated_at, parent_id, milestone_id, for_person, labels, priority, rank, due_date, plan, notes, final_summary,
    "references", documentation, decisions, changed_files, decline_reason, taken_by, taken_at, released_at, released_by, release_type, release_mode,
    planned, public
) ON work_items TO tada_orchestrator_worker;
GRANT EXECUTE ON FUNCTION delete_expired_run(uuid), deleted_runs(uuid[]) TO tada_orchestrator_worker;

-- Pull requests: promotions, the row and what became of a change. It reads
-- approvals and gate results, and can write neither.
GRANT SELECT ON
    actors, approvals, artifacts, backlogs, events, gate_results, item_assignees, item_comments, item_criteria, item_pull_watch, item_pulls,
    item_questions, item_relations, item_waits, milestones, model_calls, only_public_items, open_changes, outcome_metrics, outcome_signals,
    outcome_watch, people, product_looks, promotions, repositories, requests, row_checks, row_places, run_controls, run_manifests, run_notes, runs,
    steps, unattended_permissions, work_items
    TO tada_integrations;
GRANT INSERT ON
    actors, item_assignees, item_comments, item_criteria, item_pull_watch, item_pulls, item_questions, item_relations, item_waits, outcome_metrics,
    outcome_signals, outcome_watch, product_looks, promotions, row_places
    TO tada_integrations;
GRANT INSERT (type, service, person_id, repository_id, work_item_id, run_id, data) ON events TO tada_integrations;
GRANT INSERT (repository_id, item_id, request_id, milestone_id, field, before, after, actor_id) ON backlog_history TO tada_integrations;
GRANT DELETE ON item_assignees, item_criteria, item_relations, item_waits, promotions, row_places TO tada_integrations;
GRANT UPDATE (repository_id) ON backlogs TO tada_integrations;
GRANT UPDATE (text, met) ON item_criteria TO tada_integrations;
GRANT UPDATE (pulls_until, watched_at) ON item_pull_watch TO tada_integrations;
GRANT UPDATE (result) ON item_pulls TO tada_integrations;
GRANT UPDATE (answer, answered_by, answered_at) ON item_questions TO tada_integrations;
GRANT UPDATE (reverted_at, revert_event_id, blamed_at, blame_event_id, code_edited, updated_at) ON outcome_metrics TO tada_integrations;
GRANT UPDATE (link, link_reason, promotion_id) ON outcome_signals TO tada_integrations;
GRANT UPDATE (main_commit, pulls_until, watched_at) ON outcome_watch TO tada_integrations;
GRANT UPDATE (looked_at, private, rules_changed_at, obstacles, failure, failed_at) ON product_looks TO tada_integrations;
GRANT UPDATE (status, pull_request_number, merge_commits, merged_at) ON promotions TO tada_integrations;
GRANT UPDATE (side_by_side_at) ON repositories TO tada_integrations;
GRANT UPDATE (position, state, reason, base_commit, base_tree, commit_hash, tree_hash, changed_at) ON row_places TO tada_integrations;
GRANT UPDATE (approved_sha256, approved_by, approved_at) ON run_notes TO tada_integrations;
GRANT UPDATE (withdrawn_at, withdrawn_reason) ON runs TO tada_integrations;
GRANT UPDATE (
    type, state, title, body, updated_at, parent_id, milestone_id, for_person, labels, priority, rank, due_date, plan, notes, final_summary,
    "references", documentation, decisions, changed_files, decline_reason, released_at, released_by, release_type, release_mode, public
) ON work_items TO tada_integrations;

-- What an agent may do in the backlog. It cannot see sessions, tokens or transcripts.
GRANT SELECT ON
    actors, agent_items, backlog_history, backlogs, item_assignees, item_comments, item_criteria, item_numbers, item_questions, item_relations,
    item_waits, milestones, people, plan_rounds, plans, repositories, requests, run_controls, run_notes, runs, steps, work_items
    TO tada_backlog_tools;
GRANT INSERT ON
    actors, item_assignees, item_comments, item_criteria, item_numbers, item_questions, item_relations, item_waits, plans, requests, run_notes,
    work_items
    TO tada_backlog_tools;
GRANT INSERT (type, service, person_id, repository_id, work_item_id, run_id, data) ON events TO tada_backlog_tools;
GRANT INSERT (repository_id, item_id, request_id, milestone_id, field, before, after, actor_id) ON backlog_history TO tada_backlog_tools;
GRANT DELETE ON item_assignees, item_criteria, item_relations, item_waits TO tada_backlog_tools;
GRANT UPDATE (repository_id) ON backlogs TO tada_backlog_tools;
GRANT UPDATE (text, met) ON item_criteria TO tada_backlog_tools;
GRANT UPDATE (answer, answered_by, answered_at) ON item_questions TO tada_backlog_tools;
GRANT UPDATE (faults_after, outcome, outcome_reason, ended_at) ON plan_rounds TO tada_backlog_tools;
GRANT UPDATE (specification, not_covered, noted, faults, head) ON plans TO tada_backlog_tools;
GRANT UPDATE (widens) ON requests TO tada_backlog_tools;
GRANT UPDATE (one) ON run_controls TO tada_backlog_tools;
GRANT UPDATE (done, decided, not_checked, written_at) ON run_notes TO tada_backlog_tools;
GRANT UPDATE (status, end_reason, ended_at, end_kind) ON runs TO tada_backlog_tools;
GRANT UPDATE (status, end_reason, ended_at) ON steps TO tada_backlog_tools;
GRANT UPDATE (
    type, state, title, body, updated_at, parent_id, milestone_id, for_person, labels, priority, rank, due_date, plan, notes, final_summary,
    "references", documentation, decisions, changed_files, decline_reason, released_at, released_by, release_type, release_mode, planned, public
) ON work_items TO tada_backlog_tools;

-- Tools and their calls. It offers a tool, and cannot approve one.
GRANT SELECT ON repositories, runs, steps, tool_calls, tool_definitions, tools, work_items TO tada_mcp_gateway;
GRANT INSERT ON tool_calls, tool_definitions, tools TO tada_mcp_gateway;
GRANT INSERT (type, service, person_id, repository_id, work_item_id, run_id, data) ON events TO tada_mcp_gateway;
GRANT UPDATE (id) ON runs TO tada_mcp_gateway;
GRANT UPDATE (status, reason, result_bytes, flags, ended_at) ON tool_calls TO tada_mcp_gateway;
GRANT UPDATE (offered_id, offered_at) ON tools TO tada_mcp_gateway;

-- Calls to models and what they cost.
GRANT SELECT ON failure_checks, model_calls, recorded_activities, repositories, runs, steps, work_items TO tada_model_gateway;
GRANT INSERT ON model_calls, recorded_activities TO tada_model_gateway;
GRANT UPDATE (
    status, error, retries, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cost_microeuro, ended_at, stop_reason
) ON model_calls TO tada_model_gateway;
GRANT UPDATE (id) ON runs TO tada_model_gateway;

-- +goose Down
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM tada_api, tada_orchestrator_worker, tada_integrations, tada_backlog_tools, tada_mcp_gateway, tada_model_gateway;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA public FROM tada_api, tada_orchestrator_worker, tada_integrations, tada_backlog_tools, tada_mcp_gateway, tada_model_gateway;
REVOKE USAGE ON SCHEMA public FROM tada_api, tada_orchestrator_worker, tada_integrations, tada_backlog_tools, tada_mcp_gateway, tada_model_gateway;
GRANT USAGE ON SCHEMA public TO tada_service;
ALTER DEFAULT PRIVILEGES FOR ROLE tada_migrator IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO tada_service;
GRANT SELECT, INSERT ON
    actors, approvals, artifacts, definition_versions, gate_results, item_comments, item_numbers, plan_versions, run_classifications, run_manifests,
    step_inputs, tool_definitions
    TO tada_service;
GRANT SELECT, INSERT, UPDATE, DELETE ON
    agent_events, agent_runs, assistant_tokens, failure_checks, hello_runs, item_assignees, item_criteria, item_pull_watch, item_pulls,
    item_questions, item_relations, item_waits, model_calls, outcome_metrics, outcome_signals, outcome_watch, people, plan_assumptions, plan_rounds,
    plans, product_looks, promotions, recorded_activities, repositories, role_bindings, role_models, row_checks, row_places, run_holds, run_messages,
    run_notes, run_waits, runs, sessions, steps, tool_calls, tools, unattended_permissions
    TO tada_service;
GRANT SELECT ON
    agent_items, backlog_history, data_rules, events, failure_classes, item_readiness, only_public_items, open_changes, run_classes, run_ends,
    run_results
    TO tada_service;
GRANT SELECT, INSERT, UPDATE ON backlogs, milestones, requests, work_items TO tada_service;
GRANT SELECT, UPDATE ON run_controls TO tada_service;
GRANT INSERT (repository_id, item_id, request_id, milestone_id, field, before, after, actor_id, occurred_at, imported) ON backlog_history TO tada_service;
GRANT INSERT (type, service, person_id, repository_id, work_item_id, run_id, data) ON events TO tada_service;
GRANT EXECUTE ON FUNCTION delete_expired_run(uuid), delete_work_item(uuid,uuid,text), deleted_runs(uuid[]) TO tada_service;
