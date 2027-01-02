# Promotion in tada (Think, Architect, Develop, Assure)

**How does code get from an agent's branch to the product, and when do gate results expire?** Each change is made on the product's `main` alone, on a branch of its own on Forgejo ([bug-fix flow](../../internal/pipeline/README.md)). `integrations` copies the product's `main` there and opens a pull request for each change that a person approved, or that may go [without an approval](#without-an-approval) ([internal/promotion](../../internal/promotion/README.md)). It has run only with the local stand-in for GitHub. After the merge it records reverts and blames of the change. It also reads which items of the backlog the merged pull requests of people complete. The merge queue and the CI on GitHub are planned. [How to read the diagrams](README.md#how-to-read-them).

## The layers

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart TB
  subgraph staging_layer["forgejo: work in progress"]
    copy["main<br/>copy of the product"]
    one["Branch of run A"]
    two["Branch of run B"]
  end
  subgraph product_layer["GitHub: product"]
    main["main"]
    pr1["Pull request A"]
    pr2["Pull request B"]
  end

  main -->|"copy"| copy
  copy -->|"begin"| one
  copy -->|"begin"| two
  one -->|"gates, approval:<br/>same tree"| pr1
  two -->|"gates, approval:<br/>same tree"| pr2
  pr1 -->|"GitHub CI,<br/>merge"| main
  pr2 -->|"GitHub CI,<br/>merge"| main

  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef planned stroke-width:2.5px,stroke-dasharray:7 5
  class copy,one,two store
  class pr1,pr2,main external
```

**A product can also be on another host.** Each repository names its product host, and `integrations` does this work for each host on its own, so one that does not answer holds up no other. Today, every product is on GitHub.

GitHub's `main` is the source of truth. A run begins at the copy of it, and only the tree that was tested and approved is promoted.

Gates in tada decide **whether to promote**. CI on GitHub decides **whether the change is good for the product**. When they disagree, tada records a `ci_divergence`.

## Who may write where

Decided in [ADR-0016](../adr/0016-protected-paths-and-dogfooding-rules.md). The local Forgejos already work this way.

| Branch | Who writes | Protected paths |
| --- | --- | --- |
| Branch of a run | Only the agent of that run, and tada | The push is refused by Forgejo |
| `main` on Forgejo and all others | Only tada's services | Come only from GitHub's `main`, when a person changed them |
| `platform-config`, on Forgejo | Only the owner, and `main` only by a pull request | The whole repository; tada's services only read it |
| GitHub, `main` | Nobody directly; a pull request with approval | The owner must approve |

Forgejo refuses a force push to any of these branches, administrators included. So the copy of `main` only moves forward.

## How a definition gets to tada

Decided in [ADR-0036](../adr/0036-the-owner-signs-each-version-of-the-definitions.md). It is built. The pilot copies the versions since 2026-12-28, and its runs follow them after the next update.

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  proposal["Pull request"]
  owner["Owner"]
  subgraph config["forgejo: platform-config"]
    main["main"]
    tag["Tag v7<br/>signed"]
  end
  worker["orchestrator-worker"]
  db[("postgres<br/>version 7")]
  run["Run<br/>follows version 7"]

  proposal -->|"1 approve, merge"| main
  owner -->|"2 sign"| tag
  main --- tag
  tag -->|"3 check, copy"| worker
  worker -->|"add only"| db
  db -->|"4 check, follow"| run

  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  class owner person
  class worker service
  class proposal,main,tag,db,run store
```

- **A merge alone changes nothing.** Only the signature of the owner makes a version, and no service has the key.
- **The signature is checked twice:** before a version is stored, and each time it is read. A version that does not fit its signature is followed by no run.
- **Nobody can change or delete a version.** The highest number is the current one.
- **A run follows the version that was the newest when it began,** to its end. Its manifest names it. Without a version that this tada can follow, no run begins.
- **The binary of tada has a copy of the definitions,** for the local seed, tests and evals. No new run takes anything from it.

## Each change stands alone

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  m1["main<br/>of before"] --> m2["Merge<br/>of A"]
  m2 --> m3["main<br/>of now"]
  m1 --> a["Change A"]
  a -->|"merged"| m2
  m1 --> b["Change B<br/>approved tree"]
  b --> up["Update by tada:<br/>merge commit"]
  m3 --> up
  up -->|"CI, merge"| later["main<br/>with A and B"]
  m3 --> later

  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  classDef planned stroke-width:2.5px,stroke-dasharray:7 5
  class m1,m2,m3,a,b,later,up external
```

- **No change contains another one.** Its pull request is one commit, with the approved tree, on the `main` where its run began. So people see only its own difference, and can merge in any order.
- **Results and an approval belong to the tree of the change,** and stay when `main` moves.
- **When `main` has moved,** GitHub asks for a branch that is up to date before the merge. tada does that for the next pull request, with a tree that its gates have [tested in advance](#the-prepared-row).
- **A change that no longer fits** goes to a person before it has a pull request: when both changed the same place, or when the product already has it. An open pull request stays open, and tada [tries to repair a conflict](#a-comment-on-the-pull-request). `tada status` has the reason.
- **At most ten changes of a repository are open.** Runs that work and changes that wait for a decision count too, so an approval never waits for a place. At the limit, no new item begins. Runs of a script or a recording and plans do not count, because they never get to GitHub.
- **A change counts as merged when its pull request says so.** After a squash or a rebase, no hash shows it.
- **If somebody rewrote the history of GitHub's `main`,** tada opens nothing more there and asks a person ([what to do](../runbooks/changes-side-by-side.md#the-product-was-rewritten)).
- **A repository from before 2026-12-25** first [finishes what waits in `staging/main`](../runbooks/changes-side-by-side.md#go-over-from-stagingmain). Until then, no run begins there.

## The prepared row

**A person merges several changes in one sitting, and waits only for GitHub's CI.** tada puts the open changes in a row and tests in advance what `main` will be after each merge ([ADR-0010](../adr/0010-forgejo-as-staging-layer-with-github-as-product.md#the-prepared-row)).

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  subgraph product_layer["GitHub: product"]
    pulls["Open pull requests<br/>A, B, C"]
  end
  integrations["integrations<br/>makes the row"]
  subgraph staging_layer["forgejo"]
    candidate["candidate<br/>main with A, B, C"]
  end
  subgraph postgres["postgres"]
    places[("row_places<br/>state, reason")]
    checks[("row_checks<br/>result of a tree")]
  end
  worker["orchestrator-worker<br/>gates, one state at a time"]
  person["Person<br/>tada status"]

  pulls -->|"main and branches"| integrations
  integrations -->|"publish"| candidate
  integrations --> places
  places -->|"not tested yet"| worker
  candidate -->|"read"| worker
  worker --> checks
  checks -->|"passed"| integrations
  integrations -->|"update the next one"| pulls
  places --> person

  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  class integrations,worker service
  class candidate,places,checks store
  class pulls external
  class person person
```

- **The order:** the open pull requests, the one opened first in front, then the changes that a person can approve as they are.
- **Each state has a foreseen `main` before it and one with the change.** The gates of the change's pipeline judge the difference between the two, by its type of work, its criteria and the plan of its agent. The reviewer does not work again, because the change is the same.
- **A result belongs to a tree and the environment,** so it still counts after a merge or a squash, and in another order.
- **Only the next pull request is updated,** with a merge commit and never by force. If somebody pushed to it at that moment, their commit stays, and the row is made again with it.
- **The approval in tada stays,** because the update adds only what `main` has already. GitHub removes the approval that somebody gave there before.
- **A change that conflicts, or that the gates refuse twice together with others, is left out.** Its pull request stays as it is, and the row goes on without it. An agent [tries to repair](#a-comment-on-the-pull-request) a conflict with `main`, and a person decides about the rest. A conflict only with a change before it in the row starts nothing, because that one may never be merged.
- **`candidate` is the presumed `main`,** for looking and trying. No run starts there, and nothing is promoted from there. It can have changes that nobody has approved, so it stays on Forgejo.
- **Any other event makes only what follows it new:** a commit on `main`, a merge in another order, a rejection. Those states are then tested once more.

| State in `tada status` | Meaning |
| --- | --- |
| `testing` | The gates have not answered yet |
| `passed` | Tested. Its turn comes after the ones before it |
| `ready` | Up to date with `main`, and tested: merge this one next |
| `conflict` | It changed the same place as `main`, which tada tries to repair, or as a change before it |
| `refused` | The gates refuse it together with `main`, or with the changes before it |
| `broken` | `main` itself does not pass its checks, so no change is blamed |

**What it costs:** one round of the gates for each change after the first, one more for each state that becomes new, and a record of the foreseen `main`. tada's own part of a round is about 8 s with runc and 12 s with gVisor; the commands of the project come on top. One state is tested at a time in the whole installation, next to the runs, and its sandboxes wait for memory like all others.

## A person commits at a bad moment

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
sequenceDiagram
  autonumber
  participant F as forgejo
  participant I as integrations
  participant G as GitHub
  actor H as Person

  Note over F: gates passed for this tree
  H->>I: approve this tree, in tada
  I->>G: main of now?
  I->>F: copy it
  alt the change does not fit any more
    Note over I,H: the work item goes to a person
  else it fits
    I->>F: the same tree on the branch of the run?
    I->>G: push a branch with this tree
    I->>G: the branch as expected?
    I->>G: open pull request
    opt main moves afterwards
      I->>F: the gates pass with the new main?
      I->>G: update the branch
    end
    G->>G: run CI
    H->>G: merge
    I->>G: what became of it?
  end
```

If the branch of the run or the branch on GitHub has something else than the approved tree, no pull request opens. The comparison asks both hosts at that moment.

**A pause of the repository or of everything** stops this before step 5 and again before step 7, until somebody [resumes it](../runbooks/stop-runs.md). What is open already goes on.

**When `main` moves after the pull request was opened,** the gates test both together, and then tada updates the branch. GitHub must refuse a merge before that. [ADR-0025](../adr/0025-a-small-private-github-app-is-tadas-only-credential-for-github.md) has the setting.

**Shown on GitHub on 2026-12-26,** on a test repository: the app can update the branch, and the approval of the owner after it is enough. The rules want an approval of the most recent push by somebody else than who pushed. After an update by tada, that is the app, so the owner can approve. **Not tried:** whoever presses *Update branch* may count as the one who pushed, and then cannot. `make github-contract-test` shows the first two.

Webhooks come in phase 3. Until then, tada asks GitHub once a minute, and every 10 seconds while a pull request is open, or less often with more than five.

The plan calls the part that copies `main` the *sync controller*. It is in `integrations`, because only this service may hold the credential for GitHub.

## A comment on the pull request

A comment by somebody who may push there, a failed check, or a conflict with `main` starts [another run](pipeline.md#when-somebody-comments-on-the-pull-request). What it changes becomes one more commit on the same pull request:

- **On top of what was there when the run began,** and never by force. If somebody pushed meanwhile, their commit stays, and the change of tada does not go there. The next run begins at their commit.
- **After a conflict, it is a merge commit:** its first parent is what was there, and its second one the `main` that the gates compared it with. The state with git's marks stays on Forgejo. If `main` moved meanwhile, the result still goes there, and the next look brings it up to date or finds a new conflict.
- **The new change takes the place of the old one.** Its row in `promotions` takes over the number of the pull request, and the old row becomes `replaced`. So the approval, the gates and the numbers belong to what is there now.
- **While a run works on it,** the pull request stays out of the prepared row. The others go on.
- **Each run writes at most one comment:** what changed, the answer or question of the agent, or why nothing came of it. [Texts of agents](../../internal/promotion/README.md#texts-of-agents-on-the-pull-request) in it are cleaned like those on the pull request.
- **`integrations` only reads and writes at GitHub.** It cannot start a run, and `orchestrator-worker` cannot reach GitHub.

## Who decides, and on what

- **Only a person with the role approver.** The decision belongs to one tree, which the person names.
- `tada review` and the [page of the run](../../web/README.md) show the effect in the words of the agent with an example of before and after, the difference, the gates and what they did not check, the cost, and the text of the pull request.
- **An approval can accept a gate that failed** ([ADR-0046](../adr/0046-what-a-person-can-approve.md)): `lint`, `test_integrity`, `existing_tests`, `reproduction` or, for a refactoring, `unchanged_tests`, after the last try of the agent. It names exactly the gates that failed and has a reason. Both are stored, and the pull request shows them. The promotion compares the gates again.
- **A changed test file in a language in which tada cannot tell tests apart needs an approval in every mode** ([ADR-0045](../adr/0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md)), also when a reviewer accepted it.
- **The approver sees which required checks of GitHub tada does not cover,** from the [environment](../../internal/environment/README.md#what-github-checks-and-tada-does-not) of the repository. The pull request says it too. It stops nothing.
- **A change of the pipeline `work` is judged by what it had to show** ([ADR-0039](../adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md)). When the run delivers the change, tada stores which gates applied, which did not and why, and whether a reviewer had to look. The promotion asks for exactly these. A run of `bugfix` has no such record, and needs all nine gates.
- **A minimum is in the code, and no definition can loosen it:** `changed_files`, `secrets`, `dependencies`, `build`, `lint`, `tests`, `existing_tests`, a review that is due, and `reproduction` for a bug fix. If one was not part of the run, nobody can approve the change.
- **The risk tier of the change and the rule that set it** stand near the top of the page and of the pull request ([how it is worked out](pipeline.md#the-risk-tier-of-a-change)). A tier can ask for a second review, and the promotion counts them. It loosens nothing in this list.
- **An approval can also accept a finding of the reviewer that blocks, that a review which was due is missing, or a second one,** by the same rules. The pull request says so, and names the gates that did not apply and the numbers of the criteria that the reviewer doubts. The text of a finding stays in tada: the code that writes to GitHub cannot read it.
- **Not possible to approve:** a tree for which any other gate did not pass, and a run in which a script or a recording took the place of the model.
- **Every type of file can be approved** ([ADR-0046](../adr/0046-what-a-person-can-approve.md)). Where the page cannot show the content, or the difference is too long, it says what it knows about the file. The person can save it with `tada file`, and must confirm it to approve. The pull request says that this happened.
- **A rejection needs a reason.** The change is withdrawn and the work item goes to a person. The same ends an approval that was a mistake, until the merge.
- **Before the decision, somebody can ask the reviewer to look** ([picture](pipeline.md#when-somebody-asks-for-a-review)). Its result takes the place of the change and needs an approval in every mode. A decision about the change before ends the review.
- Before the approval, no branch of the change is on GitHub. Afterwards, each change has its own pull request, at most ten for each repository.

### Without an approval

The owner can [allow a repository to work without an approval in tada](../admin/unattended.md). The mode of the run then decides: a change in `auto` or `plan` goes on by itself, and one in `manual` waits. The merge on GitHub is the decision of a person.

- **A promotion names either an approval or the permission.** Postgres demands exactly one of them. With the permission, it also demands that the mode of the run is `auto` or `plan`, and that its agents read no private data from elsewhere, that the permission is of this repository, and that the tree is the one that the run delivered.
- **The same check as before an approval** asks for every gate and a real model. Criteria without a test are listed on the pull request. A change with a file that tada cannot show waits for a person.
- **A change that comes from a review which somebody asked for waits for a person,** also in `auto` and `plan`.
- **An unfinished change becomes a draft,** if it is safe to show: a gate failed after the last try, a finding stands, no reviewer looked, a second review is missing, or a warning was not accepted. Safe means that its files, the secret scan and its packages passed for this tree. The draft says what is missing, counts as open, and stays out of the prepared row until a person marks it as ready. If GitHub has no drafts there, a person gets the change.
- **What needs attention stands first,** with texts of agents. The worker cleans them and scans them for secrets, and they are shown as plain text ([internal/promotion](../../internal/promotion/README.md#texts-of-agents-on-the-pull-request)).
- **It looks twice:** when it begins, and right before the pull request opens. If something is missing by then, the branch goes away again and the change waits for an approval.
- **tada's own repository always needs an approval.** That is in the code, and a permission in the database does not change it.
- **Before anything goes to the product, tada asks for the hard minimum:** its own account cannot merge, push to `main` or push tags there. Otherwise the change waits, also with an approval ([what to do](../admin/unattended.md#where-tada-delivers-nothing-at-all)).
- **No call of tada merges, approves or switches on auto-merge.** Tests look at the code and at each call, and the rules on GitHub refuse it too.

### The conditions for work without an approval

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  subgraph github["GitHub: product"]
    rules["Rules on main<br/>and on tags"]
    workflows["Workflows on main"]
    readers["Public or private"]
  end
  integrations["integrations<br/>every five minutes"]
  owner["Owner<br/>tada unattended allow"]
  subgraph postgres["postgres"]
    looks[("product_looks<br/>what is missing")]
    permission[("unattended_permissions")]
    items[("agent_items<br/>only public items")]
  end
  api["api"]
  keeper["Promotion without<br/>an approval"]
  every["Every promotion,<br/>follow-up and update"]

  rules --> integrations
  workflows --> integrations
  readers --> integrations
  integrations --> looks
  owner -->|"confirms, says why"| api
  looks -->|"nothing missing?"| api
  api --> permission
  permission --> items
  looks -->|"still nothing missing?"| keeper
  looks -->|"hard minimum met?"| every
  permission --> keeper

  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  class integrations,api,keeper,every service
  class looks,permission,items store
  class rules,workflows,readers external
  class owner person
```

`api` has no credential for GitHub, so it decides with what `integrations` saw last. A look that is older than 30 minutes counts as a missing condition.

## The number of the item

People find the item of the backlog in everything that tada puts on the product ([ADR-0038](../adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md)):

| Where | Example |
| --- | --- |
| Branch | `tada/MR-12-<run id>` |
| Commit | `Change of tada run <run id> for MR-12` |
| Pull request | Title `tada: Wrong total (MR-12)`, and a row in its table |

**Staging keeps the id of the run alone,** in `run/<run id>` and in its commits: the rights of the agent, the check of staging's history and the clean-up depend on these names. A promotion from before this rule keeps its old branch `tada/<run id>`, because `promotions` has the name.

## What makes gate results stale

This is the goal. The merge queue is not built.

| Event | Effect |
| --- | --- |
| A commit to GitHub's `main` | The row is made again on it, and the gates run for each state that is new |
| A person comments, or a check fails on GitHub | Another run works on it, and its change passes all gates and the reviewer |
| A person pushes to the pull request | The gates run for the row with their commit, and the next run of tada begins there. After the merge, tada records in `outcome_metrics.code_edited` that the code was edited |
| A rebase in the merge queue | Only the result on the rebased tip counts |
| A conflict in the merge queue | Back to the agent a limited number of times, then to a person |
| A conflict with a commit on GitHub's `main` | Before the pull request, the change goes to a person. Afterwards an agent tries to repair it once, and it stays out of the row until then |
| A change before it leaves the row without a merge | The changes after it were tested together with it, so their gates run again |
| A squash merge on GitHub | Commit hashes differ; the `promotions` table keeps the link between both sides |

## After the merge

tada's job ends here: it does not release, deploy or roll back. It watches whether the change was bad, and links what it finds to the promotion and its run ([ADR-0018](../adr/0018-tada-ends-at-the-merged-product-pull-request.md)). A signal after the merge never starts a run, and its text reaches no agent.

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  subgraph github["GitHub: product"]
    main["main"]
    pulls["Merged<br/>pull requests"]
  end
  integrations["integrations<br/>once an hour"]
  subgraph postgres["postgres"]
    promotions[("promotions<br/>every commit of the merge")]
    signals[("outcome_signals<br/>hashes, numbers, logins")]
    metrics[("outcome_metrics<br/>reverted, blamed,<br/>code edited")]
  end
  api["api"]
  viewer["Person<br/>tada outcomes,<br/>tada scoreboard"]
  incident["Issues, alerts"]

  integrations -->|"reads, fixed patterns"| main
  integrations -->|"reads, write access of the author"| pulls
  integrations --> signals
  integrations -->|"links"| metrics
  promotions -.->|"exact link"| metrics
  metrics --> api
  signals --> api
  api --> viewer
  incident -.->|"phase 4"| integrations

  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  classDef planned stroke-width:2.5px,stroke-dasharray:7 5
  class integrations,api service
  class promotions,signals,metrics store
  class main,pulls,incident external
  class viewer person
  class incident planned
```

tada asks GitHub, and GitHub never calls tada, so the platform needs no public address. Webhooks come with the GitHub App in phase 3.

| Signal | How it is recognised | Link to the run |
| --- | --- | --- |
| `git revert` on `main` | A commit with `This reverts commit <sha>` | Exact, when the hash is one of the commits that the merge put on `main` |
| GitHub's revert button | A merged pull request with `Reverts <owner>/<repo>#<n>`, and its commit with `This reverts commit <sha>` | Exact through the number of the promotion's pull request. The pull request and its commit count as one revert |
| A revert of a revert | The same patterns, naming the first revert | Cancels the first revert; a third one counts again |
| `Caused-by: #<n>` in a merged pull request | That line, from an author with write access | Exact. From an author without write access: shown, not counted |
| A revert of a commit that says it is tada's, but tada did not record it | `Change of tada run <id>`, with or without the item, in the reverted commit | Shown as uncertain, not counted |
| An issue with the label `incident`, an alert from the product | Phase 4 | Through `Caused-by`, or candidates that a person confirms |

**What the merge put on `main`:** for a merge commit, the merge and the commits below it; for a squash, the one commit; for a rebase, each new commit, found by the message and the author's date of the commits of the pull request. A revert of any of them is linked.

**The revert rate** counts only merges whose 30 days are over, and among them those with a certain revert or blame within 30 days. It is shown with the number of merges behind it, and with the merges that are still in their 30 days. Signals after 30 days are recorded and shown, but not counted. A revert that a later revert cancelled is not counted.

## Work of people without tada

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  person["Person"]
  pull["Merged<br/>pull request<br/>Completes: MR-12"]
  integrations["integrations<br/>every five minutes"]
  subgraph postgres["postgres"]
    lines[("item_pulls<br/>numbers, login, result")]
    item[("MR-12<br/>done")]
    next[("MR-13<br/>can begin")]
  end

  person -->|"writes, merges"| pull
  integrations -->|"reads two fixed lines,<br/>write access of the author"| pull
  integrations --> lines
  integrations -->|"link, state"| item
  item -.->|"no longer blocks"| next

  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  class integrations service
  class lines,item,next store
  class pull external
  class person person
```

| Line of its own in the text of a pull request | Effect after the merge into `main` |
| --- | --- |
| `Item: MR-12` | The item gets a link to the pull request |
| `Completes: MR-12` | The same, and the item is `done`, also with open criteria, which stay open to see |

- **Only an author with write access counts,** at the time when tada reads the line. No other text of the pull request is stored, and none reaches an agent. The link is made by tada from the number.
- **A line counts once.** If a person opens the item again, a later look does not close it. A line that somebody adds after the merge counts too.
- **If tada works on the item,** it stays as it is until tada no longer does, and then it is done. The change of the run would otherwise be left without its item.
- **A declined item stays declined** and only gets the link, because a person decided that.
- Pull requests that were merged before tada first looked at the repository do not count.

Sources: plan section [5](../../plans/01-platform-plan-v3.md#5-git-layering-promotion-and-reconciliation), [ADR-0010](../adr/0010-forgejo-as-staging-layer-with-github-as-product.md), ADR-0016. The merge queue and the full sync controller follow in phase 3.
