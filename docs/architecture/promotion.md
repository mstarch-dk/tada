# Promotion in tada (Think, Architect, Develop, Assure)

**How does code get from an agent's branch to the product, and when do gate results expire?** A change that passed the gates gets to staging with `internal/stagingsync`, which the [bug-fix flow](../../internal/bugfix/README.md) uses. `integrations` keeps staging in step with the product and opens the pull request for a change that a person approved ([internal/promotion](../../internal/promotion/README.md)). It has run only with the local stand-in for GitHub. After the merge it records reverts and blames of the change. It also reads which items of the backlog the merged pull requests of people complete. The merge queue and the CI on GitHub are planned. [How to read the diagrams](README.md#how-to-read-them).

## The layers

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart TB
  subgraph staging_layer["forgejo: work in progress"]
    scratch["Scratch branch"]
    staging["staging/main"]
  end
  subgraph product_layer["GitHub: product"]
    pr["Promotion<br/>pull request"]
    main["main"]
  end

  scratch -->|"gates"| staging
  staging -->|"same tree"| pr
  pr -->|"GitHub CI"| main
  main -->|"reset, replay"| staging

  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef planned stroke-width:2.5px,stroke-dasharray:7 5
  class scratch,staging store
  class pr,main external
```

A run's branch enters staging through the merge queue, where the gates run on the rebased tip. Only the tree that was tested is promoted. After a promotion, staging is reset to GitHub's `main`, the source of truth, and what is not promoted yet is replayed on top.

Gates in staging decide **whether to promote**. CI on GitHub decides **whether the change is good for the product**. When they disagree, tada records a `ci_divergence`.

## Who may write where

Decided in [ADR-0016](../adr/0016-protected-paths-and-dogfooding-rules.md). The local Forgejos already work this way.

| Branch | Who writes | Protected paths |
| --- | --- | --- |
| Scratch branch of a run | Only the agent of that run | The push is refused by Forgejo |
| `staging/main` and all others | Only tada's services | Come only from GitHub's `main`, when a person changed them |
| `platform-config`, on Forgejo | Only the owner, and `main` only by a pull request | The whole repository; tada's services only read it |
| GitHub, `main` | Nobody directly; a pull request with approval | The owner must approve |

Forgejo refuses a force push to any of these branches, administrators included. That is why a reset is a new commit.

## How a definition gets to tada

Decided in [ADR-0036](../adr/0036-the-owner-signs-each-version-of-the-definitions.md). It is built and runs in the local stack only.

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
  run["Manifest<br/>of a run"]

  proposal -->|"1 approve, merge"| main
  owner -->|"2 sign"| tag
  main --- tag
  tag -->|"3 check, copy"| worker
  worker -->|"add only"| db
  db -->|"4 check, name"| run

  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  class owner person
  class worker service
  class proposal,main,tag,db,run store
```

- **A merge alone changes nothing.** Only the signature of the owner makes a version, and no service has the key.
- **The signature is checked twice:** before a version is stored, and each time it is read. A version that does not fit its signature stops the runs.
- **Nobody can change or delete a version.** The highest number is the current one.
- **Runs still use the definitions in the binary of tada.** The manifest names the hash of each, and the newest version with the same text.

## How staging is reset

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  old["Old staging"] --> reset["Reset<br/>tree of the product"]
  product["Commit on<br/>GitHub main"] -->|"last parent"| reset
  reset --> a["Change A"]
  a --> b["Change B"]
  b --- tip(["staging/main"])
  a -->|"same tree"| pr["Promotion<br/>pull request"]

  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef planned stroke-width:2.5px,stroke-dasharray:7 5
  class old,reset,a,b,tip store
  class product,pr external
```

- **Staging is the product's `main` plus the changes that wait, one commit for each.** tada calculates it again when the product moves, and publishes everything with one ordinary push: all of it or nothing.
- **The history says what staging consists of.** The reset has the product's commit as last parent, and each change has its id. A commit that does not fit this format is damage: tada then changes and promotes nothing, and a person follows [repair-staging.md](../runbooks/repair-staging.md).
- **Only the first change can be promoted.** The tree of B contains A too, so nobody tested B alone. When A is merged and nothing else happened, the tree of B stays the same and its gate results still count.
- **A change counts as merged when its pull request says so.** After a squash or a rebase, no hash shows it.
- **A conflict leaves staging, and the other changes go on.** The branch `conflict/<change>/<commit>` on Forgejo has staging as first parent, the change as second parent, and markers in the files. It is deleted with the run ([ADR-0029](../adr/0029-delete-the-branches-of-deleted-runs-while-no-run-can-write.md)).
- If somebody rewrote the history of GitHub's `main`, tada stops and asks a person.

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
  I->>G: push a branch with this tree
  I->>F: the same tree in staging?
  I->>G: main and branch as expected?
  I->>G: open pull request
  G->>G: run CI
  alt nobody commits to main
    H->>G: merge
    I->>G: what became of it?
    I->>F: replay the rest
  else a person commits to main
    I->>F: reset and replay
    Note over F,I: another tree: the approval is worth nothing
    I->>G: close pull request
    Note over I,H: the work item goes to a person
  end
```

If something differs at the comparison (steps 3 and 4), no pull request opens. The comparison asks both hosts at that moment, so it does not depend on how often tada looks at GitHub.

**A pause of the repository or of everything** stops this before step 2 and again before step 5, until somebody [resumes it](../runbooks/stop-runs.md). What is open already goes on.

**The gates do not run again by themselves yet.** A change with a new tree leaves staging, and its work item goes to a person, who can start a new run.

The comparison cannot help when the person commits *after* the pull request was opened. Then GitHub must refuse the merge until the branch is up to date. [ADR-0025](../adr/0025-a-small-private-github-app-is-tadas-only-credential-for-github.md) has the setting.

Webhooks come in phase 3. Until then, tada asks GitHub once a minute.

The plan calls the part that resets staging the *sync controller*. It is in `integrations`, because only this service may hold the credential for GitHub.

## Who decides, and on what

- **Only a person with the role approver,** with a login of the last hour. The decision belongs to one tree, which the person names.
- `tada review` and the [page of the run](../../web/README.md) show the effect in the words of the agent with an example of before and after, the difference, the gates and what they did not check, the cost, and the text of the pull request.
- **An approval can accept a gate that failed** ([ADR-0046](../adr/0046-a-person-can-approve-a-change-in-spite-of-four-gates.md)): `lint`, `test_integrity`, `existing_tests`, `reproduction` or, for a refactoring, `unchanged_tests`, after the last try of the agent. It names exactly the gates that failed and has a reason. Both are stored, and the pull request shows them. The promotion compares the gates again.
- **Not possible to approve:** a tree for which any other gate did not pass, and a run in which a script or a recording took the place of the model.
- **Every type of file can be approved** ([ADR-0042](../adr/0042-a-person-can-approve-any-file-and-confirms-what-the-page-did-not-show.md)). Where the page cannot show the content, or the difference is too long, it says what it knows about the file. The person can save it with `tada file`, and must confirm it to approve. The pull request says that this happened.
- **A rejection needs a reason.** The change leaves staging and the work item goes to a person. The same ends an approval that was a mistake, until the merge.
- **The owner can [allow a repository to work without an approval](../admin/unattended.md).** The permission and its conditions are built, and nothing uses them yet: every change still needs this decision.
- Before the approval, no branch of the change is on GitHub. Afterwards, one promotion at a time for each repository.

### The conditions for work without an approval

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  subgraph github["GitHub: product"]
    rules["Rules on main"]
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

  rules --> integrations
  workflows --> integrations
  readers --> integrations
  integrations --> looks
  owner -->|"confirms, says why"| api
  looks -->|"nothing missing?"| api
  api --> permission
  permission --> items
  looks -->|"still nothing missing?"| keeper
  permission --> keeper

  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef store fill:#e2f4ea,stroke:#3f9a68,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  classDef planned stroke-width:2.5px,stroke-dasharray:7 5
  class integrations,api,keeper service
  class looks,permission,items store
  class rules,workflows,readers external
  class owner person
  class keeper planned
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

This is the goal. Where it says "gates run again", a person starts a new run today.

| Event | Effect |
| --- | --- |
| A commit to GitHub's `main` | Staging is reset and replayed; branches in progress are rebased; gates run again |
| A person edits the promotion pull request | Stored as `human_edits`; gates run again. Not built: only the rules on GitHub notice it |
| A rebase in the merge queue | Only the result on the rebased tip counts |
| A conflict in the merge queue | Back to the agent a limited number of times, then to a person |
| A conflict with a commit on GitHub's `main` | The change leaves staging and goes to a person |
| A change before it leaves staging without a merge | The changes after it were tested together with it, so their gates run again |
| A squash merge on GitHub | Commit hashes differ; the `promotions` table keeps the link between both sides |

## After the merge

tada's job ends here: it does not release, deploy or roll back. It watches whether the change was bad, and links what it finds to the promotion and its run ([ADR-0018](../adr/0018-tada-ends-at-the-merged-product-pull-request.md)). A signal never starts a run, and its text reaches no agent.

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
    metrics[("outcome_metrics<br/>reverted, blamed")]
  end
  api["api"]
  viewer["Person<br/>tada outcomes"]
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
