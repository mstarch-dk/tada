# ADR-0001: Use goose for database migrations

- **Status:** Accepted
- **Date:** 2026-12-18
- **Deciders:** Martin Starch

## Context

The Postgres schema needs a migration tool before the first real tables are written in phase 1. Plan v3 lists "goose/atlas" as the candidates and names goose in the phase 0 work (sections on tooling and phases). The requirements are:

- Rollback works locally and in CI without an account or a paid plan.
- sqlc can read the migrations as its schema, so the schema is defined once.
- The version can be pinned and installed like the other Go tools.

## Decision

Use goose with hand-written, sequentially numbered SQL migrations in `db/migrations/`. Every migration has an Up and a Down section. The version is pinned in `tools.mk` and the Make targets `migrate-*` wrap the CLI.

## Consequences

- sqlc understands goose annotations and ignores the Down sections, so `db/migrations/` is the only schema source.
- goose is also a Go library, so a service or a Helm job can run the migrations embedded in a binary.
- Migrations are written by hand. Nothing derives them from a target schema, and nothing warns about unsafe changes such as long table locks; reviewers have to look for those.
- Two branches can pick the same sequence number. The second one to merge has to renumber.

## Alternatives considered

- **Atlas:** can compute migrations from a declared schema and lint them for unsafe changes. Its open-source Community Edition does not include `migrate down` ([feature comparison](https://atlasgo.io/community-edition)), and the standard binary is proprietary. Its main benefit, schema diffing, matters less while the schema is small.

## Revisit trigger

Reopen this when an unsafe migration reaches a shared environment, or when hand-written migrations take noticeable time because the schema has grown. Atlas could then be added for diffing or linting only.
