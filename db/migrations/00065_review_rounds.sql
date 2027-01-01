-- A review of a change that waits for a decision, and who may ask for one
-- (TASK-21.39, ADR-0039).

-- +goose Up
ALTER TABLE run_controls ADD COLUMN review_askers text NOT NULL DEFAULT 'person' CHECK (review_askers IN ('person', 'assistant'));
COMMENT ON COLUMN run_controls.review_askers IS 'Who may ask for a review where neither the item nor its repository says it: only a person, or also their assistant';

ALTER TABLE backlogs ADD COLUMN review_askers text CHECK (review_askers IN ('person', 'assistant')),
    ADD COLUMN review_asker_rules jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(review_asker_rules) = 'array' AND length(review_asker_rules::text) <= 5000);
COMMENT ON COLUMN backlogs.review_askers IS 'Who may ask for a review here. NULL: as in the installation';
COMMENT ON COLUMN backlogs.review_asker_rules IS 'The same for a type of work: [{"type", "askers"}]. It wins over review_askers';

ALTER TABLE work_items ADD COLUMN review_askers text CHECK (review_askers IN ('person', 'assistant'));
COMMENT ON COLUMN work_items.review_askers IS 'What a person chose for this item. It wins over the repository. NULL: nobody chose';

CREATE TABLE review_rounds (
    run_id       uuid PRIMARY KEY REFERENCES runs ON DELETE CASCADE,
    of_run_id    uuid REFERENCES runs ON DELETE SET NULL,
    first_run_id uuid NOT NULL,
    number       integer NOT NULL CHECK (number BETWEEN 1 AND 2),
    head_commit  text NOT NULL CHECK (head_commit ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    asked_by     uuid NOT NULL REFERENCES people,
    assistant    text CHECK (char_length(assistant) BETWEEN 1 AND 100),
    created_at   timestamptz NOT NULL DEFAULT now(),
    replaced_at  timestamptz,
    UNIQUE (first_run_id, number)
);
CREATE INDEX ON review_rounds (of_run_id);
COMMENT ON TABLE review_rounds IS 'Runs that begin with a change that waited for a decision, because somebody asked for a review of it. Their change always waits for a person';
COMMENT ON COLUMN review_rounds.of_run_id IS 'The run whose change it began with';
COMMENT ON COLUMN review_rounds.first_run_id IS 'The run that made the change first. All rounds of one change have the same one, which can be deleted';
COMMENT ON COLUMN review_rounds.head_commit IS 'The change as it was when somebody asked';
COMMENT ON COLUMN review_rounds.assistant IS 'The name of the assistant that asked for the person. NULL: the person did';
COMMENT ON COLUMN review_rounds.replaced_at IS 'When the change of this run took the place of the one of of_run_id';

-- While a round works, the change that it began with still has its place.
CREATE OR REPLACE VIEW open_changes AS
SELECT r.id AS run_id, w.repository_id, w.number AS item_number, r.ended_at IS NULL AS works
FROM runs r JOIN work_items w ON w.id = r.work_item_id
WHERE can_become_pull(r.settings) AND (
    NOT EXISTS (SELECT FROM pull_followups f WHERE f.run_id = r.id) AND (
        r.ended_at IS NULL AND r.admitted_at IS NOT NULL AND NOT EXISTS (SELECT FROM review_rounds d WHERE d.run_id = r.id)
        OR r.status = 'succeeded' AND r.staging_tree IS NOT NULL AND r.withdrawn_at IS NULL
            AND NOT EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status IN ('merged', 'replaced'))
        OR EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status = 'opening'))
    OR EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status = 'open'));

CREATE OR REPLACE VIEW run_ends AS
SELECT r.id AS run_id, w.repository_id, rule.transcript_role, rule.run_days,
       r.ended_at + make_interval(days => rule.transcript_days) AS transcript_until,
       CASE
           WHEN r.ended_at IS NULL THEN NULL
           -- The change still waits in staging, or its pull request is open.
           WHEN r.status = 'succeeded' AND r.staging_tree IS NOT NULL AND r.withdrawn_at IS NULL
               AND NOT EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status IN ('merged', 'replaced')) THEN NULL
           WHEN EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status IN ('opening', 'open')) THEN NULL
           -- Its pull request is still open with the change of another run, which
           -- must not lose what was answered already.
           WHEN EXISTS (SELECT FROM pull_followups f JOIN promotions p ON p.repository_id = f.repository_id AND p.pull_request_number = f.pull_request_number
                        WHERE r.id IN (f.run_id, f.of_run_id) AND p.status = 'open') THEN NULL
           -- A round of a review goes on with this change, or its own still waits.
           WHEN EXISTS (SELECT FROM review_rounds d JOIN runs n ON n.id = d.run_id
                        WHERE r.id IN (d.of_run_id, d.first_run_id) AND (n.ended_at IS NULL OR n.status = 'succeeded' AND n.staging_tree IS NOT NULL AND n.withdrawn_at IS NULL
                            AND NOT EXISTS (SELECT FROM promotions p WHERE p.run_id = n.id AND p.status IN ('merged', 'replaced')))) THEN NULL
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

GRANT SELECT ON review_rounds TO tada_api, tada_orchestrator_worker, tada_integrations;
GRANT INSERT ON review_rounds TO tada_api;
GRANT UPDATE (replaced_at) ON review_rounds TO tada_orchestrator_worker;
GRANT UPDATE (withdrawn_at, withdrawn_reason) ON runs TO tada_orchestrator_worker;
GRANT INSERT ON run_notes TO tada_orchestrator_worker;
GRANT UPDATE (approved_sha256, approved_by, approved_at) ON run_notes TO tada_orchestrator_worker; -- end_approval_of_note
GRANT UPDATE (review_askers) ON run_controls TO tada_api;
GRANT UPDATE (review_askers, review_asker_rules) ON backlogs TO tada_api;
GRANT UPDATE (review_askers) ON work_items TO tada_api;

-- +goose Down
CREATE OR REPLACE VIEW run_ends AS
SELECT r.id AS run_id, w.repository_id, rule.transcript_role, rule.run_days,
       r.ended_at + make_interval(days => rule.transcript_days) AS transcript_until,
       CASE
           WHEN r.ended_at IS NULL THEN NULL
           -- The change still waits in staging, or its pull request is open.
           WHEN r.status = 'succeeded' AND r.staging_tree IS NOT NULL AND r.withdrawn_at IS NULL
               AND NOT EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status IN ('merged', 'replaced')) THEN NULL
           WHEN EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status IN ('opening', 'open')) THEN NULL
           -- Its pull request is still open with the change of another run, which
           -- must not lose what was answered already.
           WHEN EXISTS (SELECT FROM pull_followups f JOIN promotions p ON p.repository_id = f.repository_id AND p.pull_request_number = f.pull_request_number
                        WHERE r.id IN (f.run_id, f.of_run_id) AND p.status = 'open') THEN NULL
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
CREATE OR REPLACE VIEW open_changes AS
SELECT r.id AS run_id, w.repository_id, w.number AS item_number, r.ended_at IS NULL AS works
FROM runs r JOIN work_items w ON w.id = r.work_item_id
WHERE can_become_pull(r.settings) AND (
    NOT EXISTS (SELECT FROM pull_followups f WHERE f.run_id = r.id) AND (
        r.ended_at IS NULL AND r.admitted_at IS NOT NULL
        OR r.status = 'succeeded' AND r.staging_tree IS NOT NULL AND r.withdrawn_at IS NULL
            AND NOT EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status IN ('merged', 'replaced'))
        OR EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status = 'opening'))
    OR EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status = 'open'));
REVOKE UPDATE (withdrawn_at, withdrawn_reason) ON runs FROM tada_orchestrator_worker;
REVOKE INSERT ON run_notes FROM tada_orchestrator_worker;
REVOKE UPDATE (approved_sha256, approved_by, approved_at) ON run_notes FROM tada_orchestrator_worker;
DROP TABLE review_rounds;
ALTER TABLE work_items DROP COLUMN review_askers;
ALTER TABLE backlogs DROP COLUMN review_askers, DROP COLUMN review_asker_rules;
ALTER TABLE run_controls DROP COLUMN review_askers;
