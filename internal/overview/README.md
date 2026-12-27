# internal/overview

What the pages in [web/](../../web/README.md) ask `api` and no other service answers. It only reads, except for `AgreeNothingToDo`, and every other call needs the role `viewer`.

| RPC | Answers |
| --- | --- |
| `ListWorkItems` | Work items of all repositories, newest first, with the state of the last run; on the first page also the repositories with a backlog |
| `ListRuns` | Runs, newest first, with cost and what became of the change; also only those of one work item, or those that wait for a decision |
| `ListWaiting` | All that waits for a person: runs that ask, requests, changes that need an approval, and apart from them the items for a person and the number of drafts. Also the items of the caller that an agent closed because nothing has to be done |
| `AgreeNothingToDo` | Nothing: the person who released the item or started its run has seen such an item, and agrees. Needs the role `operator`, and no assistant can do it |
| `GetGateEvidence` | What a gate stored about its result, as JSON |

- **`ListWaiting` leaves out what nobody has to decide:** a change that goes to GitHub by itself, a test without a model, and a request with an answer. It asks `internal/promotion` and `internal/backlog`, so their rules are not here again.
- **A closed item leaves `ListWaiting`** with the entry `run.agreed` in the audit log, or when somebody opens the item. It is there as long as its reason is still that of the run, so an item that a person declines again does not come back.
- **A list has pages of 50 rows.** `before` is the id of the last row on the page before.
- **Evaluations are left out.** Their runs are in the same tables, in repositories without a slash.
- **Evidence has no fixed fields,** so a new gate needs no change here. Long texts and lists are cut, and the answer says so.
- **The hash is checked first.** A report that is not the one that the gate stored is an error.

`make overview-test` runs it on a real Postgres and object storage, with the rights that `api` has.
