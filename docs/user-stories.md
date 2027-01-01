# User stories

**What does somebody who wants software built do with tada (Think, Architect, Develop, Assure), and how far does tada get them today?** Written from the side of the user, on 2026-12-22 at commit 98eb811. The owner accepted the backlog ([ADR-0038](adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md)) on the same day, and then one general pipeline ([ADR-0039](adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md)) and unattended work with modes ([ADR-0040](adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)). The other [changes at the end](#what-i-would-change) are a proposal.

## The promise

> I keep one backlog for my product. I describe what I want, and tada helps to turn it into work items. I decide what matters and what tada may do. It works through that while I do something else, or build other items myself, and brings me changes that I can trust enough to decide on quickly.

Everything else in tada serves this: isolation, checks, definitions, and the measuring of models.

**Today tada keeps the last part of the promise, for one bug at a time.** It has no backlog to steer by, cannot build a feature, and its agents know nothing beyond their own item.

## Who uses it

| Role | Wants |
| --- | --- |
| **Product owner** | Steer: decide what is built, in which order, and what is dropped |
| **Operator** | Release work to tada, answer questions, follow progress |
| **Developer** | Work on the same product without tada, usually with an assistant such as Claude Code |
| **Approver** | Decide about a finished change quickly and safely |
| **Owner** | Decide which repositories, models and money tada may use |

Today one person has all of these roles. **Agents and assistants are users of the backlog too:** they read it to do good work, and leave behind what they learned.

## The flow

**The backlog is the centre. Everything starts there and comes back to it.**

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart TB
  spec["4 Specification"]
  plan["4 tada proposes<br/>items"]
  person["2, 3 Person writes,<br/>orders, declines"]
  assistant["7 Developer<br/>and assistant"]
  backlog[("Backlog")]
  release["5 Answer questions,<br/>release to tada"]
  work["6 tada works<br/>on the next item"]
  product["12 Pull request<br/>on GitHub"]
  decide["11 Decide<br/>and merge"]
  drafts["9 Drafts of<br/>follow-ups"]

  spec --> plan
  plan --> backlog
  person --> backlog
  assistant <-->|"take, finish"| backlog
  backlog --> release
  release --> work
  backlog -->|"8 context"| work
  work --> product
  work --> drafts
  product --> decide
  decide -->|"done, notes"| backlog
  drafts --> backlog

  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  class spec,person,assistant,release,decide person
  class plan,work,product,drafts service
  class backlog store
```

The numbers are those of the stories. Yellow is done by people, blue by tada. All boxes exist, some only in part: the table below says how far each story is.

## The stories

| # | Story | Today | Planned in |
| --- | --- | --- | --- |
| 1 | [Connect a repository](#1-connect-a-repository) | Works, by hand | DRAFT-5 [Connect a repository] |
| 2 | [Put work into the backlog](#2-put-work-into-the-backlog) | Works; tada itself does bugs only | Features with the pipeline of [ADR-0039](adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md) |
| 3 | [Steer with the backlog](#3-steer-with-the-backlog) | Works | – |
| 4 | [Turn a specification into items](#4-turn-a-specification-into-items) | On the command line, not on the pilot | – |
| 5 | [Settle questions, then release](#5-settle-questions-then-release) | Partly | 21.15 [Clarification], 31.7 [Agent proposes criteria] |
| 6 | [Let tada work alone](#6-let-tada-work-alone) | Partly | 30.1 to 30.4 of TASK-30 [Unattended work] |
| 7 | [Share the backlog with manual work](#7-share-the-backlog-with-manual-work) | On the command line and by MCP | 29.11 [Move of the backlog], 37 [All of tada through an assistant] |
| 8 | [Give agents the context](#8-give-agents-the-context) | Built, tried once on the pilot | 21.10 [Independent reviewer] |
| 9 | [Turn findings into follow-ups](#9-turn-findings-into-follow-ups) | Built, tried once on the pilot | – |
| 10 | [See the work, and step in](#10-see-the-work-and-step-in) | Partly | 21.18 [Live steering], 37 [All of tada through an assistant] |
| 11 | [Decide about a change](#11-decide-about-a-change) | Works, for tests only | 21.10 [Independent reviewer], 21.23 [General pipeline] |
| 12 | [Get the change into the product](#12-get-the-change-into-the-product) | Built, not yet used for real | 12.20 [Integrations on the pilot], 21.19 [PR follow-up] |
| 13 | [Know when a goal is reached](#13-know-when-a-goal-is-reached) | Missing | DRAFT-6 [Know when a goal is reached]; 21.16 [Acceptance traceability], for single items |
| 14 | [Stay in control](#14-stay-in-control-of-money-and-risk) | Works | – |
| 15 | [Not choose a model](#15-not-have-to-choose-a-model) | Partly | 21.28 [Comparison], DRAFT-9 [Proof before a change counts] |

How the backlog is built, and who may do what in it, is decided in [ADR-0038](adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md). The work is TASK-29 [Shared backlog], which covers the backlog parts of stories 2 to 4 and 6 to 10.

### 1. Connect a repository

*As an owner, I want to connect a repository once, so that all later work starts in an environment where its tests already run.*

- [x] A readiness report says whether it builds, whether the tests pass, and whether CI could leak a secret
- [x] I decide which model providers may see the code
- [ ] tada drafts the environment, and I only confirm it
- [ ] A private repository works

**Today:** somebody writes a [specification of the environment](../internal/environment/README.md#add-a-repository) and commits it to tada. A repository without passing tests is "not ready", so **tada cannot start new software from an empty repository**.

### 2. Put work into the backlog

*As an operator, I want to write down a bug, a small feature or an idea in my own words, so that it is not lost and tada can work on it later.*

- [x] A bug is handed over as a text file, with one command
- [ ] So is a small feature, a refactoring or a missing test. *Built and [reviewed](admin/security-review.md#the-general-pipeline). A real model may do it only in a repository that the owner names, and none is named yet*
- [x] An item gets a short number that I can use in conversation, such as `MR-12`
- [x] It has what a good task needs: description, acceptance criteria, plan, notes, questions with answers, labels and links
- [x] I can do it on a page, on the command line, or by asking my assistant
- [x] Work that only a person can do has its place there too, and tada never begins it
- [x] Files of a refused type, such as a database migration, stop the change
- [ ] tada recognises refused work before an agent spends money on it

**Today:** `tada item create` stores an item with all of this, also one for a person, on the command line, and the [pages](../web/README.md) have a form for it (29.9 [Pages with a map]). The [general pipeline](guide/runs.md#which-pipeline) does bug fixes, small features, added tests and refactorings: the agent chooses how to work, and tada chooses what has to be proven ([ADR-0039](adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md)). It works from the release to the approval, so far only with a script in place of a model. **Until its security review is done, tada can repair software, but not build it.**

### 3. Steer with the backlog

*As a product owner, I want to order, connect and drop work, so that tada always does what matters most now.*

- [x] Items belong to a larger goal, an epic
- [x] I can say that one item needs another first
- [ ] I set priorities, and tada follows them for what it starts next
- [x] I can decline an item with a reason, and it stays readable
- [ ] I can change direction at any time, without stopping what already works well
- [x] I see who changed what, and when

**Today:** all of this works on the pages and [on the command line](guide/commands.md#items). tada begins the released items in the same order, where an administrator has switched that on.

### 4. Turn a specification into items

*As a product owner, I want to hand over a description of a larger solution, so that tada proposes the epic and its items, and I can check them before anything is built.*

- [x] tada reads the specification, the code and the backlog, and proposes drafts with acceptance criteria and dependencies
- [x] Each item is small enough for one reviewable change, today at most 400 lines, or says that it is too large
- [x] Each part of the specification leads to an item, or is listed as not covered
- [x] I also get a plan that is incomplete or too large, with its faults first
- [x] I can have an agent change the plan with a request, as often as I need, until I approve it
- [x] Work that tada refuses, such as migrations, infrastructure and login, is there **as work for a person**, at the right place in the order
- [x] When the specification changes, tada proposes what that means for the items that are left

**Today:** an operator starts [`tada plan`](guide/backlog.md#let-an-agent-plan) with an item or a file. The result is an epic with drafts, and says first what is wrong with the plan and which parts of the specification nothing covers. An item without criteria cannot be released. tada finds a part that is forgotten, and not whether an item does all of its part. The number of lines is an estimate of the agent. It was only tried with a scripted model, so nobody knows yet how good the plans of a real one are. With [`tada rework`](guide/backlog.md#let-an-agent-plan) they ask for a change, or give a new text of the specification, as often as needed. The page of the plan shows the faults and what each round changed, and there a person approves it. That releases nothing. There is no button on the pages that starts an agent.

### 5. Settle questions, then release

*As an operator, I want tada to ask everything that it can foresee early, so that I can release several items at once and leave.*

- [x] tada proposes acceptance criteria when I ask, and I take over what fits
- [ ] The release confirms the criteria
- [ ] Questions about several items come together
- [x] I see an estimate of the cost
- [x] I release items to tada, one, many or a whole epic, and only a person can do that
- [x] With the release I see the decisions that tada will need from me, and answer them at once
- [ ] With the release I choose how much tada involves me: `auto` never, `plan` once before the work, `manual` at each decision
- [ ] In `auto`, the agent takes the most sensible reading of what is unclear and notes it

**Today:** the operator reads the items on one page, answers there what tada foresees by a few fixed rules, and releases them. The page names a missing description, type or criterion, holds back [work that tada does not do](guide/backlog.md#work-that-tada-does-not-do), and shows likely duplicates and the probable cost. The operator alone judges whether a text is clear. An agent that lacks a decision asks for it, which ends its run until a person has answered.

### 6. Let tada work alone

*As an operator, I want to release work in the evening and find pull requests in the morning, even if not all of them are usable, so that my time does not grow with the number of items.*

- [x] Runs wait for a free place and for money of the day, and then begin by themselves
- [x] A failed check goes back to the agent, up to three tries
- [x] An item begins when what it needs is done
- [x] One failed item does not stop the independent ones
- [ ] When the product changes, tada checks waiting changes again by itself
- [ ] In `auto`, no step between the release and the pull request waits for me. An item that waits in another mode does not hold up the rest
- [ ] Each independent item gets its own pull request, and none waits for the merge of another
- [x] Work that did not pass everything comes as a draft that says what is missing
- [x] In the morning, one screen shows what is ready, what is a draft, what was left and what it cost

**Today:** two runs work at a time, and released items follow by themselves. After a comment, a failed check or a conflict with `main`, tada works on the pull request again. In a repository [with the permission of the owner](admin/unattended.md), each change becomes a pull request of its own without an approval in tada, and an unfinished one a draft. `tada status` shows [what the night left](guide/runs.md#after-a-night). What is still missing:

- **No real model works in the pipeline for this** until the owner [allows it for a repository](admin/repositories.md#a-real-model-in-the-general-pipeline).
- **A change that no longer fits before it has a pull request [goes to a person](../internal/promotion/README.md#limits).**
- **Nobody is told** that a run needs them. The operator has to look.

### 7. Share the backlog with manual work

*As a developer, I want to use the same backlog as tada when I work on the product myself, so that we neither do the same work twice nor lose track of each other.*

- [x] My assistant reads and writes the backlog, with the command line or MCP
- [x] I take an item, and tada leaves it alone, and the other way round
- [x] My pull request names the item, and the merge completes it
- [ ] An item that I finish lets tada begin what waited for it
- [x] My assistant cannot release work to tada or approve a change
- [ ] It can do what Backlog.md does for tada today, except for [listed differences](adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md#backlogmd-function-by-function)
- [x] I can move an existing backlog in from Backlog.md, with its numbers, dependencies and history, and export it again

**Today:** an assistant can use the [command line](guide/commands.md#items), and `tada agent-instructions` tells it how. It can also use MCP, and with it read runs, plans, changes and requests, so that it can say what waits for its person (37.1 [Assistant reads runs and changes]). It prepares a release or another decision and gives the address of the page, where I decide (37.2 [Prepare a decision]). I can begin the usual conversations by a name from a menu (37.3 [Conversations as prompts]). It has [a token of its own](assistants.md), with which releasing, starting a run and approving are refused (29.4 [MCP for assistants]). That holds only if the session of the person is not where the assistant works. An item that a person took cannot be started by tada, and the other way round. A merged pull request with the line `Completes: MR-12` makes the item done, and frees what waited for it (29.5 [Pull requests of people]). **This story is useful even without any agent of tada,** so it can be tried early. A backlog of Backlog.md can be [imported and exported again](../internal/backlogimport/README.md). On a copy of tada's own backlog, that gave the same JSON for every task. The move itself waits for the owner (29.11 [Export and move]).

### 8. Give agents the context

*As an operator, I want an agent to know why its item exists and what was decided before, so that it does not have to guess and I do not have to repeat myself.*

- [x] Each agent gets its item, the criteria, the epic, and the results of what the item depends on
- [x] It can search and read the released and finished items of its repository
- [x] It leaves a closing note: what was done, what was decided and why, and what was not checked
- [x] I see the note when I decide, and later agents can read it after that
- [ ] The reviewer sees the same purpose and criteria as the implementer

**Today:** an agent gets its item with the criteria, the epic and the results of what blocked it, and has [tools](../internal/backlogtools/README.md) to search and read the backlog, to ask a person and to leave a closing note. I see the note with the change, and also when there is none. My approval or my merge passes it on to later agents, and I can hide it (29.8 [Notes and follow-ups], 56.1 [The merge passes notes on]). A real model wrote its first ones on the pilot on 2026-12-28, in a rehearsal, so nobody knows yet how useful they are. The tools are blocked there again until the owner lets agents have them.

### 9. Turn findings into follow-ups

*As a product owner, I want an agent that notices further work to propose it, so that nothing is lost and its own change stays small.*

- [x] A proposal is a draft with a link to the item where it was found
- [x] I release, change or decline it, and nothing starts by itself
- [x] Likely duplicates are shown
- [x] The number of proposals of a run is limited

**Today:** an agent proposes at most five drafts for each run, with the [tool](../internal/backlogtools/README.md) `propose`. The page of a draft shows items with similar words, also declined ones. It misses duplicates that use other words. On the pilot, an agent proposed its first draft on 2026-12-28; the tools are blocked there again.

### 10. See the work, and step in

*As a product owner, I want to see at a glance where the work stands, so that I know where I am needed.*

- [x] I see each run with its state and cost, on a page or the command line
- [x] I can send a working agent a message, or interrupt it
- [x] A map shows epics, items and dependencies, with what works, what waits for me, and what is blocked and why
- [x] Each item shows its runs, its pull request and its cost, also for work by people
- [x] One list shows what waits for me, with quick decisions apart from real work. I answer there, and my assistant can prepare the answer
- [x] I can change the mode of an item at any time
- [ ] *Later:* I see early whether a run goes in a sound direction, or needs more of my attention (30.5)
- [x] I can pause a run and let it go on, on its page too
- [x] I can take a run over on my own machine, and hand it back

**Today:** a map shows the epics with their items, what is done, in progress and blocked, and by what. Above it is what waits for a person, with the reason, and which items free the most. The page of an item has everything about it, also the pull requests of people, and there it can be changed. Items are released on a page, and requests answered there. A run is steered on its page, and cannot be started there. A person who takes a run over goes on in their own clone, with the command `tada`. tada does not know what the time of people costs.

### 11. Decide about a change

*As an approver, I want to decide once, on the pull request at GitHub, and see there what changed for the user and what speaks against it, so that I need only minutes and no knowledge of the code.*

- [x] A short explanation in plain words, with before and after
- [x] The difference, the result of each check, and what was not checked
- [x] My approval counts for exactly this change
- [ ] A second model has looked for faults that the tests miss
- [ ] I see which acceptance criterion is shown by which test
- [ ] Assumptions, changed tests and new packages come first
- [ ] When I comment on the pull request, tada tries again with it

**Today:** this is the strongest part, but it is in tada and not on the pull request. Its gap is known: in the [baseline](research/success-criteria.md#what-the-baseline-says), 3 of 12 patches gave wrong results although all tests passed. The reviewer works in the general pipeline, which a person can start by hand and which does not lead to a pull request yet.

### 12. Get the change into the product

*As an operator, I want my merge to be the last thing that I do, so that the next item can build on it.*

- [x] tada opens the pull request with exactly the change that it checked
- [x] Only a person merges, always by hand and in every mode. The rules on GitHub refuse tada
- [x] After a merge, it brings the next pull request up to date, which its gates have checked before
- [x] tada notices the merge, and later a revert
- [ ] It does so on the real GitHub for a real repository
- [ ] tada reacts to failed CI and to review comments

**Today:** tested with a stand-in, and in a test repository at GitHub, where the pilot opened a pull request on 2026-12-26 that a person merged. No change of a real product has gone through.

### 13. Know when a goal is reached

*As a product owner, I want tada to compare the result with what I asked for, so that "all items are done" also means "I have what I wanted".*

- [ ] Each acceptance criterion of the epic is shown as met, not met or not checked
- [ ] The parts are tested together, not only one by one
- [ ] What is missing becomes drafts of new items
- [ ] A short report says what was built, what it cost and what is left for me

**Today:** nothing. A work item is done when its pull request is merged.

### 14. Stay in control of money and risk

*As an owner, I want limits that hold without me, so that I can let tada work unattended.*

- [x] Limits for a run, for a day, for time and for the number of runs
- [x] Stop one run, a repository or everything
- [x] An agent has no credentials for GitHub or a model provider, and reaches only what it needs
- [ ] A budget for an epic

**Today:** built and tested. It is what makes the promise responsible, and needs little more.

### 15. Not have to choose a model

*As an operator, I want tada to use a good model by default, so that I think about my software and not about models.*

- [x] The owner sets a model for each role once
- [x] The operator can override it, but never has to
- [ ] A better model is tried on known cases before it becomes the default

**Today:** an administrator sets the models with [`tada models`](admin/models.md), for all repositories or for one, and a start needs no `--model`. tada refuses a combination that is not allowed before it costs anything. **This is where measuring models belongs: behind the scenes, for the owner,** to choose a default and to notice when it gets worse. [`tada scoreboard`](admin/models.md#see-which-models-did-good-work) and the page *Models* show how much work of each model was accepted, and what that cost. No real run is in it yet. Models get different items there, so nothing compares them on the same known cases before one becomes the default. 21.28 [Comparison] is to do this.

## An example from start to end

This is what to build towards. *Specification: "Customers can export their invoices as a CSV file, filtered by month."*

1. The product owner hands over the text. tada drafts an epic with four items: an index in the database, select invoices by month, write the CSV, and the download address. The first is a migration, so it is marked **for a person**, and the second waits for it.
2. With the drafts, tada asks which columns are wanted, and what happens in a month without invoices. The product owner answers, corrects one item and releases the three for tada in the evening. The estimate is €1.
3. A developer takes the migration and builds it with an assistant, which reads the same backlog. The pull request says `Completes: MR-41`.
4. After the merge, tada begins by itself with the selection of invoices. The CSV was already under way, because nothing blocked it.
5. The second model finds that a comma in a customer's name breaks the file, although all tests pass. The agent repairs it, and nobody is disturbed.
6. The agent also notices that the existing PDF export has the same fault. It leaves that alone and drafts a follow-up.
7. In the morning, two pull requests are ready. One says that the agent assumed a semicolon as separator. The approver merges both in a few minutes. The download address follows. Its agent already knows the columns, from the note of the item before.
8. At the end, tada reports that all criteria are met. The draft about the PDF export waits for a decision.

**Today,** the operator would write a text for each item and start each one alone. tada treats every text as a bug, so its agent would look for one that does not exist.

## Is the emphasis wrong?

**Partly. Little of the work so far is about evaluating models, but the direction is set by it.**

The 26 tasks of phase 2, by what they are for:

| Purpose | Tasks | Done | Priority high |
| --- | --- | --- | --- |
| Measure how good tada or a model is | 4 | 0 | 3 |
| Check each change | 8 | 1 | 4 |
| Hand over, steer and deliver work | 6 | 0 | **0** |
| Foundation: definitions, pipelines, tools, security | 8 | 3 | 7 |

*Sorted by me; one or two could be placed elsewhere. Measure: 21.1, 21.2, 21.22, 21.25. Check: 21.7 to 21.13 and 21.16. Work: 21.14, 21.15, 21.18 to 21.21. Foundation: the rest.*

- **The amount is small.** The eval harness is about 2,200 of 31,300 lines of Go in `internal/` and `cmd/`, without tests and generated code.
- **The direction is the problem.** Both [criteria that decide about tada](research/success-criteria.md#the-criteria) ask how many wrong patches are found. None asks whether somebody gets more software built with less effort. tada could pass both and still handle one bug at a time.
- **The effect can be seen.** Every task about handing over and steering work has priority medium, and nine of the fifteen stories had a gap that no task covered, until TASK-29 [Shared backlog] was created on the same day.

**Checking a change is not the same as evaluating a model.** The first belongs to the promise, and matters more with many items than with a single bug: item 5 builds on item 4, so a hidden fault spreads. If 3 of 12 patches are wrong, ten items have two or three. I would not cut the reviewer.

| Keep in the product | Keep small, behind the scenes |
| --- | --- |
| Gates, the reviewer, evidence for the approver | Replay set, comparison of models and reviewers, statistics, experiments |

## What I would change

1. **Finish the first real pull request, as planned:** 12.16 [Protected paths], 12.20 [Integrations on the pilot], 12.17 [Security review], 12.18 [Pilot: ten tasks]. Plan the ten tasks as a small backlog, and write down each time that the operator had to act, and what the agent did not know.
2. **Build the backlog and use it for manual work first,** on market-radar. This can start beside the pilot, because it needs no agent and no money for models.
   - 29.1 to 29.3: data, rules, API and command line, on par with Backlog.md, with a trial run of the import of tada's own backlog (stories 2, 3 and 7)
   - 29.4: MCP for assistants, with a token of their own (story 7). Built
3. **Then let tada work from it:**
   - 21.26 [Connect the interpreter], which everything here needs
   - 21.23 [General pipeline]: one pipeline for bugs, small features, refactorings and added tests ([ADR-0039](adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md)) (story 2). It needs 21.16 [Acceptance traceability] early
   - 29.6: tada starts the next released item by itself (story 6): done
   - TASK-30 [Unattended work]: it works through the night without a stop, with one pull request for each item ([ADR-0040](adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)) (stories 6, 11 and 12). A prototype comes first
   - 21.14 [Intake] and 21.15 [Clarification], raised to priority high (story 5)
   - 21.17 [MCP gateway], **moved forward,** with the backlog as its first tool (story 8)
   - 29.7 and 29.8: context, closing notes and follow-ups (stories 8 and 9): done
   - 29.9, 29.10 and 29.12: the map, then the planner and the rework of its plans (stories 10 and 4): done
   - 29.11: tada's own backlog moves from Backlog.md, which completes the epic (story 7)
4. **Put only the checks next to it that unattended work needs:** 21.10 [Independent reviewer] in the pipeline, and 21.8 [Test integrity]. 21.9 [Reproducer] becomes optional with the general pipeline.
5. **Move back:** 21.11 [Coverage] and 21.12 [Dependencies]. Until then the approver has to look at new packages. The experiments of phase 5 stay where they are.
6. **Keep the comparison, but let it decide less.** 21.2 [Simpler competitor] is cheap now that the harness exists. It should choose the reviewer, not whether tada goes on.
7. **Add a criterion for the promise:** *the share of released items that become a pull request which is merged, without a person acting in between.* Set its target after 12.18, from the notes of point 1.

Points 6 and 7 change the [success criteria](research/success-criteria.md) that the owner accepted on 2026-12-19, so they need the owner's decision.

*Note 2026-12-23, decided by the owner:*

- *Point 5: 21.11 [Coverage] is moved back, out of phase 2. 21.12 [Dependencies] is not: it has to exist before the mode `auto`. Built on 2026-12-24.*
- *Point 6 goes further: 21.2 [Simpler competitor] is dropped, and [wrong patches no longer decide about tada](research/success-criteria.md). 21.25 is now the scoreboard of models: accepted work and its cost.*
- *Point 7 is still open. The scoreboard records what such a criterion would need.*
- *12.18 [Pilot: ten tasks] in points 1 and 7 is cancelled. The other tasks of point 1 stay.*
- *Point 3: 21.14 is now the check before the release and keeps priority medium. 21.15 has priority high.*

**Risks of this order:**

- **A backlog is a product of its own.** It can grow without end. Each step has to be useful alone, and the first should do no more than what tada's own backlog is used for today.
- **Features are harder to check than bugs,** because no failing test shows what is wanted. The confirmed acceptance criteria have to do that, which is what 21.16 [Acceptance traceability] is for. The reviewer has to look for a misunderstanding that code and tests share.
- **More context is also more untrusted text.** The rights in the ADR and the approval by a person have to hold.

## Not part of this

- **Release, deployment and operation.** tada ends at the merged pull request ([ADR-0018](adr/0018-tada-ends-at-the-merged-product-pull-request.md)).
- **Items across several repositories,** and user interfaces that have to be judged by eye ([ADR-0006](adr/0006-supported-and-refused-task-types-for-the-mvp.md)).
- **Synchronisation with other trackers.** The owner ruled out GitHub Issues on 2026-12-22. A backlog in Backlog.md is moved once, not kept in step.
- **New software from an empty repository** is open. A template with tests and CI, made by a person, would be the simplest start.
