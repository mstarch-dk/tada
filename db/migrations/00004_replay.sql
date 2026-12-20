-- What model-gateway needs to find a recorded answer again (TASK-12.4).

-- +goose Up
-- sha256 is the hash of the stored object. This one leaves out what changes
-- between two runs, such as times; internal/modelgateway/record.go makes it.
-- Nothing has written to this table before.
ALTER TABLE recorded_activities
    ADD COLUMN match_sha256 text CHECK (match_sha256 ~ '^[0-9a-f]{64}$'),
    ADD CONSTRAINT requests_can_be_found CHECK ((kind = 'model_request') = (match_sha256 IS NOT NULL));

-- +goose Down
ALTER TABLE recorded_activities DROP COLUMN match_sha256;
