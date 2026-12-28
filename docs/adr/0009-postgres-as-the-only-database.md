# ADR-0009: Postgres as the only database

- **Status:** Accepted
- **Date:** 2026-12-17
- **Changed:** 2026-12-28, TASK-34.2: with ADR-0001
- **Deciders:** Martin Starch

## Context

tada stores work items, definitions, runs, gate results, approvals and an audit log. These belong together: an approval refers to a run, the run to a definition. Temporal and Forgejo need a database too. The owner named Postgres as the preferred one from the start.

## Decision

**Postgres is tada's only database. Large files go to object storage, and Postgres keeps a reference to them. Migrations are SQL files written by hand, run by goose.**

1. **One Postgres server holds separate databases** for tada, Temporal and Forgejo, each with its own role. Each service of tada has a role with only the rights that it needs ([environments.md](../environments.md#roles-in-postgres)).
2. **The database holds what must be true whoever writes:** what cannot change, who may delete, and which states may follow each other.
3. **The audit log is a table, `events`, that is only appended to.**
4. **Queries are SQL,** turned into Go code by sqlc.
5. **`db/migrations/` is the only source of the schema,** also for sqlc. Every migration has an Up and a Down section, so a rollback works locally and in CI.
6. **Object storage holds transcripts, recorded activities and artifacts.** It is MinIO locally and on the pilot, and may be Hetzner Object Storage in a hosted environment.
7. **pgvector is installed for search by similarity.** Nothing uses it yet.

## Consequences

- One system to operate, back up and secure. Related changes are one transaction.
- **When this server is down, everything is down,** and a busy Temporal slows tada.
- **The pilot is backed up once a night,** so up to a day can be lost. Archiving the WAL would shorten that, and is not built.
- **Postgres and object storage share no transaction.** Writers store the file first and the row second, and something must clean up after a crash.
- **Nothing warns about an unsafe migration,** such as a long table lock. Reviewers have to look for those.
- Two branches can pick the same number for a migration. The second one to merge has to renumber.

## Alternatives considered

- **Another main database, such as MySQL:** not compared. The owner's preference was enough, and Temporal, Forgejo and pgvector all support Postgres.
- **CloudNativePG with three instances from the start:** better availability, postponed as too much to operate ([ADR-0012](0012-mvp-infrastructure-cut-list-and-growth-path.md)).
- **A separate vector database:** one more system for something that an extension does.
- **Large files in Postgres:** one system less, but transcripts would soon be most of the data, and slow down backups.
- **Atlas for migrations:** computes them from a declared schema, and finds unsafe ones. Its open-source edition has [no `migrate down`](https://atlasgo.io/community-edition). It could be added for checks only.

## Revisit trigger

- Temporal's load measurably slows tada's queries. Then give it its own Postgres server first.
- An unsafe migration reaches a shared environment.
- The `events` table grows beyond what partitioning can handle.
- A higher availability is needed than one server with backups gives.
