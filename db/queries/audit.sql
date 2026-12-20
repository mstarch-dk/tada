-- name: GetLastEventNumber :one
-- The last number that was given out. It never goes back, unless the database is
-- an older one than before.
SELECT coalesce(pg_sequence_last_value('events_id_seq'::regclass), 0)::bigint;

-- name: GetLastEvent :one
SELECT coalesce(max(id), 0)::bigint FROM events;

-- name: ListEventsForAudit :many
-- Whole rows, so that a new column is copied without a change here.
SELECT events.id, to_jsonb(events.*)::text AS entry FROM events
WHERE events.id > @after AND events.id <= @until
ORDER BY events.id
LIMIT @max_rows;
