-- The core tables of phase 1. docs/architecture/schema.md shows how they are
-- linked; it is generated from the comments and keys in this file.
--
-- Conventions:
--   * Lists of values are text with a CHECK, because a value of an enum type
--     cannot be removed again.
--   * Contents such as prompts, patches and logs are in object storage. Here is
--     only the key, the hash and the size. Columns that could grow have a limit.
--   * Money is in millionths of a euro. model-gateway converts other currencies.
--   * Git hashes are SHA-1 or SHA-256, in lower case.

-- +goose Up
CREATE TABLE people (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    -- A login is recognised by these two. Names can change owners (ADR-0019).
    issuer     text NOT NULL,
    subject    text NOT NULL,
    login      text NOT NULL, -- only for display
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (issuer, subject)
);
COMMENT ON TABLE people IS 'Who logged in, by the issuer and subject of their login';

CREATE TABLE role_bindings (
    person_id  uuid NOT NULL REFERENCES people,
    role       text NOT NULL CHECK (role IN ('viewer', 'operator', 'approver', 'admin')),
    granted_by uuid REFERENCES people, -- NULL: from the configuration of the deployment
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (person_id, role)
);
COMMENT ON TABLE role_bindings IS 'What a person may do. Without a row: nothing';

CREATE TABLE repositories (
    id                uuid PRIMARY KEY DEFAULT uuidv7(),
    staging_name      text NOT NULL UNIQUE, -- owner/name on Forgejo
    product_name      text NOT NULL UNIQUE, -- owner/name on GitHub
    -- A copy of the decision in platform-config, for model-gateway (ADR-0004).
    data_level        text NOT NULL DEFAULT 'none' CHECK (data_level IN ('none', 'eu', 'standard')),
    data_level_set_by text,
    data_level_set_at timestamptz,
    data_level_reason text,
    created_at        timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT data_level_is_explained CHECK (
        data_level = 'none'
        OR (data_level_set_by IS NOT NULL AND data_level_set_at IS NOT NULL AND data_level_reason IS NOT NULL)
    )
);
COMMENT ON TABLE repositories IS 'A repository on staging and product, and which model providers may see its code';

CREATE TABLE work_items (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    repository_id uuid NOT NULL REFERENCES repositories,
    type          text NOT NULL CHECK (type IN ('bug_fix')), -- phase 1, ADR-0006
    state         text NOT NULL DEFAULT 'draft' CHECK (state IN (
                      'draft', 'needs_info', 'ready', 'in_progress', 'needs_person', 'done', 'declined')),
    title         text NOT NULL CHECK (char_length(title) <= 500),
    body          text NOT NULL CHECK (char_length(body) <= 65536), -- the limit of GitHub
    source_url    text, -- NULL: written in tada
    created_by    uuid NOT NULL REFERENCES people,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON work_items (repository_id, state);
COMMENT ON TABLE work_items IS 'What somebody asked for, and its state';

CREATE TABLE runs (
    id                   uuid PRIMARY KEY DEFAULT uuidv7(),
    work_item_id         uuid NOT NULL REFERENCES work_items,
    status               text NOT NULL DEFAULT 'queued' CHECK (status IN (
                             'queued', 'running', 'waiting', 'succeeded', 'failed', 'stopped')),
    -- The accepted text. Later edits of the work item do not change the run.
    title                text NOT NULL CHECK (char_length(title) <= 500),
    body                 text NOT NULL CHECK (char_length(body) <= 65536),
    base_commit          text NOT NULL CHECK (base_commit ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    cost_limit_microeuro bigint NOT NULL CHECK (cost_limit_microeuro >= 0),
    started_by           uuid NOT NULL REFERENCES people,
    end_reason           text CHECK (char_length(end_reason) <= 2000),
    created_at           timestamptz NOT NULL DEFAULT now(),
    ended_at             timestamptz,
    CONSTRAINT ended_has_time CHECK ((status IN ('succeeded', 'failed', 'stopped')) = (ended_at IS NOT NULL))
);
-- Two runs on one work item would be two agents on one task.
CREATE UNIQUE INDEX one_active_run ON runs (work_item_id) WHERE ended_at IS NULL;
CREATE INDEX ON runs (work_item_id);
COMMENT ON TABLE runs IS 'One way from a work item to a promotion, with its text and cost limit';

CREATE TABLE steps (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    run_id     uuid NOT NULL REFERENCES runs,
    name       text NOT NULL, -- such as implement or gates
    attempt    integer NOT NULL DEFAULT 1 CHECK (attempt > 0),
    status     text NOT NULL DEFAULT 'running' CHECK (status IN (
                   'running', 'succeeded', 'failed', 'stopped')),
    end_reason text CHECK (char_length(end_reason) <= 2000),
    started_at timestamptz NOT NULL DEFAULT now(),
    ended_at   timestamptz,
    UNIQUE (run_id, name, attempt),
    CONSTRAINT ended_has_time CHECK ((status = 'running') = (ended_at IS NULL))
);
COMMENT ON TABLE steps IS 'One attempt at one step of a run. Each new sandbox is a new attempt';

CREATE TABLE run_manifests (
    step_id            uuid PRIMARY KEY REFERENCES steps,
    tada_version       text NOT NULL,
    executor           text NOT NULL,
    executor_version   text NOT NULL,
    model              text NOT NULL,
    gateway_mode       text NOT NULL CHECK (gateway_mode IN ('live', 'fake', 'record', 'replay')),
    data_level         text NOT NULL CHECK (data_level IN ('none', 'eu', 'standard')),
    image_digest       text NOT NULL,
    environment_sha256 text NOT NULL CHECK (environment_sha256 ~ '^[0-9a-f]{64}$'),
    prompt_sha256      text NOT NULL CHECK (prompt_sha256 ~ '^[0-9a-f]{64}$'),
    agents_md_sha256   text CHECK (agents_md_sha256 ~ '^[0-9a-f]{64}$'), -- NULL: the repository has none
    tool_versions      jsonb NOT NULL DEFAULT '{}' CHECK (octet_length(tool_versions::text) <= 16384),
    created_at         timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT level_none_stays_here CHECK (data_level <> 'none' OR gateway_mode IN ('fake', 'replay'))
);
COMMENT ON TABLE run_manifests IS 'Everything that decided how an agent step behaved: versions, model, hashes';

CREATE TABLE model_calls (
    id                 uuid PRIMARY KEY DEFAULT uuidv7(),
    step_id            uuid NOT NULL REFERENCES steps,
    provider           text NOT NULL,
    endpoint           text NOT NULL, -- decides the region, see ADR-0017
    model              text NOT NULL,
    status             text NOT NULL CHECK (status IN ('pending', 'succeeded', 'failed', 'refused')),
    error              text CHECK (char_length(error) <= 2000),
    retries            integer NOT NULL DEFAULT 0 CHECK (retries >= 0),
    input_tokens       bigint NOT NULL DEFAULT 0 CHECK (input_tokens >= 0), -- without the cached ones
    output_tokens      bigint NOT NULL DEFAULT 0 CHECK (output_tokens >= 0),
    cache_read_tokens  bigint NOT NULL DEFAULT 0 CHECK (cache_read_tokens >= 0),
    cache_write_tokens bigint NOT NULL DEFAULT 0 CHECK (cache_write_tokens >= 0),
    cost_microeuro     bigint NOT NULL DEFAULT 0 CHECK (cost_microeuro >= 0),
    settings           jsonb NOT NULL DEFAULT '{}' CHECK (octet_length(settings::text) <= 16384), -- as sent
    started_at         timestamptz NOT NULL DEFAULT now(),
    ended_at           timestamptz,
    CONSTRAINT ended_has_time CHECK ((status = 'pending') = (ended_at IS NULL)),
    CONSTRAINT refused_is_free CHECK (status <> 'refused' OR cost_microeuro = 0)
);
CREATE INDEX ON model_calls (step_id);
COMMENT ON TABLE model_calls IS 'Tokens, cost and settings of each model call, from model-gateway and not from the agent';

CREATE TABLE recorded_activities (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    step_id       uuid NOT NULL REFERENCES steps,
    model_call_id uuid REFERENCES model_calls,
    kind          text NOT NULL CHECK (kind IN ('model_request', 'model_response', 'agent_events')),
    object_key    text NOT NULL UNIQUE,
    sha256        text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    size_bytes    bigint NOT NULL CHECK (size_bytes >= 0),
    created_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT model_kinds_have_a_call CHECK ((kind = 'agent_events') = (model_call_id IS NULL))
);
CREATE INDEX ON recorded_activities (step_id);
CREATE INDEX ON recorded_activities (model_call_id);
COMMENT ON TABLE recorded_activities IS 'Where the redacted prompts, answers and agent events are, for replay and transcripts';

CREATE TABLE artifacts (
    id             uuid PRIMARY KEY DEFAULT uuidv7(),
    step_id        uuid NOT NULL REFERENCES steps,
    type           text NOT NULL, -- such as patch or test_report
    schema_version integer NOT NULL DEFAULT 1 CHECK (schema_version > 0),
    object_key     text NOT NULL UNIQUE,
    sha256         text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    size_bytes     bigint NOT NULL CHECK (size_bytes >= 0),
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON artifacts (step_id);
COMMENT ON TABLE artifacts IS 'What a step produced: patches, reports, evidence. The content is in object storage';

CREATE TABLE gate_results (
    id                   uuid PRIMARY KEY DEFAULT uuidv7(),
    step_id              uuid NOT NULL REFERENCES steps,
    gate                 text NOT NULL, -- such as tests or secret_scan
    tree_hash            text NOT NULL CHECK (tree_hash ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    outcome              text NOT NULL CHECK (outcome IN ('passed', 'failed', 'error')),
    summary              text NOT NULL CHECK (char_length(summary) <= 2000),
    not_checked          text[] NOT NULL, -- shown to the approver; empty must be said
    evidence_artifact_id uuid NOT NULL REFERENCES artifacts,
    created_at           timestamptz NOT NULL DEFAULT now(),
    UNIQUE (step_id, gate)
);
CREATE INDEX ON gate_results (tree_hash);
CREATE INDEX ON gate_results (evidence_artifact_id);
COMMENT ON TABLE gate_results IS 'The result of one gate for one tree, with its evidence and what it did not check';

CREATE TABLE approvals (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    run_id       uuid NOT NULL REFERENCES runs,
    tree_hash    text NOT NULL CHECK (tree_hash ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    decision     text NOT NULL CHECK (decision IN ('approved', 'rejected')),
    reason       text CHECK (char_length(reason) <= 2000),
    is_exception boolean NOT NULL, -- the approver started or steered the run (ADR-0019)
    decided_by   uuid NOT NULL REFERENCES people,
    decided_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (run_id, tree_hash),
    UNIQUE (id, run_id, tree_hash, decision), -- for the key of promotions
    CONSTRAINT rejection_has_reason CHECK (decision = 'approved' OR reason IS NOT NULL)
);
COMMENT ON TABLE approvals IS 'A person''s decision about one tree of a run';

CREATE TABLE promotions (
    id                  uuid PRIMARY KEY DEFAULT uuidv7(),
    run_id              uuid NOT NULL REFERENCES runs,
    approval_id         uuid NOT NULL UNIQUE,
    tree_hash           text NOT NULL,
    approval_decision   text NOT NULL DEFAULT 'approved' CHECK (approval_decision = 'approved'),
    staging_commit      text NOT NULL CHECK (staging_commit ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    status              text NOT NULL DEFAULT 'opening' CHECK (status IN ('opening', 'open', 'merged', 'closed')),
    pull_request_number integer, -- NULL until it is open
    -- What the merge put on main: one commit, or several after a rebase.
    merge_commits       text[] NOT NULL DEFAULT '{}',
    created_at          timestamptz NOT NULL DEFAULT now(),
    merged_at           timestamptz,
    -- Refuses a tree that nobody approved (threat T20).
    CONSTRAINT promotes_the_approved_tree FOREIGN KEY (approval_id, run_id, tree_hash, approval_decision)
        REFERENCES approvals (id, run_id, tree_hash, decision),
    CONSTRAINT open_has_number CHECK (status IN ('opening', 'closed') OR pull_request_number IS NOT NULL),
    CONSTRAINT merged_has_commits CHECK (
        (status = 'merged') = (merged_at IS NOT NULL) AND (status = 'merged') = (cardinality(merge_commits) > 0))
);
CREATE INDEX ON promotions (run_id);
CREATE INDEX ON promotions USING gin (merge_commits);
COMMENT ON TABLE promotions IS 'The pull request on the product for an approved tree, and the commits of its merge';

CREATE TABLE events (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    occurred_at   timestamptz NOT NULL DEFAULT now(),
    type          text NOT NULL, -- such as run.started or promotion.reverted
    service       text NOT NULL, -- the service that wrote it
    person_id     uuid REFERENCES people, -- NULL: no person gave the command
    repository_id uuid REFERENCES repositories,
    work_item_id  uuid REFERENCES work_items,
    run_id        uuid REFERENCES runs,
    data          jsonb NOT NULL DEFAULT '{}' CHECK (octet_length(data::text) <= 16384)
);
CREATE INDEX ON events (run_id);
CREATE INDEX ON events (repository_id, occurred_at);
COMMENT ON TABLE events IS 'The audit log. Only appended to; TASK-5 makes the database enforce that';

CREATE TABLE outcome_metrics (
    promotion_id    uuid PRIMARY KEY REFERENCES promotions,
    reverted_at     timestamptz, -- NULL again after a revert of the revert
    revert_event_id bigint REFERENCES events,
    blamed_at       timestamptz,
    blame_event_id  bigint REFERENCES events,
    released_in     text,    -- the version, NULL until a release contains it
    code_edited     boolean, -- a person changed the code before the merge
    owner_minutes   integer CHECK (owner_minutes >= 0),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT revert_has_event CHECK (reverted_at IS NULL OR revert_event_id IS NOT NULL),
    CONSTRAINT blame_has_event CHECK (blamed_at IS NULL OR blame_event_id IS NOT NULL)
);
COMMENT ON TABLE outcome_metrics IS 'What became of a merged change. Only certain links count (ADR-0018)';

COMMENT ON TABLE hello_runs IS 'Only for the hello path, which tests the local stack';

-- +goose Down
COMMENT ON TABLE hello_runs IS NULL;
DROP TABLE outcome_metrics;
DROP TABLE events;
DROP TABLE promotions;
DROP TABLE approvals;
DROP TABLE gate_results;
DROP TABLE artifacts;
DROP TABLE recorded_activities;
DROP TABLE model_calls;
DROP TABLE run_manifests;
DROP TABLE steps;
DROP TABLE runs;
DROP TABLE work_items;
DROP TABLE repositories;
DROP TABLE role_bindings;
DROP TABLE people;
