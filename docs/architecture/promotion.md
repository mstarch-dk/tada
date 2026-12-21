# Promotion in tada (Think, Architect, Develop, Assure)

**How does code get from an agent's branch to the product, and when do gate results expire?** A change that passed the gates gets to staging with `internal/stagingsync`, which the [bug-fix flow](../../internal/bugfix/README.md) uses. `integrations` keeps staging in step with the product and opens the pull request for a change that a person approved ([internal/promotion](../../internal/promotion/README.md)). It has run only with the local stand-in for GitHub. The merge queue, the CI on GitHub and the follow-up after the merge are planned. [How to read the diagrams](README.md#how-to-read-them).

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
```

- **Staging is the product's `main` plus the changes that wait, one commit for each.** tada calculates it again when the product moves, and publishes everything with one ordinary push: all of it or nothing.
- **The history says what staging consists of.** The reset has the product's commit as last parent, and each change has its id. A commit that does not fit this format is damage: tada then changes and promotes nothing, and a person follows [repair-staging.md](../runbooks/repair-staging.md).
- **Only the first change can be promoted.** The tree of B contains A too, so nobody tested B alone. When A is merged and nothing else happened, the tree of B stays the same and its gate results still count.
- **A change counts as merged when its pull request says so.** After a squash or a rebase, no hash shows it.
- **A conflict leaves staging, and the other changes go on.** The branch `conflict/<change>/<commit>` on Forgejo has staging as first parent, the change as second parent, and markers in the files. It is deleted with the run ([ADR-0028](../adr/0028-delete-the-branches-of-deleted-runs-while-no-run-can-write.md)).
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
- `tada review` shows the effect in the words of the agent with an example of before and after, the difference, the gates and what they did not check, the cost, and the text of the pull request.
- **Not possible to approve:** a tree for which not every gate passed, a run in which a script or a recording took the place of the model, and a change that cannot be shown as a whole, because it is too large or a file is not text.
- **A rejection needs a reason.** The change leaves staging and the work item goes to a person. The same ends an approval that was a mistake, until the merge.
- Before the approval, no branch of the change is on GitHub. Afterwards, one promotion at a time for each repository.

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

tada's job ends here: it does not release, deploy or roll back. For 30 days it watches whether the change was bad, and links what it finds to the run ([ADR-0018](../adr/0018-tada-ends-at-the-merged-product-pull-request.md)). A signal never starts a run.

| Signal | From phase | Link to the run |
| --- | --- | --- |
| A revert on GitHub's `main` | 1 | Exact, through the `promotions` table |
| `Caused-by: #<number>`, written by somebody with write access | 1 in pull requests, 4 in issues | Exact, through the same table |
| An issue with the label `incident` | 4 | Through `Caused-by`; otherwise a person is asked |
| An alert from the product | 4 | Candidates only; a person confirms |

Sources: plan section [5](../../plans/01-platform-plan-v3.md#5-git-layering-promotion-and-reconciliation), [ADR-0010](../adr/0010-forgejo-as-staging-layer-with-github-as-product.md), ADR-0016. The merge queue and the full sync controller follow in phase 3.
