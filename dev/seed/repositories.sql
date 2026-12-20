-- The fixtures that dev/seed/seed.sh puts on both Forgejos. Their code is made
-- up, but the level stays none, so that a run needs no model by accident.
INSERT INTO repositories (staging_name, product_name)
SELECT 'acme/' || name, 'acme/' || name FROM unnest(ARRAY['go-stockroom', 'go-postgres-ledger', 'node-invoicing']) AS name
ON CONFLICT DO NOTHING;
