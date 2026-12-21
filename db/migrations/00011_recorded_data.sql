-- Who may read recorded data and how long it is kept (TASK-3, ADR-0027).

-- +goose Up
CREATE TABLE data_rules (
    -- NULL is for every repository without a row of its own.
    repository_id   uuid UNIQUE NULLS NOT DISTINCT REFERENCES repositories,
    transcript_role text NOT NULL DEFAULT 'operator' CHECK (transcript_role IN ('operator', 'approver', 'admin')),
    transcript_days integer NOT NULL DEFAULT 30 CHECK (transcript_days > 0),
    -- TASK-11 needs the runs of a change for 30 days after its merge, and some
    -- time to notice a revert.
    run_days        integer NOT NULL DEFAULT 180 CHECK (run_days >= 45),
    CONSTRAINT transcripts_go_first CHECK (transcript_days <= run_days)
);
COMMENT ON TABLE data_rules IS 'Who may read the transcripts of a repository, and after how many days transcripts and runs are deleted';
INSERT INTO data_rules DEFAULT VALUES;
-- Otherwise a compromised service could shorten the time and delete evidence.
REVOKE INSERT, UPDATE, DELETE ON data_rules FROM tada_service;

ALTER TABLE runs ADD COLUMN transcript_deleted_at timestamptz;

-- An entry in the audit log stays when its run is deleted. The ids are then only
-- names, because nothing may change the entry.
ALTER TABLE events DROP CONSTRAINT events_run_id_fkey, DROP CONSTRAINT events_work_item_id_fkey;

-- When the data of each run ends. NULL: not yet known.
CREATE VIEW run_ends AS
SELECT r.id AS run_id, w.repository_id, rule.transcript_role, rule.run_days,
       r.ended_at + make_interval(days => rule.transcript_days) AS transcript_until,
       CASE
           WHEN r.ended_at IS NULL THEN NULL
           -- The change still waits in staging, or its pull request is open.
           WHEN r.status = 'succeeded' AND r.staging_tree IS NOT NULL AND r.withdrawn_at IS NULL
               AND NOT EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status = 'merged') THEN NULL
           WHEN EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status IN ('opening', 'open')) THEN NULL
           -- Services cannot change the times of approvals, results and manifests,
           -- so they cannot make a run with evidence look older than it is.
           ELSE greatest(r.ended_at, r.withdrawn_at,
               (SELECT max(greatest(p.created_at, p.merged_at)) FROM promotions p WHERE p.run_id = r.id),
               (SELECT max(a.decided_at) FROM approvals a WHERE a.run_id = r.id),
               (SELECT max(g.created_at) FROM gate_results g JOIN steps s ON s.id = g.step_id WHERE s.run_id = r.id),
               (SELECT max(m.created_at) FROM run_manifests m JOIN steps s ON s.id = m.step_id WHERE s.run_id = r.id)
           ) + make_interval(days => rule.run_days)
       END AS run_until
FROM runs r
JOIN work_items w ON w.id = r.work_item_id
CROSS JOIN LATERAL (
    SELECT * FROM data_rules d WHERE d.repository_id = w.repository_id OR d.repository_id IS NULL
    ORDER BY d.repository_id NULLS LAST LIMIT 1
) rule;
REVOKE INSERT, UPDATE, DELETE ON run_ends FROM tada_service;

-- The only way to delete approvals, gate results and manifests. It has the
-- rights of the owner of the tables, checks the time itself, and adds the entry
-- to the audit log, so a service can neither delete early nor in silence.
-- +goose StatementBegin
CREATE FUNCTION delete_expired_run(expired uuid) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    own_steps uuid[];
BEGIN
    -- Nobody can add an approval or a promotion from here on.
    PERFORM FROM runs WHERE id = expired FOR UPDATE;
    IF NOT EXISTS (SELECT FROM run_ends e WHERE e.run_id = expired AND e.run_until < now()) THEN
        RETURN false;
    END IF;
    INSERT INTO events (type, service, repository_id, work_item_id, run_id, data)
    SELECT 'run.deleted', 'orchestrator-worker', w.repository_id, w.id, r.id,
           jsonb_build_object('ended_at', r.ended_at, 'status', r.status, 'kept_until', e.run_until, 'days', e.run_days)
    FROM runs r JOIN work_items w ON w.id = r.work_item_id JOIN run_ends e ON e.run_id = r.id
    WHERE r.id = expired;

    own_steps := ARRAY(SELECT id FROM steps WHERE run_id = expired);
    DELETE FROM outcome_metrics WHERE promotion_id IN (SELECT id FROM promotions WHERE run_id = expired);
    DELETE FROM promotions WHERE run_id = expired;
    DELETE FROM approvals WHERE run_id = expired;
    DELETE FROM gate_results WHERE step_id = ANY (own_steps);
    DELETE FROM agent_events WHERE step_id = ANY (own_steps);
    DELETE FROM agent_runs WHERE step_id = ANY (own_steps);
    DELETE FROM recorded_activities WHERE step_id = ANY (own_steps);
    DELETE FROM artifacts WHERE step_id = ANY (own_steps);
    DELETE FROM model_calls WHERE step_id = ANY (own_steps);
    DELETE FROM run_manifests WHERE step_id = ANY (own_steps);
    DELETE FROM steps WHERE run_id = expired;
    DELETE FROM runs WHERE id = expired;
    RETURN true;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION delete_expired_run(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION delete_expired_run(uuid) TO tada_service;

-- +goose Down
DROP FUNCTION delete_expired_run(uuid);
DROP VIEW run_ends;
-- Not for the entries whose run is deleted already.
ALTER TABLE events
    ADD CONSTRAINT events_run_id_fkey FOREIGN KEY (run_id) REFERENCES runs NOT VALID,
    ADD CONSTRAINT events_work_item_id_fkey FOREIGN KEY (work_item_id) REFERENCES work_items NOT VALID;
ALTER TABLE runs DROP COLUMN transcript_deleted_at;
DROP TABLE data_rules;
