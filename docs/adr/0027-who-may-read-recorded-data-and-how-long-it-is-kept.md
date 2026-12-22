# ADR-0027: Who may read recorded data and how long it is kept

- **Status:** Accepted
- **Date:** 2026-12-21
- **Deciders:** Martin Starch

## Context

A run records a lot: what the agent said and did, its patches, the results of gates, calls to models. That can contain private code and, in spite of the [redaction](#what-redaction-does-not-catch), secrets or personal data (threat [T13](../threat-model.md#t13-secrets-and-private-code-in-recorded-data)). Until now nothing deleted any of it, and there was no way to read the record of an agent except in the database. TASK-3 [Recorded data] asks for rules on access and time, for an entry in the audit log for each reading, and for a test with canary secrets.

- [ADR-0019](0019-dex-for-people-and-own-credentials-for-each-run.md) keeps the blocked Forgejo user of a run as long as the data of the run.
- TASK-11 [Record merges and reverts] needs the way from a promotion to its run for 30 days after the merge.
- The audit log is append-only and has a write-once copy (TASK-5). It must stay as strong as it is.
- market-radar is public, and one person uses tada. The rules must also fit a private repository and a second person.

## Decision

**The transcript of a run is deleted after 30 days, and the run with its evidence after 180 days without use. The audit log stays. Whoever may operate tada may read a transcript, and each reading is in the audit log before the text is shown.**

### What is recorded, who reads it and how long it stays

| Data | Where | Who may read it | Kept |
| --- | --- | --- | --- |
| **Transcript:** what the agent said and ran, and what tools answered; with the mode `record`, also requests to models and their answers | Postgres `agent_events`, `recorded_activities`; bucket `recorded-activities` | `operator`, with `tada transcript <run id>`. The repository can require `approver` or `admin` | **30 days** after the end of the run |
| **Run and evidence:** steps, patches, evidence of the change, gate results and reports, baselines, approvals, promotions, outcomes, costs of calls to models | Postgres; bucket `artifacts` | `viewer`: the run and its change, for every repository. The rest only through the server | **180 days** after the last use |
| **Work item** and the rest of the backlog: texts, criteria, questions, requests, history | Postgres `work_items` and the tables around it | `viewer` | Until an admin deletes it (*since TASK-29.1; before, with its last run or after 180 days*) |
| **Audit log:** who did what, with ids, no contents | Postgres `events`; bucket `audit-log` | Only through the server | Rows are not deleted. Copies cannot be deleted for **365 days** on the pilot and in a hosted environment, and 30 days locally |
| Workflow history: ids and results of steps | Temporal | Only through the server | 72 hours after the end of the workflow |
| Logs | Loki; the output of containers | Only through the server | 7 days in Loki locally, 30 days on the pilot |
| Traces: names, ids and times | Tempo; not on the pilot | Only through the server | 7 days |
| **Backups of the pilot:** all databases, Forgejo and object storage, encrypted, **without transcripts** | Object storage of another project at Hetzner | Who has the key of the backup | 14 daily, 8 weekly and 6 monthly ones, so **about 6 months more** for the other data above |
| Forgejo user of a run | Forgejo | – | Deleted with the run |
| Branches `run/<id>` and `conflict/<id>/…` with the commits of the agent, and pull requests of them in staging | Forgejo, staging | Whoever may read the repository there | Deleted with the run; the commits at most about 15 days later ([ADR-0029](0029-delete-the-branches-of-deleted-runs-while-no-run-can-write.md)) |

*Note 2026-12-22: [ADR-0038](0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md) makes work items a backlog. Since TASK-29.1 [Backlog: data model and rules], items with their criteria, questions and notes stay until an admin deletes them, because later work builds on them. Runs, evidence and transcripts keep the periods above.*

*Note 2026-12-22, TASK-21.20 [UI v1]: a `viewer` may now also read the reports of gates, in the pages. They are redacted before storage, unlike the difference that a `viewer` sees already. Patches and baselines are still only for the server ([ADR-0035](0035-api-serves-the-pages-and-keeps-the-session-in-a-cookie.md)).*

"Only through the server" means a person with access to the machine or its administrator credentials. Such a reading leaves no entry in the audit log.

**The last use of a run** is the latest of: its end, its last gate result or manifest, a decision, its promotion, the merge, the withdrawal. A run is not deleted while its change waits in staging or its pull request is open, however old it is.

### Why these periods

- **30 days for transcripts.** They have the highest risk and the shortest use: finding out why a run failed, which happens within days. A month covers a holiday. The costs and results that the baseline needs are not in them.
- **180 days for a run.** A revert counts for 30 days after the merge (TASK-11), and a comparison of models or a complaint about a change comes within months. The database does not accept less than 45 days, so nobody can break the measurement of reverts by a setting.
- **365 days for the copy of the audit log.** Break-ins are often found after months. With the mode `compliance` nobody can shorten it, not even for a wrong entry, so it should not be longer than needed. That is acceptable because entries have ids and short reasons, no contents.
- **Rows of the audit log stay in phase 1.** They are small, and a way to delete them would be a way to attack them.

### How it works

1. **The periods and the role are in the table `data_rules`:** one row for all repositories, and one for each that differs. Services can only read it; the [runbook](../runbooks/recorded-data.md) says how to change it.
2. **`orchestrator-worker` deletes, once an hour:** objects first and rows last, so that after a crash the next round still finds the rest.
3. **The database checks the time itself.** Services still have no right to delete approvals, gate results or manifests. They can only call `delete_expired_run`, which refuses a run whose time is not over and writes `run.deleted` to the audit log in the same transaction. A service cannot change the times of approvals, results and manifests either, so it cannot make a run with evidence look older. It can do that to a run without any.
4. **Entries in the audit log keep the ids of a deleted run.** They are no longer foreign keys, because nothing may change an entry.
5. **`GetTranscript` writes `transcript.read` first,** with the person, the run and the repository. If that fails, there is no transcript.

### What redaction does not catch

[Redaction](../../internal/modelgateway/README.md#recording) removes secrets that it knows by value, and those with a known form. It runs before storage for transcripts, recordings, gate results, reports and errors of steps. These get through:

- **A secret without a known form:** a Forgejo token, a password in a sentence, an internal address.
- **A secret in another form:** encoded (base64), encrypted, or split over several texts.
- **Personal data:** names, e-mail addresses, customer data in a fixture.
- **Private code.** It is the purpose of the record, not an accident. Only access and time protect it.
- **Patches, commits and the difference that an approver sees are not redacted,** because tada must promote exactly what was tested. A secret that the agent writes into code is in them. So is one that the repository already has, on a line next to a change. The gate for secrets stops one in a known form before a person is asked to approve the change, but the patch stays until its time is over.
- **What people write** in a work item or as a reason is stored as it is.
- **The provider has seen everything,** and tada cannot delete it there. [ADR-0004](0004-model-providers-api-keys-only-and-a-data-level-per-repository.md) covers that.

## Consequences

- A canary test over a whole run (`make dev-e2e`) puts secrets in the repository, an environment variable and the result of a tool, and searches Postgres, object storage, Temporal, logs and traces. `make check` runs it for each branch that affects it; CI has only quick checks. `make recorded-data-test` shows the deletion, a crash in the middle, and the entry for a reading.
- **The lock on the copies of the audit log does not stop anybody from shutting the pilot down,** which will probably happen before 365 days are over. The copies are on the disk of the platform server and go with it. Export the log first if it is still needed. In a locked bucket at Hetzner this would be different: it could not be emptied before the time is over, so choose the time again before moving there.
- `orchestrator-worker` may now list and delete in the buckets `artifacts` and `recorded-activities`. If it is compromised, it can destroy transcripts and patches early, not only overwrite them. It still cannot reach `audit-log`, or delete rows of evidence.
- **The buckets `artifacts` and `recorded-activities` must have no versioning** in a hosted environment, or a deleted object is still there.
- **Transcripts are not in the backups of the pilot,** because they would outlive their 30 days there by months. After a restore they are gone, and a recording cannot be replayed. Runs with their evidence stay in the backups for up to about 6 months after tada has deleted them, and longer if old versions in the bucket of the backups are not removed. After a restore, the next round deletes again what has expired.
- *Note 2026-12-21, TASK-18: the branches of runs stayed in staging, because the rule for all branches refuses to delete them. [ADR-0029](0029-delete-the-branches-of-deleted-runs-while-no-run-can-write.md) deletes them with the run, in a moment without that rule in which no run can write, and has Forgejo remove the commits by `git gc`.*
- Roles are for all repositories in phase 1. Per repository there are the role for transcripts and the two periods, but no "this person may read only that repository". A second team needs that first.
- After 180 days, comparisons with old runs and the rate of reverts have only the audit log.
- Diagrams: [services.md](../architecture/services.md) and [schema.md](../architecture/schema.md).

## Alternatives considered

- **Transcripts in the backups, or fewer months of backups.** The first makes the 30 days untrue on the pilot. The second loses old states of everything else, and still keeps transcripts too long.
- **One period for everything.** Simple, but either transcripts stay for months or the evidence of a change is gone before a revert can be explained.
- **Rules of the object storage for deletion (lifecycle).** They know only the age of an object, not whether its pull request is still open, and differ between MinIO and Hetzner. The rows would point to nothing.
- **The right to delete for `tada_service`.** Less code, but a compromised service could then remove approvals and gate results.
- **Settings in the environment of the worker.** Whoever controls the worker could delete evidence by a period of one day.
- **Encrypting each run with its own key, and deleting the key.** It would reach backups too, but needs a store for keys that the pilot does not have.
- **Transcripts for every `viewer`.** Useful for learning, but they are the data in which a missed secret is most likely.

## Revisit trigger

- A second person or team that may not see every repository.
- A repository with personal data or customer data, or a law or contract with a period of its own.
- A canary test or a person finds a secret in recorded data.
