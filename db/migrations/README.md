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

The `migrate-` targets use the compose database unless `MIGRATE_DATABASE_URL` is set. Migrations run as `tada_migrator`, which is not a superuser. [roles.sh](../../deploy/helm/tada-deps/charts/postgres/files/roles.sh) creates it, the other roles and the extension `vector` before the first migration; locally, `make dev-up` runs it.

- Migrations are append-only: never edit one that has been applied anywhere shared. The one exception is 00001, which TASK-5 changed so that it works without a superuser.
- Every migration has a `-- +goose Down` section that undoes it. Going down deletes the data of the tables that it drops.
- A new table needs a `COMMENT ON TABLE`, which the diagram shows, and a row in `filled` in [migrations_test.go](../../dev/schema/migrations_test.go).
- Contents that can be large go to object storage. The table keeps the key, the hash and the size.
- Keep the zero-padded sequence numbers: sqlc applies files in alphabetical order and goose in numeric order, and the padding keeps the two the same.

## Rights

[docs/environments.md](../../docs/environments.md#roles-in-postgres) lists the roles.

- A new table needs nothing: `tada_service` may read and change its rows by default, and `tada_audit` nothing.
- Numbers come from `GENERATED ALWAYS AS IDENTITY`, or keys from `uuidv7()`. A `serial` column would need a right on its sequence.
- A table that people rely on after an incident is append-only: add `REVOKE UPDATE, DELETE ON … FROM tada_service` to its migration and the table to `appendOnly` in [rights_test.go](../../dev/schema/rights_test.go).
- A new column of `work_items` is in the history of the backlog by itself. A new list of an item needs the trigger `log_item_part`, as in [00022_backlog.sql](00022_backlog.sql).
- A new column of `events` needs `GRANT INSERT (column) ON events TO tada_service`, because the time and number of an event are not for the services to choose.
