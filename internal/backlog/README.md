# internal/backlog

The rules of the shared backlog of tada (Think, Architect, Develop, Assure), decided in [ADR-0038](../../docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md). The API, the command line, MCP and the tools for agents all call this package. **A rule belongs here or in the database, and never only in a caller.**

## Use

```go
b := backlog.Backlog{Pool: pool, Service: "api"}
who := backlog.Person(caller) // or AssistantOf(caller, token), Run(id), Tada()
id, err := b.Create(ctx, who, repository, backlog.Change{Title: &title})
item, err := b.Get(ctx, who, id)
err = b.Edit(ctx, who, id, item.Version, backlog.Change{Labels: backlog.List{Add: []string{"ui"}}})
```

| Function | For |
| --- | --- |
| `Create`, `Edit` | All fields, lists, relations, criteria, comments, questions and answers, in one [`Change`](edit.go) |
| `Take`, and `Edit` with a state | Work on an item, give it back, complete, decline or restore it |
| `Release`, `EndRelease` | Let tada do an item |
| `Raise`, `Answer`, `Withdraw`, `Requests` | Requests to a person |
| `Find`, `Get`, `List`, `Flow`, `History` | Read. `List` has the filters and the search, `Flow` the steps by dependency |
| `RecordPull`, `CompleteWaiting` | What a merged pull request says about an item, for `integrations` ([pull.go](pull.go)) |
| `CreateMilestone`, `EditMilestone`, `Milestones`, `Settings`, `ChangeSettings`, `Delete` | The rest |

- **An actor comes from what the caller has proven,** such as a session or the token of a run, and never from the content of a request.
- **Every write except a new thing names the version that was read.** An older one gives `ErrChanged`: read again and decide again. The other reasons are `ErrNotFound`, `ErrInvalid`, `ErrForbidden` and `ErrRefused`; the message is for the person or the assistant.

## What the database enforces

[00022_backlog.sql](../../db/migrations/00022_backlog.sql) holds what must be true whoever writes, because the services that lead runs change the state of items too:

- A number is used once, also after its item is deleted. Links stay in one repository. Parents, blockers and origins have no circles.
- **The history has every changed field,** written by triggers. `act_as(…)` says for a transaction who makes the changes; without it, the history names `tada`.
- An item for a person is not released. A release ends when the item leaves `ready` and `in_progress`, so a failed item needs a new decision.
- A service cannot change the history, comments and used numbers, or delete an item past `delete_work_item`.

The view `item_readiness` says what is blocked, ready and startable. Nothing of it is stored.

## Decided here

ADR-0038 left these open:

- **Only `done` frees what waits.** An item that waits for a declined one stays blocked until somebody removes the link.
- **Taking an item ends its release,** so that tada does not begin it when the person gives it back. Whoever has it must be named knowingly to take over (`takeOver`), also for the same person: they may have two assistants.
- **An item with children is not released or started.** Its children are.
- **A request widens rights unless a person or tada says otherwise,** so an assistant or an agent cannot lower who must answer. A yes for one item covers no other. The same question finds the request that exists, also after a no.
- **Only a person lets an item stop waiting for a request.** Otherwise an assistant could go around a no.
- **Criteria keep their numbers** when another one is removed, because notes and commits name them.
- **A merged pull request that completes an item** makes it done with open criteria too, because whoever merged it has decided. A declined item only gets the link. One that tada works on waits until tada does not. Each line counts once, also when a person opens the item again.
- **Only the mode `manual` can be released** until a repository can have the permission of [ADR-0040](../../docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md).

## For the tasks that build on it

- **Import:** [internal/backlogimport](../backlogimport/README.md) does it. `act_as('imported', NULL, NULL, '@claude')` names somebody whom tada does not know. The number, times and authors of an item can be set when it is inserted, and an entry in `backlog_history` can have an earlier time if it says `imported`. `TestImportedItem` shows it.
- **Reading by agents** is refused for now: 29.7 [Agents read the backlog] decides what they see. A run can propose five drafts and raise requests for its own item.
- **A new type that tada can do** needs its name in the check of `release_type` and in `ReleaseTypes`.

`make backlog-test` runs the tests on a throwaway Postgres, one with `RUN=TestTake`.
