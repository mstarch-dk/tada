# AGENTS.md

Go command-line tool that stores account balances in Postgres. It uses pgx and no other dependencies.

## Commands

- `make build`: build `bin/ledger`
- `make test`: run all tests; needs Postgres (see below)
- `make lint`: run golangci-lint, which also checks formatting

All three must pass before a change is ready for review.

## Services

The tests need a running Postgres 18 and its address in `DATABASE_URL`. They fail without it; they are never skipped. Each test works in a schema of its own, so any empty database will do:

```bash
docker run --rm -d -p 5432:5432 -e POSTGRES_PASSWORD=ledger postgres:18-alpine
export DATABASE_URL='postgres://postgres:ledger@localhost:5432/postgres?sslmode=disable'
```

## Layout

- `cmd/ledger/`: arguments and output only
- `internal/ledger/`: all database access; `schema.sql` is the schema

## Rules

- Every bug fix comes with a test that fails without the fix.
- Do not delete, skip or weaken an existing test to make a change pass.
- Pass values to SQL as parameters, never as part of the query text.
- Changes to more than one row belong in one transaction.
