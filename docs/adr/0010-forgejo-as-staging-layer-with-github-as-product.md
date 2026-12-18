# ADR-0010: Forgejo as staging layer with GitHub as product

- **Status:** Accepted
- **Date:** 2026-12-18 (recorded; decided on 2026-12-17)
- **Deciders:** Martin Starch

## Context

Agents produce many branches, commits and failed attempts. The owner wanted several layers of git repositories: one for finished products that passed every gate, and one below it for work in progress. The question was where the lower layer lives.

Plan v3: [section 5, Git layering, promotion and reconciliation](../../plans/01-platform-plan-v3.md#5-git-layering-promotion-and-reconciliation). This ADR records a decision from the planning session on 2026-12-17. The landscape review found the two layers unusual among comparable products, and the plan counts them among the things that set tada apart.

## Decision

**Work in progress lives in a self-hosted Forgejo. GitHub holds the products. Only changes that passed the gates are promoted from one to the other, as a pull request on GitHub.**

- **GitHub's `main` is the source of truth.** Forgejo has a copy of each product repository, with the branch `staging/main` and a branch per run.
- **Gates in staging decide whether to promote. CI on GitHub decides whether the change is good for the product.** When the two disagree, this is recorded.
- **The tree that was tested is the tree that is promoted.** `promote` compares the hashes, and any difference makes the gate results invalid.
- **After each promotion, staging is reset** to the product's `main`, and changes that are not promoted yet are applied again on top.
- Both hosts are behind one interface, `GitProvider`.

## Consequences

- Noise from agents stays out of GitHub. There are no rate limits on the busy layer, and sandboxes need no access to GitHub at all, so they hold no GitHub credentials.
- **Staging and product will drift apart,** because people commit directly to GitHub and squash merges change hashes. The adversarial review calls this the most distinctive idea of the plan and its most fragile. Phase 1 must build a prototype of the synchronisation and test it with a person's commit at a bad moment.
- Checks run twice, in staging and on GitHub. This costs time and money.
- Forgejo must be operated, backed up and updated.
- Locally, a second Forgejo stands in for GitHub. It has no rate limits, GitHub Apps or check runs, so tests against the real GitHub are still needed ([dev-parity.md](../dev-parity.md#github)).
- Forgejo cannot limit a token to one branch. How a run is kept away from other branches is decided in TASK-1.24 and TASK-1.25.

## Alternatives considered

- **GitHub for both layers,** with separate organisations: simpler to operate, and no synchronisation between two products. Not chosen because of rate limits and cost with many agents.
- **Start with GitHub behind an interface, and add Forgejo later:** the fastest first version. Not chosen; the interface was kept.
- **Only branches and pull requests in the product repository,** as other products do: no synchronisation at all. But agents would write to the product repository, and unfinished work would be visible there.

## Revisit trigger

- The prototype in phase 1 loses a commit, or cannot handle a person's commit during a promotion without manual work.
- After three months of the pilot, repairing the synchronisation costs more time than the separation saves.
- GitHub removes the limits that led to this choice, or tada must support another host for products.
