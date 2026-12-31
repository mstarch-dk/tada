-- The fixtures that dev/seed/seed.sh puts on both Forgejos. Their code is made
-- up, but the level stays none, so that a run needs no model by accident.
INSERT INTO repositories (staging_name, product_name)
SELECT 'acme/' || name, 'acme/' || name FROM unnest(ARRAY['go-stockroom', 'go-postgres-ledger', 'node-invoicing', 'dotnet-node-bookings']) AS name
ON CONFLICT DO NOTHING;

-- As an administrator does with tada models set, so that a start needs no --model.
INSERT INTO role_models (role, model) VALUES ('implementer', 'claude-sonnet-5-5'), ('planner', 'claude-sonnet-5-5')
ON CONFLICT DO NOTHING;
