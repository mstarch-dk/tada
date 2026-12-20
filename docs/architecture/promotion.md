# Promotion in tada (Think, Architect, Develop, Assure)

**How does code get from an agent's branch to the product, and when do gate results expire?** A change that passed the gates gets to staging with `internal/stagingsync`, which the [bug-fix flow](../../internal/bugfix/README.md) uses. Its synchronisation with the product works in tests, and no service runs it yet (TASK-12.12 [Promotion to GitHub]). Everything else here is planned. [How to read the diagrams](README.md#how-to-read-them).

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
  class scratch,staging,pr,main planned
```

A run's branch enters staging through the merge queue, where the gates run on the rebased tip. Only the tree that was tested is promoted. After a promotion, staging is reset to GitHub's `main`, the source of truth, and what is not promoted yet is replayed on top.

Gates in staging decide **whether to promote**. CI on GitHub decides **whether the change is good for the product**. When they disagree, tada records a `ci_divergence`.

## Who may write where

Decided in [ADR-0016](../adr/0016-protected-paths-and-dogfooding-rules.md). The local Forgejos already work this way.

| Branch | Who writes | Protected paths |
| --- | --- | --- |
| Scratch branch of a run | Only the agent of that run | The push is refused by Forgejo |
| `staging/main` and all others | Only tada's services | Come only from GitHub's `main`, when a person changed them |
| GitHub, `main` | Nobody directly; a pull request with approval | The owner must approve |

Forgejo refuses a force push to any of these branches, administrators included. That is why a reset is a new commit.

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
  class pr planned
```

- **Staging is the product's `main` plus the changes that wait, one commit for each.** tada calculates it again when the product moves, and publishes everything with one ordinary push: all of it or nothing.
- **The history says what staging consists of.** The reset has the product's commit as last parent, and each change has its id. A commit that does not fit this format is damage: tada then changes and promotes nothing, and a person follows [repair-staging.md](../runbooks/repair-staging.md).
- **Only the first change can be promoted.** The tree of B contains A too, so nobody tested B alone. When A is merged and nothing else happened, the tree of B stays the same and its gate results still count.
- **A change counts as merged when its pull request says so.** After a squash or a rebase, no hash shows it.
- **A conflict leaves staging, and the other changes go on.** The branch `conflict/<change>/<commit>` on Forgejo has staging as first parent, the change as second parent, and markers in the files.
- If somebody rewrote the history of GitHub's `main`, tada stops and asks a person.

## A person commits at a bad moment

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
sequenceDiagram
  autonumber
  participant F as forgejo
  participant W as orchestrator-worker
  participant G as GitHub
  actor H as Person

  W->>F: run gates
  Note over F,W: results belong to this tree
  H->>G: commit to main
  G-->>W: webhook
  W->>F: reset and replay
  Note over F,W: tree changed, results are stale
  W->>F: run gates again
  Note over W: tested tree = tree to promote?
  W->>G: open pull request
  G->>G: run CI
  H->>G: merge
  G-->>W: webhook
  W->>F: reset and replay the rest
```

If the two trees differ at the comparison, nothing is promoted and the gates run again. The comparison asks both hosts at that moment, so it does not depend on how often tada looks at GitHub.

The comparison cannot help when the person commits *after* the pull request was opened. Then GitHub must refuse the merge until the branch is up to date. [ADR-0010](../adr/0010-forgejo-as-staging-layer-with-github-as-product.md#result-of-the-prototype) has the setting.

Webhooks come with the GitHub App in phase 3. Until then, tada asks GitHub at intervals.

All calls to GitHub and webhooks from it go through `integrations`, which is left out here. The plan calls the part that resets staging the *sync controller*. Drawing it inside `orchestrator-worker` is an assumption until TASK-12.12 decides, because only `integrations` may hold the credential for GitHub.

## What makes gate results stale

| Event | Effect |
| --- | --- |
| A commit to GitHub's `main` | Staging is reset and replayed; branches in progress are rebased; gates run again |
| A person edits the promotion pull request | Stored as `human_edits`; gates run again |
| A rebase in the merge queue | Only the result on the rebased tip counts |
| A conflict in the merge queue | Back to the agent a limited number of times, then to a person |
| A conflict with a commit on GitHub's `main` | The change leaves staging and goes to a person |
| A change before it leaves staging without a merge | The changes after it were tested together with it, so their gates run again |
| A squash merge on GitHub | Commit hashes differ; the `promotions` table keeps the link between both sides |

## After the merge

tada's job ends here: it does not release, deploy or roll back. For 30 days it watches whether the change was bad, and links what it finds to the run ([ADR-0018](../adr/0018-tada-ends-at-the-merged-product-pull-request.md)). A signal never starts a run.

| Signal | From phase | Link to the run |
| --- | --- | --- |
| A revert on GitHub's `main` | 1 | Exact, through the `promotions` table |
| `Caused-by: #<number>`, written by somebody with write access | 1 in pull requests, 4 in issues | Exact, through the same table |
| An issue with the label `incident` | 4 | Through `Caused-by`; otherwise a person is asked |
| An alert from the product | 4 | Candidates only; a person confirms |

Sources: plan section [5](../../plans/01-platform-plan-v3.md#5-git-layering-promotion-and-reconciliation), [ADR-0010](../adr/0010-forgejo-as-staging-layer-with-github-as-product.md), ADR-0016. The merge queue and the full sync controller follow in phase 3.
