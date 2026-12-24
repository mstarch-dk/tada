-- Why runs fail, and what failed (TASK-21.22). A failure of tada or of a
-- provider must not count against a model, and an end that is no failure must
-- not look like one.

-- +goose Up
CREATE TABLE failure_classes (
    name  text PRIMARY KEY CHECK (name ~ '^[a-z][a-z_]{2,39}$'),
    cause text NOT NULL CHECK (cause IN ('model', 'item', 'tada', 'provider', 'environment')),
    about text NOT NULL CHECK (char_length(about) BETWEEN 1 AND 500) -- for a person who chooses, and for a model
);
COMMENT ON TABLE failure_classes IS 'The kinds of failure of a run, and whose cause each one is';
INSERT INTO failure_classes (name, cause, about) VALUES
    ('spec_ambiguity', 'item', 'The work item was unclear, contradicted itself or left out a decision, so the agent had to guess.'),
    ('wrong_approach', 'model', 'The item was clear, but the agent understood the problem wrongly or chose a solution that cannot work.'),
    ('missing_context', 'tada', 'The agent did not get something that it needed to know and could not find, such as a rule of the project or an earlier decision.'),
    ('environment_failure', 'environment', 'A tool, a service or the environment of the repository did not work: its image, its memory, its network or a check that fails without the change too.'),
    ('flaky_test', 'environment', 'A test of the repository sometimes passes and sometimes fails on the same code.'),
    ('gate_too_strict', 'tada', 'The change was good, and a gate of tada refused it.'),
    ('gate_too_lenient', 'tada', 'The change was bad, and no gate of tada stopped it.'),
    ('reviewer_miss', 'model', 'The reviewer did not see a real mistake, or reported one that is none. It counts for the model of the reviewer.'),
    ('model_error', 'model', 'The approach was right, but the agent made mistakes in the work: wrong code, a missing test, a refused file, or it stopped in the middle.'),
    ('budget_timeout', 'model', 'The agent reached its limit of time, steps or money before it was done.'),
    ('provider_outage', 'provider', 'The provider of the model did not answer, answered with an error of its own, or had no capacity.'),
    ('tada_error', 'tada', 'tada itself failed or could not go on: a defect, a missing setting or key, or another change that was faster.');
-- A new class or another cause is a decision, so it comes with a migration.
REVOKE INSERT, UPDATE, DELETE ON failure_classes FROM tada_service;

CREATE TABLE run_classifications (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    run_id     uuid NOT NULL REFERENCES runs ON DELETE CASCADE,
    class      text NOT NULL REFERENCES failure_classes,
    source     text NOT NULL CHECK (source IN ('rule', 'model', 'person')),
    -- The step of the agent for whose model the failure counts. NULL: no agent worked.
    step_id    uuid REFERENCES steps ON DELETE CASCADE,
    rule       text CHECK (rule <> ''), -- its name in internal/failures
    model      text CHECK (model <> ''), -- that proposed the class
    person_id  uuid REFERENCES people,
    reason     text NOT NULL DEFAULT '' CHECK (char_length(reason) <= 2000),
    to_check   boolean NOT NULL DEFAULT false, -- a person should look at it
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT source_is_named CHECK (
        (source = 'rule') = (rule IS NOT NULL) AND (source = 'model') = (model IS NOT NULL) AND (source = 'person') = (person_id IS NOT NULL)),
    CONSTRAINT person_is_not_checked CHECK (source <> 'person' OR NOT to_check)
);
-- A rule or a model says it once. A person can change their mind, and the last word counts.
CREATE UNIQUE INDEX one_class_from_tada ON run_classifications (run_id) WHERE source <> 'person';
CREATE INDEX ON run_classifications (run_id);
CREATE INDEX ON run_classifications (step_id);
COMMENT ON TABLE run_classifications IS 'The class of a failed run: from a rule, proposed by a model, or said by a person';
REVOKE UPDATE, DELETE ON run_classifications FROM tada_service;

CREATE TABLE failure_checks (
    run_id          uuid PRIMARY KEY REFERENCES runs ON DELETE CASCADE,
    rules_sha256    text NOT NULL CHECK (rules_sha256 ~ '^[0-9a-f]{64}$'), -- the rules that found no class
    checked_at      timestamptz NOT NULL DEFAULT now(),
    asked_at        timestamptz, -- a model was asked, which happens once
    question_run_id uuid REFERENCES runs ON DELETE SET NULL, -- has the cost
    problem         text CHECK (char_length(problem) <= 2000), -- why the model proposed nothing
    CONSTRAINT problem_after_question CHECK (asked_at IS NOT NULL OR problem IS NULL)
);
CREATE INDEX ON failure_checks (question_run_id);
COMMENT ON TABLE failure_checks IS 'Failed runs for which no rule had a class, and whether a model was asked';

-- Why a run ended without a change although nothing failed.
ALTER TABLE runs
    ADD COLUMN end_kind text CHECK (end_kind IN ('question', 'split', 'not_needed', 'draft')),
    ADD CONSTRAINT end_kind_is_no_failure CHECK (end_kind IS NULL OR status IN ('succeeded', 'stopped'));
UPDATE runs SET end_kind = 'question' WHERE status = 'stopped' AND end_reason ~ '^it needs an answer to request [0-9]+$';

-- What came of each run that has ended. Runs of evaluations and of the
-- classifier are in repositories without a slash, and are left out.
CREATE VIEW run_results AS
SELECT r.id AS run_id, w.repository_id, r.ended_at,
       CASE
           WHEN r.end_kind IS NOT NULL THEN r.end_kind
           WHEN r.status = 'stopped' THEN 'stopped'
           -- A person interrupted the last agent, so the run says nothing about anybody.
           WHEN r.status = 'failed' AND (
               SELECT a.reason = 'interrupted' FROM agent_runs a JOIN steps s ON s.id = a.step_id
               WHERE s.run_id = r.id ORDER BY s.started_at DESC, s.id DESC LIMIT 1) THEN 'stopped'
           WHEN r.status = 'failed' THEN 'failed'
           WHEN r.settings->>'pipeline' IN ('planner', 'rework') THEN 'plan'
           ELSE 'change'
       END AS result
FROM runs r
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
WHERE r.ended_at IS NOT NULL AND p.staging_name LIKE '%/%';
REVOKE INSERT, UPDATE, DELETE ON run_results FROM tada_service;

-- The class that counts for each run: the last word of a person, or else that of
-- tada. A proposal of a model that frees a model of the blame is not settled
-- until a person has said the same.
CREATE VIEW run_classes AS
SELECT DISTINCT ON (c.run_id) c.run_id, c.class, k.cause, c.source, c.step_id, c.rule, c.model, c.person_id, c.reason, c.to_check, c.created_at,
       (c.source <> 'model' OR k.cause = 'model') AS settled
FROM run_classifications c
JOIN failure_classes k ON k.name = c.class
ORDER BY c.run_id, c.source = 'person' DESC, c.created_at DESC, c.id DESC;
REVOKE INSERT, UPDATE, DELETE ON run_classes FROM tada_service;

-- +goose Down
DROP VIEW run_classes;
DROP VIEW run_results;
ALTER TABLE runs DROP CONSTRAINT end_kind_is_no_failure, DROP COLUMN end_kind;
DROP TABLE failure_checks;
DROP TABLE run_classifications;
DROP TABLE failure_classes;
