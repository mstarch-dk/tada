# ADR-0009: Postgres as the only database

- **Status:** Accepted
- **Date:** 2026-12-18 (recorded; decided on 2026-12-17)
- **Deciders:** Martin Starch

## Context

tada stores work items, definitions, runs, gate results, approvals and an audit log. These belong together: an approval refers to a run, the run to a definition. Later it also needs search by similarity for memories and duplicate issues.

The owner named Postgres as the preferred database in the first request on 2026-12-17, and every version of the plan kept it. Plan v3: [section 2, Data model](../../plans/01-platform-plan-v3.md#2-data-model-postgres) and [section 14, Infrastructure](../../plans/01-platform-plan-v3.md#14-infrastructure-mvp-cut-list-and-growth-path).

## Decision

**Postgres is tada's only database. Large files go to object storage, and Postgres keeps a reference to them.**

- One Postgres server holds separate databases for tada, Temporal and Forgejo, each with its own role.
- The extension pgvector provides search by similarity. There is no separate vector database.
- The audit log is a table, `events`, that is only appended to.
- Queries are SQL, turned into Go code by sqlc. Migrations use goose ([ADR-0001](0001-use-goose-for-database-migrations.md)).
- Object storage is MinIO locally and Hetzner Object Storage in production. It holds transcripts, recorded activities, artifacts and snapshots.

## Consequences

- One system to operate, back up and secure. Related changes are one transaction.
- Temporal and Forgejo run on it too, so no further database server is needed. The price: when this server is down, everything is down, and a busy Temporal slows tada.
- Postgres and object storage share no transaction. A file can exist without its row after a crash, so writers store the file first and the row second, and something must clean up.
- The role `tada` is a superuser today, because the first migration creates pgvector. Until that changes, the audit log is not protected from tada itself (TASK-5).

  *Note 2026-12-20, TASK-5: done. Services use the role `tada_service`, migrations `tada_migrator`, and neither is a superuser. Since TASK-42, 2026-12-27, each service has a role of its own instead of `tada_service`; see [environments.md](../environments.md#roles-in-postgres).*
- Backups with WAL archiving to object storage must exist before the pilot holds data that matters.

## Alternatives considered

Planning did not compare Postgres with another main database, such as MySQL. The owner's preference was enough, and Temporal, Forgejo and pgvector all support it. One narrower choice is in the plans:

- **CloudNativePG with three instances from the start** (plans v1 and v2): better availability, postponed as too much to operate for the MVP ([ADR-0012](0012-mvp-infrastructure-cut-list-and-growth-path.md)).

Not discussed during planning, and added here for completeness:

- **A separate vector database:** pgvector was in the plan from the first version.
- **Large files in Postgres:** one system less, but transcripts would soon be most of the data, and slow down backups.

## Revisit trigger

- Temporal's load measurably slows tada's queries. Then give it its own Postgres server first.
- Search by similarity is too slow or too inaccurate with real data in phase 5.
- The `events` table grows beyond what partitioning can handle.
- The pilot needs a higher availability than one server with backups gives.
