# Check the audit log

For tada (Think, Architect, Develop, Assure): how to find out whether somebody changed the audit log, what to do after the database was restored, and how far you can trust the result (threat [T28](../threat-model.md#t28-tampering-with-the-audit-log)).

The audit log is the table `events`. The service `audit-copier` copies new entries every 10 seconds to the bucket `audit-log`. Nobody can change or delete an object there before its retention ends.

## Compare the copy with the database

In a cluster:

```bash
kubectl --namespace tada exec deployment/audit-copier -- audit-copier verify
```

In the local stack:

```bash
docker compose --file dev/compose/compose.yaml --profile core --profile app exec audit-copier /tmp/air/service verify
```

It ends with an error when something differs, and names each event that was changed, deleted or added later, each copy that is missing, and each that was written twice. The copy has the original. In the local stack, the end-to-end tests delete their own events, so there are always some differences.

**After a real incident, do not run it on the server that may be compromised.** Start the same image elsewhere, with the variables `DATABASE_URL`, `S3_ENDPOINT`, `S3_ACCESS_KEY` and `S3_SECRET_KEY` of `audit-copier`.

Also look at the log of `audit-copier`. `the audit log is not copied` means that new entries exist only in the database. There is no alert for it yet.

## After the database was restored from a backup

The restored database is older than the copy and would give out the same numbers again. `audit-copier` notices that and stops copying: "it was replaced by an older one". The message has the number of the last copied event.

1. Before the services start, let the database continue after that number, as `tada_migrator`. With 1234 as the last one:

   ```sql
   ALTER TABLE events ALTER COLUMN id RESTART WITH 1235;
   ```

2. Start the services. `audit-copier` goes on by itself.
3. `audit-copier verify` now names the events after the backup as deleted. They are only in the copy; keep it.

## How strong this is

| Who has | Can | Cannot |
| --- | --- | --- |
| **A service of tada**, or its password `tada_service` | Add false entries, with the name of another service. Leave out its own. Read the log | Change, delete or empty `events`, `approvals`, `gate_results` and `run_manifests`. Choose the time or number of an event. Reach the copy, or another database |
| **`audit-copier`**, or its credentials | Stop the copying, write false copies of events that are not copied yet, and write a newer version over a copy, which `verify` reports | Change the database. Remove or shorten the retention of the first version of a copy |
| **The role for migrations**, `tada_migrator` | **Everything in tada's database:** it owns the tables, so it can change or delete entries, give rights to others, or add a trigger that falsifies new entries before they are copied | Change what is copied already: `verify` finds the difference. Reach Temporal's or Forgejo's database, read files of the server, or become a superuser |
| **The administrator of Postgres**, `tada`, or the server itself | Everything in every database, and in the cluster also the credentials of `audit-copier` | Remove copies before the retention ends, without the administrator of the object storage |
| **The administrator of the object storage** | Remove copies, when the retention has the mode `governance` as in MinIO. With `compliance`, nobody can before the end | Change the database |

So the append-only rule holds against a compromised service, not against whoever runs migrations. Against them there is only the copy, and only for entries that were copied before: about the last 10 seconds are not, and more when `audit-copier` did not run.

What else it does not do:

- **After the retention, 30 days locally, a copy can be deleted** by an administrator. A hosted environment keeps it for 365 days ([ADR-0027](../adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md), proposed). The rows in the database are not deleted.
- Only `events` is copied. `approvals`, `gate_results` and `run_manifests` are append-only for services, but have no copy.
- **An entry can name a run that no longer exists.** Runs are deleted 180 days after their last use, and the entry `run.deleted` says when. The entries themselves stay.
- A number that is missing is not proof of a deletion: a transaction that was undone leaves one too.
