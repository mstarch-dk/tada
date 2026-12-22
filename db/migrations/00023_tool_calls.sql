-- The registry of tools, and every call of a run (TASK-21.17, ADR-0015).

-- +goose Up
CREATE TABLE tool_definitions (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    server     text NOT NULL CHECK (server ~ '^[a-z0-9][a-z0-9-]{0,62}$'),
    tool       text NOT NULL CHECK (tool ~ '^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$'),
    sha256     text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    -- What an agent sees: name, description, schemas. internal/mcpgateway says
    -- what is hashed. Text of whoever runs the server.
    definition jsonb NOT NULL CHECK (jsonb_typeof(definition) = 'object' AND octet_length(definition::text) <= 131072),
    seen_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (server, tool, sha256),
    UNIQUE (server, tool, id)
);
COMMENT ON TABLE tool_definitions IS 'Each definition that a tool of an MCP server ever had. Never changed';
REVOKE UPDATE, DELETE ON tool_definitions FROM tada_service;

CREATE TABLE tools (
    server      text NOT NULL,
    tool        text NOT NULL,
    offered_id  uuid, -- at the last look; NULL: the server has it no longer
    offered_at  timestamptz NOT NULL DEFAULT now(), -- since when
    approved_id uuid, -- NULL: nobody approved it, or somebody blocked it
    approved_by uuid REFERENCES people,
    approved_at timestamptz,
    PRIMARY KEY (server, tool),
    FOREIGN KEY (server, tool, offered_id) REFERENCES tool_definitions (server, tool, id),
    FOREIGN KEY (server, tool, approved_id) REFERENCES tool_definitions (server, tool, id),
    CONSTRAINT approved_by_somebody CHECK (num_nulls(approved_id, approved_by, approved_at) IN (0, 3))
);
COMMENT ON TABLE tools IS 'What each MCP server offers now, and what a person approved. A run can use a tool only while both are the same';

CREATE TABLE tool_calls (
    id             uuid PRIMARY KEY DEFAULT uuidv7(),
    -- With the step, so also when delete_expired_run deletes it.
    step_id        uuid NOT NULL REFERENCES steps ON DELETE CASCADE,
    server         text NOT NULL CHECK (char_length(server) <= 200), -- as called, so perhaps one that does not exist
    tool           text NOT NULL CHECK (char_length(tool) <= 200),
    definition_id  uuid REFERENCES tool_definitions, -- approved at the time of the call
    -- Without secrets. NULL: too large to keep, or deleted with the transcript.
    arguments      jsonb CHECK (octet_length(arguments::text) <= 65536),
    argument_bytes bigint NOT NULL CHECK (argument_bytes >= 0),
    -- pending: passed on, and no result arrived. After the run has ended this
    -- means that the outcome is unknown.
    status         text NOT NULL CHECK (status IN ('pending', 'succeeded', 'failed', 'refused', 'withheld')),
    reason         text CHECK (char_length(reason) <= 500), -- why it was refused, or its result withheld
    result_bytes   bigint CHECK (result_bytes >= 0),
    flags          text[] NOT NULL DEFAULT '{}', -- what looked suspicious in the result
    trace_id       text NOT NULL CHECK (trace_id ~ '^[0-9a-f]{32}$'),
    started_at     timestamptz NOT NULL DEFAULT now(),
    ended_at       timestamptz,
    CONSTRAINT tool_call_ended CHECK ((status = 'pending') = (ended_at IS NULL)),
    CONSTRAINT refused_has_reason CHECK (status NOT IN ('refused', 'withheld') OR reason IS NOT NULL),
    CONSTRAINT result_has_size CHECK ((status IN ('succeeded', 'failed', 'withheld')) = (result_bytes IS NOT NULL))
);
CREATE INDEX ON tool_calls (step_id);
COMMENT ON TABLE tool_calls IS 'Each tool call of a run and what mcp-gateway decided about it, written before the call is passed on';

-- +goose Down
DROP TABLE tool_calls;
DROP TABLE tools;
DROP TABLE tool_definitions;
