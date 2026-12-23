# internal/overview

What the pages in [web/](../../web/README.md) ask `api` and no other service answers. It only reads, and every call needs the role `viewer`.

| RPC | Answers |
| --- | --- |
| `ListWorkItems` | Work items of all repositories, newest first, with the state of the last run; on the first page also the repositories with a backlog |
| `ListRuns` | Runs, newest first, with cost and what became of the change; also only those of one work item, or those that wait for a decision |
| `GetGateEvidence` | What a gate stored about its result, as JSON |

- **A list has pages of 50 rows.** `before` is the id of the last row on the page before.
- **Evaluations are left out.** Their runs are in the same tables, in repositories without a slash.
- **Evidence has no fixed fields,** so a new gate needs no change here. Long texts and lists are cut, and the answer says so.
- **The hash is checked first.** A report that is not the one that the gate stored is an error.

`make overview-test` runs it on a real Postgres and object storage, with the rights that `api` has.
