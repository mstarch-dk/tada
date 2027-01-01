# ADR-0038: A shared backlog in Postgres, for people, their assistants and tada's agents

- **Status:** Accepted
- **Date:** 2026-12-22
- **Changed:** 2026-12-31, TASK-56.1: the merge passes a closing note on, and a run starts with the items that its own is linked to
- **Not built:** the move of tada's own backlog, which waits for the owner (29.11 [Export and move])
- **Deciders:** Martin Starch

## Context

tada itself is built with a backlog: epics, dependencies, priorities, acceptance criteria, and notes that later tasks build on. The products that tada works on need the same, from the [user stories](../user-stories.md):

- **It is shared.** A developer works on the same repository without tada, usually with an assistant. Both need one list of what is planned, taken and done.
- **It steers.** Priority and dependencies decide what tada starts next.
- **It informs.** An agent needs the purpose of its item and the results of earlier ones.
- **It grows from the work.** A task often shows the need for another.

The owner ruled out GitHub Issues on 2026-12-22, and wants something that works from the command line and suits AI and git. We found no standard for tasks that common developer tools share.

## Decision

**The backlog of a product lives in tada's Postgres, and nowhere else. One set of rules guards it, with three ways in: the pages, the command line and MCP. People and their assistants write it, agents of tada read it and propose, and only a person releases work to tada.**

```mermaid
flowchart LR
  P["Person"] -- "pages, tada" --> A["api"]
  C["Assistant of<br/>a person"] -- "tada, MCP" --> A
  S["Agent in<br/>a sandbox"] -- "run token" --> G["agentgateway,<br/>mcp-gateway"]
  G --> B["backlog-tools"]
  A --> R["The same rules"]
  B --> R
  R --> D[("Postgres")]
```

### What an item has

The measure is Backlog.md 2.0.5, with which tada itself is built: what its backlog uses must fit without loss. Four things matter for the design:

- **The number** is unique in the repository and never used again, such as `MR-12`.
- **The states drive the runs,** so nobody can add their own. "Blocked" and "ready to begin" are not states: they follow from the relations.
- **Relations:** one `parent`, and any number of `blocked by`, `related` and `discovered from`. A circle is refused. An epic is an item with children.
- **"For a person"** marks work that tada must not begin, such as making an account.

### Backlog.md, function by function

| Backlog.md | tada |
| --- | --- |
| Create, edit, filter, search, order, drafts, archive, questions, taking over knowingly | The same. Archived is `declined`, with a reason. Only an admin deletes |
| JSON with a version, plain text, instructions for agents | The same. Without the instructions, an assistant does not use the backlog well |
| Board, statistics, web pages | The pages of tada, with a map |
| History of the states and the criteria | The history of every field |
| Repair of duplicate numbers and broken links | Not needed: the database refuses them |
| **States of one's own** | **No** |
| **Documents and decisions** as records | **No, only links.** They belong next to the code |
| **State from other branches, work without a server** | **No,** see the consequences |

**Import and export** go through the format of Backlog.md, so there is a way back. An import releases nothing, names what would be lost, and stops at an item that was changed in tada since. Import, export and import again gave the same JSON for all 132 tasks of tada ([differences](../../internal/backlogimport/README.md#import-export-and-import-again)).

### Who may do what

| | Person | Assistant of a person | Agent of tada |
| --- | --- | --- | --- |
| Read and search | From `viewer` | As the person | Its repository only, and only released or finished items |
| Create, edit, link, add notes | From `operator` | Yes | A draft or a note, see below |
| Take an item, change priority, decline | From `operator` | Yes | No |
| Raise a request | From `operator` | Yes | Yes |
| **Release an item, start a run, approve a change, answer a request** | `operator`, `approver`; see below for requests | **No** | **No** |

1. **Releasing is a person's decision about one text,** so no text reaches an agent before a person accepted it (T22). The person confirms a type of [ADR-0006](0006-supported-and-refused-task-types-for-the-mvp.md) and a mode ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)). tada refuses an item that is for a person, lacks a description or needed criteria, or is refused work.
2. **The release covers what the agent gets:** title, text and criteria, and the title and text of the parent. A change of these by an assistant or an agent ends it. One by a person who may release does not.
3. **Releasing an epic releases the open items in it at that moment.** One that is added later needs its own release.
4. **Every write names the version that it read.** If somebody was faster, it is refused. So two people, or a person and tada, cannot take the same item.
5. **Every change is in the history,** with who, when, before and after.

### What tada's agents get

1. **Always, at the start of a step:** the item, its criteria, the parent, the results of the items that it was blocked by, and what became of earlier runs of the item (point 6). An agent cannot forget to ask for these.
2. **On demand:** search and read other items, through the gateway of [ADR-0015](0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md). The repository comes from the run token and never from the call (T14). At the start, a run also gets the numbers and titles of the items that its item is linked to, with a word on which have a note. It can follow these links from item to item, and so trace what was done and decided before.
3. **A closing note:** what was done, what was decided and why, and what was not checked. Other agents get it once a person has approved its change in tada, or merged a pull request that showed the note in full. They get exactly the text that was shown, as an unchecked claim of an earlier run. Nobody has to accept it separately, because notes that wait for a person would mostly stay unused. A note is a kind of memory (T25), so an approver can hide it at any time, and a rejection, a closed pull request or a revert hides it too. In a public repository, the note of an item that is not marked as public is neither shown nor passed on.
4. **Follow-ups are drafts,** at most five for a run. *A starting value.* A person releases, changes or declines them.
5. **Everything from the backlog is marked as data,** also text by people (T01, T04). An item to which an agent has written is hidden from other agents until a person has decided about it.
6. **What became of earlier runs, in tada's own words.** The next run on an item gets how the last one ended, which gates failed, and whether a finding of the reviewer stood. It also gets the reason of the person who last rejected a change of the item, as data. It gets no text of an agent and no output of a check, because a hostile run could steer the next one with them (T25). A reason that was given for an older text of the item is marked as such. A pull request that was closed on GitHub gives no reason. Where agents may read only public items, the reason stays out, and the agent is told so. The page of the release shows what the agent will get.

A planner may write more ([ADR-0051](0051-a-planner-turns-a-specification-into-drafts.md)).

### Requests to a person

**Work and decisions are kept apart.** Work by a person takes time and has a result, so it is an item. A decision is a yes or a no in seconds, such as "may this repository use registry X?". As items, decisions would bury the work.

1. **An item waits for a request as for another item.** One answer can free several, and it covers one item or the whole repository.
2. **Only a person answers,** on the pages: an `admin` if the yes widens what tada or an agent may do, otherwise an `operator`. What an agent asks always counts as widening.
3. **A yes covers exactly what was asked.** If tada can carry it out itself, the page says in tada's own words what will happen, because the question may be text of an agent.
4. **After a no, the items stay blocked** until a person changes or declines them.
5. **tada asks early.** At a release it shows the requests that it can foresee, by fixed rules.
6. **No run waits for the answer to a request.** It ends, its item waits, and the next run gets the answer.
7. **A request cannot open what ADR-0040 closes:** a secret in a change, a protected path or a refused type.

### When tada starts an item

An administrator on the server switches this on for each repository. The item is released and not taken, every request that it waits for has a yes, everything that blocks it is `done`, nothing is paused, and the [limits](0026-limits-of-runs-from-the-baseline-and-three-stops.md) allow it. The highest priority goes first. If the person who released it may not do that any more, the release ends.

### The connection with git

- **The number goes into the branch, the commit and the pull request** on the product.
- **A person's pull request names an item** in a line of its own, `Item: MR-12` or `Completes: MR-12`. `Completes` makes the item `done`, which can let the next one begin. tada reads only this pattern, and only from authors with write access.

## Consequences

- **One truth.** No synchronisation and no conflicts between copies.
- **The backlog needs the server.** Without the VPN or during a failure, nobody can read or change it. An export is the only copy to read then.
- **What Backlog.md gives is lost:** tasks that change in the same commit as the code, work without a network, and `git log` for tasks.
- **Items stay until a person deletes them,** with their criteria and the notes that were passed on. Runs and transcripts keep the periods of [ADR-0027](0027-who-may-read-recorded-data-and-how-long-it-is-kept.md).
- **More text reaches agents,** so an injection has more ways in. The barriers stay the sandbox, the missing outbound channel and the decision of a person. A wrong or hostile note that nobody noticed at the merge reaches later runs until somebody hides it or the change is reverted.
- **tada's own backlog stays in Backlog.md** until this one has proven itself on market-radar.

## Alternatives considered

- **GitHub Issues as the truth.** Every developer knows it. The owner ruled it out. It would also need more rights for tada's app, and put text of agents on public repositories.
- **Backlog.md in the product's repository.** Proven here, readable without a server. But priority and dependencies would start runs from files that a branch can change, and parallel branches would disagree.
- **Two truths that are kept in step.** Every conflict needs a rule, and an error in it starts wrong work.
- **Agents may write everything.** A hostile text could then create, release and order its own work.
- **A read-only folder with the backlog in the sandbox.** Simple. It cannot search a large backlog well or take notes back.

## Revisit trigger

- People keep a second list beside this one, or often cannot reach the server.
- A product comes with a tracker that its team will not leave.
- After the first 30 items: agents hardly read beyond what they get at the start, or most follow-ups are declined.
- A standard for exchanging tasks is used by the common tools.
