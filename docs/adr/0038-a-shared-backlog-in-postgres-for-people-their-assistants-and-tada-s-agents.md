# ADR-0038: A shared backlog in Postgres, for people, their assistants and tada's agents

- **Status:** Accepted
- **Date:** 2026-12-22
- **Deciders:** Martin Starch

## Context

The work on tada itself is steered with a backlog: epics, dependencies, priorities, acceptance criteria, and notes that later tasks build on. Assistants such as Claude Code read and write it all the time. tada offers the products it builds nothing like that. A row in `work_items` has a title, a text and a state. It has no parent, no dependency, no priority and no number that a person could use, and an agent sees only its own item.

What the backlog has to do, from the [user stories](../user-stories.md):

- **It is shared.** A developer works on the same repository without tada, usually with an assistant. Both need one list of what is planned, taken and done.
- **It steers.** Priority and dependencies decide what tada starts next.
- **It informs.** An agent needs the purpose of its item and the results of earlier ones.
- **It grows from the work.** A task often shows the need for another.

The owner ruled out GitHub Issues on 2026-12-22, and wants something that works from the command line and suits AI and git. We found no standard that common developer tools share: [OSLC Change Management](https://docs.oasis-open.org/oslc-domains/cm/v3.0/cs02/part1-change-mgt/cm-v3.0-cs02-part1-change-mgt.html) and [RFC 9253](https://www.rfc-editor.org/rfc/rfc9253.html) define relations between tasks, but our search showed no use of them in such tools. Common to most trackers is a small core: parent, blocked by, related, type, state and priority.

## Decision

**The backlog of a product lives in tada's Postgres, and nowhere else. One set of rules guards it, with three ways in: the pages, the command line and MCP. People and their assistants write it, agents of tada read it and propose, and only a person releases work to tada.**

```mermaid
flowchart LR
  P["Person"] -- "pages, tada" --> A["api"]
  C["Assistant of<br/>a person"] -- "tada, MCP" --> A
  S["Agent in<br/>a sandbox"] -- "run token" --> G["agentgateway,<br/>mcp-gateway"]
  G --> B["Backlog tools"]
  A --> R["The same rules"]
  B --> R
  R --> D[("Postgres")]
```

### What an item has

The measure is Backlog.md 2.0.5, with which tada itself is built. **What tada's own backlog uses must fit without loss.**

| Field | Content |
| --- | --- |
| **Number** | Unique in the repository and never used again, such as `MR-12`. An imported item keeps its number, also one like `TASK-12.20` |
| **Title, description, created by** | As in `work_items` today |
| **State** | One of those of `work_items`. "Blocked" and "ready to begin" are not states: they follow from the relations |
| **Type** | Feature, bug, enhancement, task, chore, docs or spike. Whether tada can do it is a separate question, answered at the release |
| **For a person** | A mark for work that tada must not begin, such as running a migration or making an account. Without it, a person or tada can do the item. Backlog.md has no such field, so an export writes it as the label `for-person` |
| **Relations** | At most one `parent`. Any number of `blocked by`, `related` and `discovered from`. A circle is refused. An epic is an item with children. An item can also wait for a request, see [below](#requests-to-a-person) |
| **Milestone, labels** | One milestone, any number of labels |
| **Priority** | High, medium or low, and an order by hand. A due date if needed |
| **Acceptance criteria** | A numbered list, each open or met. A second list, the definition of done, can have defaults for the repository |
| **Plan, notes, final summary** | Three texts that can be replaced or extended. The final summary is the closing note |
| **Questions** | Numbered, each with its answer, author and time. Items with an open question can be listed |
| **Comments** | Can only be added |
| **Assigned to, taken by** | Any number of people, and the one person, or tada, who works on it now |
| **Links** | References, documentation, decisions, changed files. tada adds runs and pull requests |

### Backlog.md, function by function

| Backlog.md | tada |
| --- | --- |
| Create, view, edit, also several at once; add to a list or remove from it | The same |
| Filter by state, type, priority, label, milestone, parent, assignee; search in all texts | The same |
| What is ready, what is blocked, steps by dependency (`task flow`) | The same. tada starts from it too |
| Drafts: promote and demote. Archive, restore, delete | The same. Archived is `declined`, with a reason. Only an admin deletes |
| Ask and answer; take over from somebody only knowingly | The same |
| JSON with a version, short plain text, instructions for agents (`agent-instructions`) | The same. The instructions matter: without them an assistant does not use the backlog well |
| Board, statistics, web pages | The pages of tada, with the map |
| History of the states and the criteria | The history of every field |
| Several projects (`workspace`) | One server has all repositories |
| Repair of duplicate numbers and broken links (`doctor`) | Not needed: the database refuses them |
| **States of one's own** | **No.** The states drive the runs. An import maps them |
| **Documents and decisions** as records | **No, only links.** They belong next to the code. tada keeps its own in `docs/`, and has none in Backlog.md |
| **State from other branches, work without a server** | **No,** see the consequences |

### Import from Backlog.md, and back

**The import of tada's own backlog is the test of this model.** On 2026-12-22 it has 104 tasks, 184 dependencies, 76 parents, 3 milestones and 45 labels. A first look at the JSON of all of them found no filled field without a place in the table above.

1. **The source is the JSON of `backlog task view`,** which has a version, and not the files. Milestones come from `backlog milestone list`. An unknown version or field stops the import.
2. **A trial run comes first.** It writes nothing, and names everything that would be lost.
3. **Mapping:** To Do becomes `ready`, In Progress `in_progress`, Done `done`, a draft `draft`, and an archived task `declined`. Dates and history keep their times. Names that tada does not know, such as `@claude`, stay as text.
4. **Nothing is released by an import.** Imported text counts as untrusted, like any other.
5. **A second import changes nothing,** and stops at an item that was changed in tada since.
6. **The export writes files that Backlog.md can read.** So it is also the way back, and it can prove the import: import, export, and compare the JSON of both.

*Note 2026-12-23, TASK-29.11 [Export and move]: import and export are built, and the move itself waits for the owner. What the text above left open:*

- *An import needs the role `admin`, because it sets numbers, dates and names. An export needs `operator`. Both are only for a person.*
- *A finished task stays `done`, also when Backlog.md calls it archived after a clean-up. `declined` would block what waits for it.*
- *A second import that finds anything changed, in tada or in Backlog.md, is refused as a whole and names it.*
- *Import, export and import again gave the same JSON for all 132 tasks of tada. The [list of differences](../../internal/backlogimport/README.md#import-export-and-import-again) has what lies outside that JSON, and what other projects can lose.*

After the change to tada, the old files are only for reading. The numbers stay valid, because commits, ADRs and code name them in about a thousand places.

### Acceptance criteria of the epic

The epic is TASK-29 [Shared backlog] in Backlog.md.

- [ ] The whole backlog of tada is imported from Backlog.md, and the trial run names no loss
- [ ] Exported again and read by Backlog.md, it gives the same JSON, except for differences that are listed and that the owner accepted
- [ ] Every row of the table above without "No" is shown by a test
- [ ] An assistant does one real task of tada from start to end with only the new backlog: find, take, plan, ask, tick criteria, sum up
- [ ] No imported item can start before a person releases it

### Who may do what

| | Person | Assistant of a person | Agent of tada |
| --- | --- | --- | --- |
| Read and search | From `viewer` | As the person | Its repository only, and only released or finished items |
| Create, edit, link, add notes | From `operator` | Yes | A draft or a note, see below |
| Take an item | From `operator` | Yes | No, tada does it |
| Change priority, decline | From `operator` | Yes | No |
| Raise a request | From `operator` | Yes | Yes |
| **Release an item to tada, start a run, approve a change, answer a request** | `operator`, `approver`; see below for requests | **No** | **No** |

1. **Releasing is a person's decision about one text.** The person confirms one of the types of [ADR-0006](0006-supported-and-refused-task-types-for-the-mvp.md), and an item without one, or one that is for a person, cannot be released. The release is a mark beside the state, and replaces the start of each single run: tada may start a released item later by itself. A change of the title, text or criteria ends the release. This keeps the rule that no text reaches an agent before a person accepted it (T22).
2. **An assistant gets a token of its own,** made by a person who is logged in. It names both, has no more rights than the person, and lacks the last row. It ends like a session of the person ([ADR-0019](0019-dex-for-people-and-own-credentials-for-each-run.md)); *changed on 2026-12-23, see the note*. Every entry in the history says "by the assistant of".
3. **The limit only holds if the assistant cannot use the person's own session.** The command line keeps that in a file, and an assistant on the same account can read it. So people release and approve on the pages, and keep only the token of the assistant where it works.
4. **Every write names the version that it read.** If somebody was faster, it is refused. Two people, or a person and tada, cannot take the same item.
5. **Every change is in the history,** with who, when, before and after.

*Note 2026-12-23, TASK-29.4 [MCP for assistants]: the token is built, and [Work with an assistant](../assistants.md) says how to use it. What the text above left open:*

- *A token lives longer than a session. It ends 30 days after it was made, after 7 days without use, or when its person ends it. The owner decided this and both numbers on 2026-12-23, because a person renews it by hand: make one, and paste it where the assistant works. The cost is that a stolen token works for up to 30 days if it is used at least every 7 days, with the rights of an assistant only ([T32](../threat-model.md#t32-misled-assistant-of-a-person)).*
- *A login, a logout or the end of the session does not end a token. The roles of the person count at each request.*
- *An assistant has a list of what it may do, and everything else is refused. So a new action is closed to it at first. Transcripts are refused too, although it could read them as the person.*
- *The MCP server is a command, `tada mcp`, and not an address of `api`. It reads the token for each call, so a new one needs no change in the settings of the assistant, and it finds the repository from the checkout.*

*Note 2026-12-25, TASK-37 [All of tada through an assistant], not built yet: should tada have a chat? The owner decided:*

- *The conversation with tada is the one with the person's own assistant, through `tada mcp` and `api`. Its tools are to cover all that an assistant may read already: also runs, changes, plans and requests, and not only the backlog. This needs no new right.*
- *An assistant prepares a decision and hands over the address of the page. It never makes the decision, also not after a "yes" in the conversation: tada sees only what the model sends, and hostile text can mislead a model ([T32](../threat-model.md#t32-misled-assistant-of-a-person)).*
- *The gateway for tools stays for runs only. Its calls belong to a run, with its token, its list of tools and its budget, and a conversation of a person has none of these.*
- *There is no chat on the pages of tada, as [ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md#where-the-interaction-happens) says. It would need a way from `api` to a model, a budget outside runs, a place for the conversations and an entry in the threat model, and somebody with an assistant would gain little.*

### What tada's agents get

1. **Always, at the start of a step:** the item, its criteria, the parent, and the results of the items that it was blocked by. An agent cannot forget to ask for these.
2. **On demand, through the gateway of [ADR-0015](0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md):** search and read other items. The repository comes from the run token and never from the call (T14).
3. **A closing note:** what was done, what was decided and why, and what was not checked. The approver sees it with the change. Other agents see it only after the approval, because a note is a kind of memory (T25).
4. **Follow-ups are drafts** with the relation `discovered from`. A person releases, changes or declines them. A run may propose at most five. *This number is a starting value.*
5. **Everything from the backlog is marked as data,** also text by people and other agents (T01, T04).

*Note 2026-12-23, TASK-29.8 [Closing notes and follow-ups]: points 3 and 4 are built. What the text above left open:*

- *The agent writes the note with a tool, `note`, and not in its last message, so that each of the three parts must be there. A note that is incomplete is refused at once.*
- *A run without a note does not fail, and its change can be approved. The approver sees that there is none. Later agents get nothing from that run.*
- *The approval counts for the text that the approver saw. The database compares it at each reading, so a later change hides the note again. So do a rejection, an approval that is taken back and a pull request that is closed.*
- *The note does not go into the summary of the item, which belongs to people. It stands beside it.*
- *The same proposal again, also from the next run for the item, gives the draft that exists, and does not count.*
- *Likely duplicates come from the text search of Postgres. It finds the same words, and not the same meaning.*

*Note 2026-12-23, TASK-29.10 [Planner]: an agent can turn a specification into an epic with drafts. How, and why so:*

- *A person starts it, with `tada plan` and an item or a file. It is an ordinary run with a pipeline of its own, `planner`, so budgets, stops, pauses, the transcript and the audit log are the same. An assistant cannot start it, and tada never does so by itself.*
- *tada cuts the specification into numbered parts by fixed rules: paragraphs, entries of lists, rows of tables, blocks of code. The agent has to name for each part the items that do it, or a reason why none does. tada finds a part that the plan forgets, and writes both lists at the top of the epic. No check says whether an item does all that its part asks for. That stays with the person.*
- *A plan is stored also when it has faults. The owner decided this on 2026-12-23, instead of the first version, which refused such a plan: an incomplete plan is a start that a person can work with. Code still finds every fault: a forgotten part, more than 20 items, an item over 400 lines, missing criteria, an unknown type, a wait that cannot be. They stand first on the epic and at the item, and the agent gets them back. It may send the whole plan again in the same run, and the last version counts. Each version is stored completely or not at all, so a crash leaves no half of one. What an earlier version had more is declined with a reason. If a person has already changed something in the plan, the agent cannot replace it any more.*
- *More than 20 items are only a fault, because 21 can be right. 100 are a hard stop against an agent that runs wild, next to the budget of the run. A specification has at most 150 parts. The limit of five in point 4 stays for every other agent. Each item states its type of [ADR-0006](0006-supported-and-refused-task-types-for-the-mvp.md) and an estimate of its lines. The estimate is the agent's own, and the gates measure the real change. An item of a refused or an unknown type is for a person, by code. An item of a plan without criteria cannot be released, whatever was done to its text, until somebody adds one.*
- *All of it are drafts. A wait that would close a circle is left out and named as a fault. Afterwards the specification needs a person, and is not released.*
- *A second run for the same specification is refused while its epic or a draft in it is open: declining them is the decision to plan again. An assistant of a person can do the same work step by step ([story 7](../user-stories.md#7-share-the-backlog-with-manual-work)), but nothing then finds a forgotten part.*
- *Until a person approves a plan, they can send an agent to change it: see the next note.*

*Note 2026-12-23, TASK-29.12 [Rework a plan]: a person can have an agent change a plan with a request, any number of times, until they approve it. How, and why so:*

- *This is one narrow exception to the rule of TASK-29.8 [Closing notes and follow-ups] that an agent changes no other item. The owner decided it. The agent of a rework may change the drafts of that one plan, and nothing else in the backlog: nothing that is ready, released, started or finished, and no draft outside the plan. The database is asked for the plan of the run and the state of each item at every call, and nothing that the agent sends can choose another one.*
- *A person starts each round with `tada rework` and a request, or with a new text of the specification. Each round is a run of the pipeline `rework`, with its own budget. An assistant and an agent cannot start one.*
- *The agent works in small steps: add, change, move or remove one item, or change the summary. So a plan of any allowed size fits through the gateway, which passes at most 256 KiB for a call unless whoever runs tada sets another limit. The planner has the same steps, so a first plan can grow beyond one call too.*
- *Every finished step stays, also when the run ends in the middle. The alternative, to keep nothing of such a round, throws away work that was paid for, and needs a second copy of the plan. The page of the plan says that the round did not end normally. tada finds the faults again after every step, so they are right also then.*
- *A removed item is declined with the reason of the agent. What waited for it waits for what it waited for.*
- *The agent may change an item that a person has edited, and the overview of the round marks it. Each change names the version that the agent has read. If a person has changed the item since, nothing is written and the agent gets the new text. A draft that a person added to the epic belongs to the plan, so the agent may change that too.*
- *Only a person approves a plan, on its page, and only the versions that they saw. An approval makes the epic and its drafts ready, and ends the rights of an agent that still works on it. Releasing stays a decision of its own. After an approval no agent can change the plan again, also if somebody makes its items drafts once more.*
- *A new specification keeps what a part covers when its text is still there. tada tells the agent which parts are new and which items covered parts that are gone, and the faults count for the new text from the beginning of the round.*
- *The hard stop of 100 items counts all rounds together, with what was removed. More than 20 open items stay a remark.*
- *An agent can now write into an item after a person has decided about it, so that decision no longer covers the text. `agent_items` shows an item to other agents only when a person decided after the last text that an agent wrote.*

### Requests to a person

*Added on 2026-12-22, after the first version was accepted.*

**Work and decisions are kept apart.** Work by a person takes time and has a result, so it is an item. A decision is a yes or a no in seconds, such as "may this repository use registry X?". As items, decisions would bury the work.

| A request has | |
| --- | --- |
| Question and reason | One question that a yes or a no answers |
| Asked by | A person, an assistant or a run |
| Scope | One item or the whole repository. The widest sensible one is proposed, so that nobody is asked twice |
| Waiting items | Any number. One answer can free several |
| Answer | Yes or no, by whom, when and why. It can be withdrawn, which counts for what has not begun yet |

1. **An item waits for a request as for another item,** and "why is this blocked?" shows both. A request never waits for anything. If a decision needs work first, that work is an item.
2. **Only a person answers,** on the pages: an `admin` if the yes widens what tada or an agent may do, otherwise an `operator`.
3. **A yes covers exactly what was asked.** If tada can carry it out itself, the page says in tada's own words what will happen, because the question may be text of an agent. Otherwise the yes is only recorded, and doing it is an item for a person. A new registry is such a case: it needs a pull request to tada ([ADR-0021](0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md)).
4. **After a no, the items stay blocked** until a person changes or declines them.
5. **tada asks early.** At a release it shows the requests that it can foresee for all chosen items.
6. **No run waits for an answer.** If the need shows only during the work, the run ends, its item waits, and tada takes the next one. The same question is not asked twice.
7. **A request cannot open what [ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md) closes:** a secret in a change, a protected path or a refused type.

### When tada starts an item

It is released, not for a person, not taken, every request that it waits for has a yes, everything that blocks it is `done`, nothing is paused, and the [limits](0026-limits-of-runs-from-the-baseline-and-three-stops.md) allow it. The highest priority goes first. An item that fails goes to a person and holds up only what depends on it.

### The connection with git

- **The number goes into the branch, the commit and the pull request** of tada.
- **A person's pull request names an item** in a line of its own: `Item: MR-12`, or `Completes: MR-12`. `integrations` finds it when it reads merged pull requests. As in [ADR-0018](0018-tada-ends-at-the-merged-product-pull-request.md), it reads only this fixed pattern, and only from authors with write access. `Completes` makes the item `done`, which can let the next one begin.
- **An export writes the backlog as Markdown,** in the format of Backlog.md, for reading, for backup and for leaving tada. Only a person starts it, because a public repository would publish text of agents (T12). It is a copy: tada does not follow later changes in it.

*Note 2026-12-23, TASK-29.5 [Pull requests complete items]: the first two points are built. "The branch, the commit and the pull request" are those on the product; branches and commits in staging keep only the id of the run ([promotion.md](../architecture/promotion.md#the-number-of-the-item)).*

*Note 2026-12-26, TASK-30.4 [Modes]: an assistant may also pass on the answer of its person to a question of a run ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)). It is the first action after see and change the backlog.*

*Note 2026-12-22, built on 2026-12-26 with TASK-30.4 [Modes]: a release has a mode: `auto`, `plan` or `manual`. A change of the text by a person who may release no longer ends the release; one by an assistant or an agent still does ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)).*

*Note 2026-12-23, TASK-29.6 [Release and start by itself]: the release, the start and the requests of a run are built. What the text above left open:*

- *An administrator on the server switches the start on for each repository, with the agent and model to use. Until then nothing starts by itself.*
- *A release covers the text of the parent too, because the agent gets it. The page shows it, and a change of it by an assistant or agent ends the release of the items below.*
- *An epic is not released itself. The release of an epic is that of the open items in it at that moment; one that is added later needs its own.*
- *Note 2026-12-25 (21.14): the release also refuses an item without a description, a feature without criteria, and [work of a refused type](0006-supported-and-refused-task-types-for-the-mvp.md#how-it-is-enforced). A person who changes a released text to one of these ends its release.*
- *tada foresees requests by fixed rules, without a model: the text names a protected file, or a registry that the mirror does not have. If nobody answers them on the page, the release raises them.*
- *An agent asks with the tool `ask`. Its requests always count as widening, so an administrator answers. The item keeps its release, and the next run gets the answer.*
- *If the person who released an item may not do that any more when it would begin, the release ends.*

## Consequences

- **One truth.** No synchronisation and no conflicts between copies.
- **The backlog needs the server.** Without the VPN or during a failure, nobody can read or change it. The export is the only copy to read then.
- **What Backlog.md gives is lost:** tasks that change in the same commit as the code, work without a network, and `git log` for tasks.
- **Items must live longer.** [ADR-0027](0027-who-may-read-recorded-data-and-how-long-it-is-kept.md) deletes a work item 180 days after its last use. A backlog needs finished items as knowledge, so items, criteria and approved notes stay until a person deletes them. Runs and transcripts keep their periods. ADR-0027 has a note about it.
- **Two readings in one step can differ,** because the backlog changes meanwhile. The fixed part at the start does not ([ADR-0033](0033-a-step-gets-its-inputs-when-it-begins.md)), and `tool_calls` records the rest.
- **The gateway comes earlier.** 21.17 [MCP gateway] gets the backlog as its first tool. A person's assistant does not wait for it.
- **More text reaches agents,** so an injection has more ways in. The barriers stay the sandbox, the missing outbound channel and the approval. The threat model needs an entry for a hostile item, a hostile note and an assistant that was misled.
- **tada's own backlog stays in Backlog.md** until this one has proven itself on market-radar and the epic's criteria are met. Then it moves once. It is a backlog for people and assistants at first: agents of tada may not work on tada before the conditions of [ADR-0016](0016-protected-paths-and-dogfooding-rules.md) are met.
- **The first step is larger** than a few columns: several new tables, and a command line about as wide as that of Backlog.md. The trial run of the import shows early what is missing.
- When it is built, [schema.md](../architecture/schema.md), [services.md](../architecture/services.md), [pipeline.md](../architecture/pipeline.md) and [agent-run.md](../architecture/agent-run.md) change.

**Order of work.** Steps 1 and 2 are useful for manual work alone.

1. Data, rules, API and command line, with the trial run of the import from the start
2. MCP for assistants, with their token
3. tada starts the next released item by itself
4. The tools for agents through the gateway: reading first, then notes and follow-ups
5. A map of the backlog, then the planner
6. Import and export completed, and tada's own backlog moved

**Not proven yet:**

- **Answered 2026-12-23 (29.7):** how the identity of the run gets from agentgateway to the backlog tools. agentgateway sets the headers `X-Tada-Run` and `X-Tada-Repository` from the checked token and removes what an agent sent. The tools refuse everybody without their key, and take nothing from the arguments
- Whether an assistant works better with the command line or with MCP. Both exist since 29.4. Backlog.md has given up its MCP server for its command line
- **Answered 2026-12-23 (29.11):** whether the export can give everything back to Backlog.md, such as the history. It can for what came from Backlog.md. What tada has beyond it, such as requests and releases, goes into a file beside
- **Answered 2026-12-23 (29.7):** which service runs the tools for agents: `backlog-tools`, a small service of its own. `api` keeps refusing run tokens, and `mcp-gateway` does not judge its own answers. It sees no token at all, only what agentgateway says about it

## Alternatives considered

- **GitHub Issues as the truth.** It has sub-issues and dependencies, and every developer knows it. The owner ruled it out. It would also need more rights for tada's app ([ADR-0025](0025-a-small-private-github-app-is-tadas-only-credential-for-github.md)), and text of agents on public repositories.
- **Backlog.md in the product's repository.** Proven here, readable without a server, and in every checkout. But priority and dependencies would start runs from files that a branch can change, states would need commits, and parallel branches would disagree.
- **Two truths that are kept in step.** Each side keeps its tool. Every conflict needs a rule, and an error in it starts wrong work.
- **MCP as the only way in.** One interface less. People and scripts need a command line anyway, and a client without MCP could not take part.
- **Everything through the gateway for agents, also for assistants.** One entrance. But it checks tokens of runs, and an assistant acts for a person.
- **Agents may write everything.** Less work for people. A hostile text could then create, release and order its own work.
- **A read-only folder with the backlog in the sandbox.** Simple, and it needs no gateway. It cannot search a large backlog well or take notes back. It is the fallback if 21.17 is delayed.

## Revisit trigger

- People keep a second list beside this one, or often cannot reach the server.
- A product comes with a tracker that its team will not leave. Then an import or an adapter needs its own decision.
- After the first 30 items: agents hardly read beyond what they get at the start, or most follow-ups are declined.
- A standard for exchanging tasks is used by the common tools.
- Somebody who should use tada has no assistant. Then a chat on the pages is worth a decision, with the rights of an assistant and not those of the person.
