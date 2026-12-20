# db/migrations/

Ordered SQL migrations for the Postgres schema, run with goose ([ADR-0001](../../docs/adr/0001-use-goose-for-database-migrations.md)). sqlc reads the same files as its schema, and [the diagram of the schema](../../docs/architecture/schema.md) is made from them, so run `make generate` after adding one.

```bash
make dev-up                         # start the local stack
make migrate-up                     # apply everything pending
make migrate-down                   # roll back the latest migration
make migrate-status
make migrate-new NEW=add_runs      # create the next numbered file
make migrations-test                # up and down, empty and filled, on a throwaway Postgres
```

The `migrate-` targets use the compose database unless `DATABASE_URL` is set.

- Migrations are append-only: never edit one that has been applied anywhere shared.
- Every migration has a `-- +goose Down` section that undoes it. Going down deletes the data of the tables that it drops.
- A new table needs a `COMMENT ON TABLE`, which the diagram shows, and a row in `fill` in [migrations_test.go](../../dev/schema/migrations_test.go).
- Contents that can be large go to object storage. The table keeps the key, the hash and the size.
- Keep the zero-padded sequence numbers: sqlc applies files in alphabetical order and goose in numeric order, and the padding keeps the two the same.
