# Promotion in tada (Think, Architect, Develop, Assure)

**How does code get from an agent's branch to the product, and when do gate results expire?** Nothing here is built yet; phase 1 builds a prototype. [How to read the diagrams](README.md#how-to-read-them).

## The layers

```mermaid
flowchart LR
  subgraph forgejo["forgejo: work in progress"]
    scratch["Scratch branch<br/>one per run"]
    staging["staging/main"]
  end
  subgraph github["GitHub: product"]
    pr["Promotion<br/>pull request"]
    main["main<br/>source of truth"]
  end

  scratch -->|"merge queue,<br/>gates on the rebased tip"| staging
  staging -->|"promote: same tree<br/>as the one tested"| pr
  pr -->|"GitHub CI decides"| main
  main -->|"reset, then replay what<br/>is not promoted yet"| staging

  classDef planned stroke-dasharray:5 5
  class scratch,staging,pr,main planned
```

Gates in staging decide **whether to promote**. CI on GitHub decides **whether the change is good for the product**. When they disagree, tada records a `ci_divergence`.

## A person commits at a bad moment

```mermaid
sequenceDiagram
  autonumber
  actor H as Person
  participant W as orchestrator-worker
  participant F as forgejo
  participant G as GitHub

  W->>F: run gates on the staging commit
  Note over W,F: results are bound to the hash of the tree
  H->>G: commit to main
  G-->>W: webhook
  W->>F: reset staging to main, replay changes not promoted yet
  Note over W,F: the tree changed, so the gate results are stale
  W->>F: run gates again
  W->>W: compare tested tree with tree to promote
  alt same tree
    W->>G: open the promotion pull request
    G->>G: run CI
    H->>G: merge
    G-->>W: webhook
    W->>F: reset staging to main, replay the rest
  else different tree
    W->>F: run gates again, do not promote
  end
```

All calls to GitHub and webhooks from it go through `integrations`, which is left out here. The plan calls the part that resets staging the *sync controller*. Drawing it inside `orchestrator-worker` is an assumption until phase 1 decides.

## What makes gate results stale

| Event | Effect |
| --- | --- |
| A commit to GitHub's `main` | Staging is reset and replayed; branches in progress are rebased; gates run again |
| A person edits the promotion pull request | Stored as `human_edits`; gates run again |
| A rebase in the merge queue | Only the result on the rebased tip counts |
| A conflict | Back to the agent a limited number of times, then to a person |
| A squash merge on GitHub | Commit hashes differ; the `promotions` table keeps the link between both sides |

Sources: plan section [5](../../plans/01-platform-plan-v3.md#5-git-layering-promotion-and-reconciliation), [ADR-0010](../adr/0010-forgejo-as-staging-layer-with-github-as-product.md). The merge queue and the full sync controller follow in phase 3.
