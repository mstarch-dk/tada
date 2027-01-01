# internal/backlog

The rules of the shared backlog of tada (Think, Architect, Develop, Assure), decided in [ADR-0038](../../docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md). The API, the command line, MCP and the tools for agents all call this package. **A rule belongs here or in the database, and never only in a caller.**

## Use

```go
b := backlog.Backlog{Pool: pool, Service: "api"}
who := backlog.Person(caller) // or their assistant, if the caller has the token of one; or Run(id), Tada()
id, err := b.Create(ctx, who, repository, backlog.Change{Title: &title})
item, err := b.Get(ctx, who, id)
err = b.Edit(ctx, who, id, item.Version, backlog.Change{Labels: backlog.List{Add: []string{"ui"}}})
```

| Function | For |
| --- | --- |
| `Create`, `Edit`, `EditAll` | All fields, lists, relations, criteria, comments, questions and answers, in one [`Change`](edit.go) |
| `Take`, and `Edit` with a state | Work on an item, give it back, complete, decline or restore it |
| `Preview`, `Release`, `ReleaseAll`, `EndRelease` | Let tada do items ([release.go](release.go)) |
| `AskersOf`, `ChangeAskers` | Who may ask for a review: the item, then its type of work, the repository and the installation ([askers.go](askers.go)) |
| `ChangeMode`, `ModeOf` | Where tada waits for a person at an item ([mode.go](mode.go)) |
| `Starter` | For the worker: may this item begin now, and as whom |
| `AskAsAgent` | A run needs a decision ([ask.go](ask.go)). Question and reason are redacted before the search for the same request |
| `NoteAsAgent`, `NoteOf`, `ApproveNote`, `Notes`, `HideNote` | The closing note of an agent ([note.go](note.go)) |
| `ProposeAsAgent` | A run proposes other work, as a draft ([propose.go](propose.go)) |
| `MayPlan`, `PlanAsAgent`, `PlanOf` | A run turns a specification into an epic with drafts ([plan.go](plan.go)) |
| `Raise`, `Answer`, `Withdraw`, `Requests` | Requests to a person |
| `Repository`, `Find`, `Get`, `List`, `Flow`, `History` | Read. `List` has the filters and the search, `Flow` the steps by dependency |
| `RecordPull`, `CompleteWaiting` | What a merged pull request says about an item, for `integrations` ([pull.go](pull.go)) |
| `Get` with [`Work`](work.go) | The runs, pull requests and cost of an item, also of people |
| `Export`, `Import` ([whole.go](whole.go)) | The whole backlog at once, only for a person: for [internal/backlogimport](../backlogimport/README.md) |
| `CreateMilestone`, `EditMilestone`, `Milestones`, `Settings`, `ChangeSettings`, `Delete` | The rest |

- **An actor comes from what the caller has proven,** such as a session or the token of a run, and never from the content of a request.
- **Every write except a new thing names the version that was read.** An older one gives `ErrChanged`: read again and decide again. The other reasons are `ErrNotFound`, `ErrInvalid`, `ErrForbidden` and `ErrRefused`; the message is for the person or the assistant.

## What agents may read

[agent.go](agent.go) has it all, and `Find`, `Get` and `List` refuse a run. `SearchAsAgent` and `ReadAsAgent` are for [the tools](../backlogtools/README.md), and only for an active run in its own repository. `ForStart` makes the text that a run gets [at its start](../pipeline/README.md).

The view `agent_items`, last changed in [00064](../../db/migrations/00064_notes_passed_on.sql), decides which items exist for an agent, so that no query can forget it:

- **An item** is released or done, and a person decided about it after the last text that an agent wrote in it. A draft of an agent counts only after a person made it ready, took it, finished it or released it. The parent is also shown at the start when it is not released, unless it is a draft, waits for information or was declined.
- **Notes and the summary** are left out once a run or tada wrote in them. A person who adds a line does not approve the rest.
- **The closing note** of a run is part of the summary once an approval or a merge has passed it on, below a line of tada that calls it a claim. The view `passed_notes` decides which notes these are. See [below](#what-agents-may-write).
- **The items that its own is linked to** are in the text at the start, at most 30, with number, title, state, kind of link and whether they have a note. The agent reads them with its tools. Items of the same epic count as linked.
- **Plans, comments and open questions** are never shown. Of its own item, a run gets the answers to requests and to questions at the start.
- **Of earlier runs** on its item, a run gets at the start how the last one ended, its failed gates, whether a finding stood, and why a person last rejected a change ([earlier.go](earlier.go)). The queries return only values that tada sets, and each becomes a fixed sentence. A new gate needs its words there, or it is "another check". The end reason, the summaries of gates and the findings are never read, because they can have text of an agent: `TestHostileEarlierRun`.
- What is hidden looks as if it did not exist.

## What agents may write

Three things, and each only for their own run: a request to a person, a closing note, and drafts. A planner writes a whole plan of drafts instead. An agent can also end its run without a change, with a question, a proposal to split the item or nothing to do. Then tada, and not a tool, moves the item of that run ([settle.go](settle.go)). A run changes no other item that exists, except the drafts of the one plan that it works on, whatever it sends: `TestHostileAgent` and `TestReworkReachesOnlyItsPlan` try.

**The closing note** says what was done, what was decided and why, and what was not checked.

- **Every step of an agent has one note,** and another call replaces it. It must be complete. After the end of the step nobody can change it. The one that counts is that of the agent whose change the person sees, not those of earlier tries.
- **An approval or a merge passes it on to other agents,** and each only the text that the person could see. For an approval, the database keeps the hash of that text and compares it at each reading, so a note that changes later is hidden again. For a merge, it keeps the text itself, as [the pull request showed it](../promotion/README.md). A merge without that passes nothing on.
- **A rejection, an approval that is taken back, a closed pull request, a revert and an approver hide it.** `HideNote` needs an action of its own and `decides`, so it is closed to assistants and runs, and each call is in the audit log. In a repository that everybody can read, the note of an item without the mark *public* is hidden as well.
- **An agent that leaves none does not fail.** Its change may be good, and a run costs money. The approver sees that there is none, and later agents get nothing. An unusable one is refused while the agent can still repair it, so it cannot reach the approver.
- **It stands beside the summary of the item,** which belongs to people. The page of the item, `tada item view` and the export show notes that were passed on and that nobody hid; `tada note list` shows the others too.
- **It is deleted with its run** if nothing passed it on, or if it is hidden. Another one stays with the item.

**A draft** has the relation `discovered from` to the item of the run.

- **At most five for a run,** also when it calls at the same moment or a step is tried again.
- **The same title again gives the item that exists,** also one from an earlier run for the same item, and one that a person declined.
- **Likely duplicates** are on the page of a draft, in `tada item view` and in MCP, for whoever decides: at most five, by the words of title and text with the search of Postgres. Declined items count, because the answer was no before. It finds the same words, and not the same meaning.

**A plan** is an epic with the label `plan` and its drafts, from the specification that the item of the run has.

- **Only a run of the pipeline `planner`,** which a person starts with `tada plan`, may store one. The same run can replace it: the items keep their places, and what is left over is declined with a reason. After anybody else has changed the epic or one of its items, this is refused.
- **`Parts` cuts the specification,** always in the same way. Each part is covered by an item or stands in the list of what is not covered. The epic says both first, before the words of the agent.
- **`Plan.judge` finds every fault, and the plan is stored all the same:** a part that is forgotten or named twice, more than 20 items, an item with more than 400 lines, without criteria or without a part, a type that [ADR-0006](../../docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md) does not have, or a wait that cannot be. They stand first on the epic and at the item. What cannot be stored, such as a circle, is left out and named. Only more than 100 items are refused, and a call that is [too long](../mcpgateway/README.md#how-long-the-arguments-may-be) for `mcp-gateway`.
- **A refused or unknown type is work for a person,** decided by code from the type that the agent names.
- **An item of a plan without criteria cannot be released** or started. `unfinished` looks into the history and the criteria, so a changed text or another epic does not help, and a new criterion does.
- **A plan can grow beyond one call:** the planner adds items one by one with the steps below.
- **The specification can be planned again** when a person has declined the epic and its drafts. A released one is refused, because tada would build it.

**A round** changes a plan after a request of a person, until a person approves the plan ([rework.go](rework.go) begins a round, [rework_plan.go](rework_plan.go) loads and stores the plan, [rework_steps.go](rework_steps.go) has the steps of the agent, [rework_show.go](rework_show.go) what it reads, and [rounds.go](rounds.go) the history).

- **`plans` and `work_items.planned` have what the texts only say:** the specification that the plan counts for, what each item covers, its type of work, its estimate and its place. A plan from before these is read from its texts when it is first used.
- **The steps** are `AddToPlan`, `ChangeInPlan`, `RemoveFromPlan` and `ChangePlan`. Each one locks the backlog, checks that the run is active and the plan open, changes one thing, finds the faults again and writes them first, as in `Plan.judge`. So nothing is half done, and what a run did before it ended stays.
- **Only drafts of the plan of the run.** The run says which plan. An item that a person made ready, released, began or finished is refused, and so is any other. A draft that a person added to the epic belongs to the plan too, and the overview says who added it. One that has items in it stays as it is.
- **The version in a step counts only the changes by people.** If it is old, nothing is written and the agent gets the item as it is now. A person who saves an older version than that of the agent is refused as always.
- **A removed item is declined** with the reason. What waited for it waits for what it waited for. If something outside the drafts waits for it, only a person can remove it.
- **A wait that closes a circle** is refused with the whole step, by the database.
- **At most 100 items over all rounds,** with those that were removed.
- **A new text of the specification** counts from the next round on. `follow` keeps what a part covers if its text is still there, and says what is new and what is gone.
- **`ApprovePlan` is for a person who has seen the newest versions.** It makes the epic and the drafts ready and ends all steps, also for an agent that still works. It releases nothing.
- **`Plan` has the rounds** with what each one changed, from the history. How a round ended is copied from its run by a trigger.

All of this is redacted before it is stored.

## The check before a release

Fixed rules, so the same text always gives the same answer. `check` in [ready.go](ready.go) collects everything for `PreviewRelease`, and `release` looks again.

- **`lacking`** names a missing description, and missing criteria for a type of `withCriteria`. An item of the type `feature` or `enhancement` needs criteria also when it is released as something else. A new type of work needs an entry there only if it has to have criteria.
- **`refusedWork`** in [refused.go](refused.go) finds R1 to R5 of [ADR-0006](../../docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md) by a verb with the thing in one clause, and by a path of [definitions/refused-files](../../definitions/refused-files/common.yaml), whose messages the gate shares. R7 is the type `docs` or `spike`. The title and the text of the parent do not count, because an epic often describes work for several hands. `TestRulesLetWorkPass` tries the rules on real tasks: run it after a change of a phrase.
- **`RuleIsWrong`** needs the right to release. It stores the rules, the reason and the hash of the text in `work_items.rule_wrong`, so another text or a new rule needs another look. `NotRefused` checks the same at each start.
- **A person who edits a released item** keeps the release only if the new text passes too (`noLonger`).
- **The estimate** in [estimate.go](estimate.go) takes runs with `runs.work_type` and the model of the agent that does the work. It leaves out runs that a person stopped, that cost nothing, or that had no real model.

## API and command line

[`API`](api.go) serves the package as `BacklogService` in [backlog.proto](../../proto/tada/v1/backlog.proto), and `tada item`, `tada milestone`, `tada request` and the [pages](../../web/README.md) use it. It only translates; no rule is there.

- **The actor comes from one place,** `Person`, which makes an assistant of a caller with the token of one. The API lets an assistant only see and change the backlog ([assistants.go](../auth/assistants.go)), and `decides` refuses it here again. [`ReleaseAPI`](release_api.go) is `ReleaseService` in [release.proto](../../proto/tada/v1/release.proto). It needs the action `ReleaseItem` and `decides`, so it is closed to assistants. Only `ChangeReview` is open to them, for a stricter policy, and only where `AskersOf` allows it.
- **MCP for assistants** is [`tada mcp`](../../cmd/tada/mcp.go), a client of this API like the commands. A new field of `ItemChange` needs a place in one of its tools; a test finds it. [Work with an assistant](../../docs/assistants.md) is for people.
- **An item is named by its repository and number.** The repository can have its name on staging or on GitHub.
- **Codes:** `aborted` for `ErrChanged`, `failed_precondition` for `ErrRefused`, `invalid_argument`, `not_found` and `permission_denied` for the others.
- **`EditItems` changes several items or none.** At most 100.
- **A filter with a value that does not exist is refused.** An empty list would look like an answer.
- **[`PlanAPI`](plan_api.go)** is `PlanService` in [plan.proto](../../proto/tada/v1/plan.proto). `ApprovePlan` needs an action of its own and `decides`, so it is closed to assistants.
- **`tada item rule-wrong`** is the only command that needs `ReleaseItem`, for servers without pages. It releases nothing.
- **Only for the pages:** the release, the approval of a plan, `AnswerRequest` and `WithdrawAnswer`. The command line has no command for them, because people decide on the pages.

The JSON of the command line has the fields of these messages, after `schemaVersion` and `kind`. A removed, renamed or reinterpreted field raises `schemaVersion` in [item_output.go](../../cmd/tada/item_output.go); a new one does not. Every field is there, also an empty one, except `rank`. Characters that a person would not see are escaped, so the text arrives unchanged and cannot control the terminal.

[agent-instructions.md](../../cmd/tada/agent-instructions.md) is what `tada agent-instructions` prints. A test runs every command in it.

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
- **A mode towards fewer stops needs the right to release,** and `auto` lets a run go on that waits for a yes to its plan. Towards more stops, whoever may change the backlog is enough, also an assistant. A question still needs its answer, and a finished change its approval.
- **Taking an item ends its release,** so that tada does not begin it when the person gives it back. Whoever has it must be named knowingly to take over (`takeOver`), also for the same person: they may have two assistants.
- **An item with children is not released or started.** Its children are, and `Preview` of an epic has the open items inside it.
- **A release covers what the agent gets:** the title, text and criteria of the item, and the title and text of its parent. It names both versions. A change of one of these, or of the parent, by anybody who may not release ends it, in `Edit` and so for every way in.
- **tada foresees requests by fixed rules** ([foresee.go](foresee.go)): the text names a protected file, or a registry that the mirror does not have. They ask whether the work can be done without it. Those that nobody answered on the page are raised with the release.
- **While a run waits for an answer,** nobody can take its item, change its state, release it or start another run on it ([wait.go](wait.go)). Its text can change, and an assistant can write an answer, but only `AnswerRun` of a person lets the run go on. Its release stays, because the run has begun with it.
- **An answer by somebody who may not release ends the release** of an item without such a run, because the next agent reads it.
- **A request of an agent** always widens, ends the run and leaves the item released. The same question again gets the answer.
- **A request widens rights unless a person or tada says otherwise,** so an assistant or an agent cannot lower who must answer. A yes for one item covers no other. The same question finds the request that exists, also after a no.
- **Only a person lets an item stop waiting for a request.** Otherwise an assistant could go around a no.
- **Criteria keep their numbers** when another one is removed, because notes and commits name them.
- **A merged pull request that completes an item** makes it done with open criteria too, because whoever merged it has decided. A declined item only gets the link. One that tada works on waits until tada does not. Each line counts once, also when a person opens the item again.
- **The types that can be released** follow the pipeline in `repositories.start_settings` (`ReleaseTypes`). Another choice ends the releases that it cannot do, in the same transaction (`EndOtherReleases`), because they would only fail at each start.
- **Only the mode `manual` can be released** until a repository can have the permission of [ADR-0040](../../docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md).

## For the tasks that build on it

- **Import:** [internal/backlogimport](../backlogimport/README.md) does it. `act_as('imported', NULL, NULL, '@claude')` names somebody whom tada does not know. The number, times and authors of an item can be set when it is inserted, and an entry in `backlog_history` can have an earlier time if it says `imported`. `TestImportedItem` shows it.
- **An agent for criteria,** 31.7 [An agent proposes acceptance criteria], can use `ProposeAsAgent`: a proposal takes criteria too, which the tool does not offer. The limit of five is the constant `mostDrafts`. It can also be a pipeline of its own, as the planner is.
- **A new type that tada can do** needs its name in the check of `release_type`, in `workTypes` and in the definition of the pipeline. `TestReleasedTypes` compares the last two.

`make backlog-test` runs the tests of the package, the API, the commands and the start of released items on a throwaway Postgres, one with `RUN=TestTake`. `TestTableOfRights` has every row of the table "Who may do what" in ADR-0038.
