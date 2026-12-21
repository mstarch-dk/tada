# Recorded data: read it, change the periods, remove a secret

For tada (Think, Architect, Develop, Assure). [ADR-0027](../adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md) says what is recorded, who may read it and why it is kept that long.

## Read what an agent did

```bash
tada transcript <run id>
```

You need the role `operator`, or a higher one if the repository requires it. **Each reading leaves an entry in the audit log** with your name. After 30 days the transcript is gone, and the command says so.

## Change a period or the role

Only `tada_migrator` can, not a service. In the local stack, connect with:

```bash
docker compose --file dev/compose/compose.yaml exec postgres psql --username tada_migrator --dbname tada
```

For all repositories without a row of their own:

```sql
UPDATE data_rules SET transcript_days = 14 WHERE repository_id IS NULL;
```

One repository, by its name on GitHub:

```sql
INSERT INTO data_rules (repository_id, transcript_role, transcript_days, run_days)
SELECT id, 'admin', 7, 90 FROM repositories WHERE product_name = '<owner>/<name>';
```

- `run_days` cannot be less than 45, because reverts are measured for 30 days after a merge.
- **A shorter period takes effect within an hour, also for old runs, and cannot be undone.** Look first at what it would delete: `SELECT run_id, transcript_until, run_until FROM run_ends ORDER BY run_until;`
- The change itself leaves no entry in the audit log. Write it in the pull request or the task that decided it.

## A secret was recorded

1. **Change the secret where it is used.** That is the only step that really helps: the provider of the model has seen it too.
2. Find where it is: the transcript (`agent_events`, bucket `recorded-activities`), the patch (bucket `artifacts`), the branch `run/<run id>` in staging.
3. Set `transcript_days` of the repository to 1 as above, and set it back when the transcript is gone: within an hour after the run ended a day ago. This deletes the other transcripts of the repository that are older than a day too.
4. The patch and the evidence stay until the run expires. If that is too long, delete the object as the administrator of the object storage and note it in the task. `tada review` can then no longer show the change.
5. On the pilot, the nightly backups have the patch and the branch too, for about 6 months, but not the transcript.
6. If the secret has a form that others have too, add it to [redact.go](../../internal/modelgateway/redact.go) with a test.

## Check that data is deleted

The log of `orchestrator-worker` names each run (`deleted the run …`), and `delete expired data:` starts an error; the next round tries again. In the database:

```sql
SELECT run_id, run_until FROM run_ends WHERE run_until < now() - interval '1 day';
SELECT occurred_at, run_id, data FROM events WHERE type = 'run.deleted' ORDER BY id DESC LIMIT 20;
```

The first must be empty, unless the repository has a run that works: its old runs wait until that ends.
