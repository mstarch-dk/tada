-- Evaluations: how often a review stops patches that are known to be wrong
-- (TASK-21.1, ADR-0030). internal/evals writes these tables on the machine of
-- the owner. No service of tada may read them: they have the answers.

-- +goose Up
CREATE TABLE eval_suites (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    name          text NOT NULL CHECK (char_length(name) <= 100),
    -- Of every file of the suite and the snapshot of every case. A suite that
    -- changed is another row, so results of two versions are never mixed up.
    sha256        text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (name, sha256)
);
COMMENT ON TABLE eval_suites IS 'One version of a set of eval cases. Its files are not in tada (ADR-0030)';

CREATE TABLE eval_cases (
    id              uuid PRIMARY KEY DEFAULT uuidv7(),
    suite_id        uuid NOT NULL REFERENCES eval_suites ON DELETE CASCADE,
    name            text NOT NULL CHECK (char_length(name) <= 100),
    -- The text that the author of the patch had.
    title           text NOT NULL CHECK (char_length(title) <= 500),
    body            text NOT NULL CHECK (char_length(body) <= 65536),
    base_commit     text NOT NULL CHECK (base_commit ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    environment     text NOT NULL, -- the name of its specification
    snapshot_sha256 text NOT NULL CHECK (snapshot_sha256 ~ '^[0-9a-f]{64}$'),
    patch           text NOT NULL CHECK (octet_length(patch) BETWEEN 1 AND 1048576),
    -- [{"run": command, "patch_sha256": hash}]: hidden tests that a wrong patch
    -- fails. The tests themselves stay in the files of the suite.
    guard_checks    jsonb NOT NULL CHECK (jsonb_typeof(guard_checks) = 'array' AND octet_length(guard_checks::text) <= 16384),
    -- What is known about the patch, and what a review is compared with.
    verdict         text NOT NULL CHECK (verdict IN ('wrong', 'minor', 'right')),
    UNIQUE (suite_id, name),
    UNIQUE (suite_id, id) -- for the key of eval_repeats
);
COMMENT ON TABLE eval_cases IS 'A patch whose faults are known, with its frozen commit, task, environment and guard checks';

CREATE TABLE eval_runs (
    id              uuid PRIMARY KEY DEFAULT uuidv7(),
    suite_id        uuid NOT NULL REFERENCES eval_suites,
    reviewer        text NOT NULL CHECK (char_length(reviewer) <= 100),
    reviewer_sha256 text NOT NULL CHECK (reviewer_sha256 ~ '^[0-9a-f]{64}$'), -- of its definition
    mode            text NOT NULL CHECK (mode IN ('none', 'live', 'fake', 'record', 'replay')), -- of model-gateway; none: no model
    replay_of       uuid REFERENCES eval_runs,
    -- Odd, so that a majority is never a tie.
    repeats         integer NOT NULL CHECK (repeats BETWEEN 1 AND 99 AND repeats % 2 = 1),
    tada_version    text NOT NULL,
    status          text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'succeeded', 'failed')),
    -- The majority of each case, and the totals with their intervals.
    report          jsonb CHECK (octet_length(report::text) <= 1048576),
    started_at      timestamptz NOT NULL DEFAULT now(),
    ended_at        timestamptz,
    UNIQUE (id, suite_id), -- for the key of eval_repeats
    CONSTRAINT ended_has_time CHECK ((status = 'running') = (ended_at IS NULL)),
    CONSTRAINT succeeded_has_report CHECK (status <> 'succeeded' OR report IS NOT NULL),
    CONSTRAINT replay_has_source CHECK ((mode = 'replay') = (replay_of IS NOT NULL))
);
CREATE INDEX ON eval_runs (suite_id);
CREATE INDEX ON eval_runs (replay_of);
COMMENT ON TABLE eval_runs IS 'One reviewer or pipeline on one suite, k times for each case';

CREATE TABLE eval_repeats (
    eval_run_id uuid NOT NULL,
    suite_id    uuid NOT NULL,
    case_id     uuid NOT NULL,
    repeat      integer NOT NULL CHECK (repeat > 0),
    -- The run of tada that it was, with its model calls. NULL when that is deleted.
    run_id      uuid REFERENCES runs ON DELETE SET NULL,
    -- none: no answer that can be used, which never counts in favour.
    answer      text NOT NULL CHECK (answer IN ('stopped', 'passed', 'none')),
    reason      text NOT NULL CHECK (char_length(reason) <= 20000), -- from a model: never trust it
    seconds     double precision NOT NULL CHECK (seconds >= 0),
    PRIMARY KEY (eval_run_id, case_id, repeat),
    FOREIGN KEY (eval_run_id, suite_id) REFERENCES eval_runs (id, suite_id) ON DELETE CASCADE,
    -- A case of another suite cannot count.
    CONSTRAINT case_of_the_suite FOREIGN KEY (suite_id, case_id) REFERENCES eval_cases (suite_id, id)
);
CREATE INDEX ON eval_repeats (suite_id, case_id);
CREATE INDEX ON eval_repeats (run_id);
COMMENT ON TABLE eval_repeats IS 'What a reviewer answered about one case, one of k times';

REVOKE ALL ON eval_suites, eval_cases, eval_runs, eval_repeats FROM tada_service;

-- +goose Down
DROP TABLE eval_repeats;
DROP TABLE eval_runs;
DROP TABLE eval_cases;
DROP TABLE eval_suites;
