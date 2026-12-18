# db/migrations/

Ordered SQL migrations for the Postgres schema, run with goose ([ADR-0001](../../docs/adr/0001-use-goose-for-database-migrations.md)). sqlc reads the same files as its schema, so `make generate` must be rerun after adding one.

```bash
docker compose -f dev/compose/compose.yaml --profile core up -d --wait postgres
make migrate-up                     # apply everything pending
make migrate-down                   # roll back the latest migration
make migrate-status
make migrate-new NEW=add_runs      # create the next numbered file
```

These targets use the compose database unless `DATABASE_URL` is set.

- Migrations are append-only: never edit one that has been applied anywhere shared.
- Every migration has a `-- +goose Down` section that undoes it.
- Keep the zero-padded sequence numbers: sqlc applies files in alphabetical order and goose in numeric order, and the padding keeps the two the same.
