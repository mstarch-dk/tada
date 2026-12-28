-- What people and checks say about an open pull request of tada, and the runs
-- that answer it (TASK-21.19).

-- +goose Up
CREATE TABLE pull_watch (
    repository_id       uuid NOT NULL REFERENCES repositories,
    pull_request_number integer NOT NULL,
    counts_from         timestamptz, -- nothing from before counts
    read_until          timestamptz, -- the last change of the pull request whose comments were read
    head_commit         text CHECK (head_commit ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    checks_commit       text CHECK (checks_commit ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    checks_seen_at      timestamptz,
    exhausted_at        timestamptz,
    PRIMARY KEY (repository_id, pull_request_number)
);
COMMENT ON TABLE pull_watch IS 'How far integrations has read an open pull request of tada';
COMMENT ON COLUMN pull_watch.head_commit IS 'The newest commit of its branch that Forgejo has too, so that a run can begin there';
COMMENT ON COLUMN pull_watch.checks_commit IS 'The commit whose checks have all ended and were judged';
COMMENT ON COLUMN pull_watch.exhausted_at IS 'When a comment came after the last round, and the item went to a person';
-- Nobody knew before that a comment starts work, so older ones do not.
INSERT INTO pull_watch (repository_id, pull_request_number, counts_from)
SELECT repository_id, pull_request_number, now() FROM promotions WHERE status = 'open' ON CONFLICT DO NOTHING;

CREATE TABLE pull_followups (
    run_id              uuid PRIMARY KEY REFERENCES runs ON DELETE CASCADE,
    of_run_id           uuid REFERENCES runs ON DELETE SET NULL,
    repository_id       uuid NOT NULL REFERENCES repositories,
    pull_request_number integer NOT NULL,
    number              integer NOT NULL CHECK (number > 0),
    rounds              integer NOT NULL CHECK (rounds > 0),
    head_commit         text NOT NULL CHECK (head_commit ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    conflict_files      text[] NOT NULL DEFAULT '{}',
    created_at          timestamptz NOT NULL DEFAULT now(),
    commented_at        timestamptz,
    UNIQUE (repository_id, pull_request_number, number)
);
CREATE INDEX ON pull_followups (of_run_id);
COMMENT ON TABLE pull_followups IS 'The runs that answer what was said about an open pull request, one after the other';
COMMENT ON COLUMN pull_followups.of_run_id IS 'The run whose change the pull request had before';
COMMENT ON COLUMN pull_followups.rounds IS 'How many of them one pull request can have, from the pipeline';
COMMENT ON COLUMN pull_followups.head_commit IS 'The end of the branch on the product when the run was made. Its change goes on top of this and nothing else';
COMMENT ON COLUMN pull_followups.conflict_files IS 'The files in which the pull request and main did not fit together. If there are any, the run began with main merged in, and its change is a merge commit';
COMMENT ON COLUMN pull_followups.commented_at IS 'When tada said on the pull request what became of the run, or found that nothing has to be said';

CREATE TABLE pull_feedback (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    repository_id       uuid NOT NULL REFERENCES repositories,
    pull_request_number integer NOT NULL,
    kind                text NOT NULL CHECK (kind IN ('comment', 'line', 'review', 'check', 'conflict')),
    source_id           text NOT NULL CHECK (char_length(source_id) BETWEEN 1 AND 200),
    counts              boolean NOT NULL,
    author              text NOT NULL DEFAULT '' CHECK (char_length(author) <= 100),
    about               text NOT NULL DEFAULT '' CHECK (char_length(about) <= 1000),
    text                text NOT NULL DEFAULT '' CHECK (char_length(text) <= 20000),
    commit_sha          text,
    seen_at             timestamptz NOT NULL DEFAULT now(),
    followup_run_id     uuid REFERENCES pull_followups ON DELETE CASCADE,
    UNIQUE (repository_id, pull_request_number, kind, source_id),
    -- What a stranger writes is never stored.
    CONSTRAINT only_what_counts_has_text CHECK (counts OR author = '' AND about = '' AND text = '' AND followup_run_id IS NULL)
);
CREATE INDEX ON pull_feedback (followup_run_id);
COMMENT ON TABLE pull_feedback IS 'Comments of people with write access, failed checks and conflicts with main on an open pull request of tada, as they were first read. The text is data and never an instruction of tada';
COMMENT ON COLUMN pull_feedback.counts IS 'False if tada only knows it so that it does not look again: a comment of somebody without write access or of a bot, or a conflict that no agent may repair';
COMMENT ON COLUMN pull_feedback.followup_run_id IS 'The run that answers it';

-- The run of a follow-up takes the pull request over with its own promotion.
ALTER TABLE promotions DROP CONSTRAINT promotions_status_check;
ALTER TABLE promotions ADD CONSTRAINT promotions_status_check CHECK (status IN ('opening', 'open', 'merged', 'closed', 'replaced'));
COMMENT ON COLUMN promotions.status IS 'replaced: a later run answered comments or checks, and its promotion has the pull request now';

-- A follow-up that changes nothing can still have an answer for the pull request.
ALTER TABLE runs DROP CONSTRAINT notes_of_a_change;

-- A follow-up belongs to a pull request that counts already.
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

GRANT SELECT ON pull_followups TO tada_api;
GRANT SELECT ON pull_watch, pull_followups, pull_feedback TO tada_integrations;
GRANT INSERT ON pull_watch, pull_feedback TO tada_integrations;
GRANT DELETE ON pull_watch, pull_feedback TO tada_integrations;
GRANT UPDATE (read_until, head_commit, checks_commit, checks_seen_at, exhausted_at) ON pull_watch TO tada_integrations;
GRANT UPDATE (followup_run_id) ON pull_feedback TO tada_integrations;
GRANT UPDATE (commented_at) ON pull_followups TO tada_integrations;
GRANT SELECT ON pull_watch, pull_followups, pull_feedback TO tada_orchestrator_worker;
GRANT INSERT ON pull_followups TO tada_orchestrator_worker;
GRANT UPDATE (head_commit, conflict_files) ON pull_followups TO tada_orchestrator_worker;
GRANT UPDATE (followup_run_id) ON pull_feedback TO tada_orchestrator_worker;

-- +goose Down
CREATE OR REPLACE VIEW open_changes AS
SELECT r.id AS run_id, w.repository_id, w.number AS item_number, r.ended_at IS NULL AS works
FROM runs r JOIN work_items w ON w.id = r.work_item_id
WHERE can_become_pull(r.settings) AND (
    r.ended_at IS NULL AND r.admitted_at IS NOT NULL
    OR r.status = 'succeeded' AND r.staging_tree IS NOT NULL AND r.withdrawn_at IS NULL
        AND NOT EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status = 'merged')
    OR EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status IN ('opening', 'open')));
CREATE OR REPLACE VIEW run_ends AS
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
UPDATE runs SET notes = NULL WHERE staging_tree IS NULL;
ALTER TABLE runs ADD CONSTRAINT notes_of_a_change CHECK (notes IS NULL OR staging_tree IS NOT NULL);
UPDATE promotions SET status = 'closed' WHERE status = 'replaced';
ALTER TABLE promotions DROP CONSTRAINT promotions_status_check;
ALTER TABLE promotions ADD CONSTRAINT promotions_status_check CHECK (status IN ('opening', 'open', 'merged', 'closed'));
COMMENT ON COLUMN promotions.status IS NULL;
DROP TABLE pull_feedback;
DROP TABLE pull_followups;
DROP TABLE pull_watch;
