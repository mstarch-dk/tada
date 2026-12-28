# ADR-0010: Forgejo as staging layer with GitHub as product

- **Status:** Accepted
- **Date:** 2026-12-17
- **Changed:** 2026-12-28, TASK-21.19
- **Deciders:** Martin Starch

## Context

Agents produce many branches, commits and failed attempts. The owner wanted several layers of git repositories: one for finished products, and one below it for work in progress. The questions were where the lower layer lives, and how several changes that were finished in one night get into the product without breaking it.

## Decision

**Work in progress lives in a self-hosted Forgejo. GitHub holds the products. Each change is made and judged on the product's `main` alone, and gets to GitHub as a pull request of its own. tada tests in advance what `main` will be after each merge.**

### Two layers

1. **GitHub's `main` is the source of truth.** `main` on Forgejo is a plain copy that only moves forward. Every run begins there, on a branch of its own.
2. **Gates in tada decide whether to promote. CI on GitHub decides whether the change is good for the product.** A disagreement is recorded.
3. **The tree that was tested is the tree that is promoted.** Results and an approval belong to the tree of the change, and stay when `main` moves.
4. **No change contains another one.** So one that is rejected touches no other, and people can merge in any order.
5. **GitHub must demand that a branch is up to date before the merge.** Otherwise a merged tree could be one that nobody tested ([ADR-0025](0025-a-small-private-github-app-is-tadas-only-credential-for-github.md)).
6. **Whether a change was merged comes from its pull request,** and not from git. After a squash or a rebase, no hash shows it.

### The prepared row

Several changes wait in the morning, and rule 5 asks for a test of each together with those merged before it. So tada puts the open changes in a row and tests each state while nobody waits: the first change, then the first two, and so on.

1. **After a merge, only the next pull request is brought up to date,** with a merge commit and never by force. Its tree was tested already, so the person waits only for GitHub's CI.
2. **A change that conflicts, or that the gates refuse twice together with others, is left out.** The others go on without it. If an open pull request conflicts with `main` itself, an agent tries once to repair it.
3. **`candidate` on Forgejo is the presumed `main`,** with every open change that fits, for looking and trying. No run starts there and nothing is promoted from there. Otherwise one rejection would touch everything after it.
4. **When a change is rejected or amended, the row is calculated anew and nothing is reverted.** In the prototype, a revert made git take the old part of an amended change for merged and leave it out, without a word.

[promotion.md](../architecture/promotion.md) shows how both work.

### Why a row

*Gates* is one round of the project's commands in the gates, *CI* its CI on GitHub.

| Way | Wait for each merge after the first | Rounds of gates for five changes, night + morning |
| --- | --- | --- |
| Bring all up to date after each merge | Gates + CI | 0 + up to 10 |
| Only the next one | Gates + CI | 0 + 4 |
| **Prepared row** | **CI** | **4 + 0** |
| All in one pull request | None, there is one merge | 1 + 0 |
| Without rule 5 | None, but `main` can break | None |

With gates of 20 minutes and CI of 8, a person who merges five changes in order waits 16 minutes with the row, and 1 hour 36 minutes without it. If they close the second one first, it is 34 minutes against 1 hour 12. tada's own part was about 1 second for each update, and 8 seconds (runc) or 12 (gVisor) for each round of gates. *Measured and calculated with a prototype on 2026-12-22, with a local Forgejo in place of GitHub.*

## Consequences

- Noise from agents stays out of GitHub. The busy layer has no rate limits, and sandboxes hold no credential for GitHub.
- **Checks run twice,** in tada and on GitHub, and the row costs one more round of gates for each change after the first. With slow tests, that is its main cost.
- **The order counts.** After a commit by a person on `main` or a merge in another order, the results behind it are lost and tested again.
- **Each update removes an approval on GitHub,** so a person approves a pull request only when it is its turn.
- Forgejo must be operated, backed up and updated.
- Locally, a second Forgejo stands in for GitHub. It has no rate limits, GitHub Apps or check runs, so tests on the real GitHub are still needed ([dev-parity.md](../dev-parity.md#github)).

## Alternatives considered

- **GitHub for both layers,** with separate organisations: simpler to operate, and nothing to keep in step. Not chosen because of rate limits and cost with many agents.
- **Only branches and pull requests in the product repository,** as other products do. But agents would write to the product repository, and unfinished work would be visible there.
- **A staging branch in which approved changes wait on top of each other.** Built first and removed on 2026-12-25: each change contained those before it, so only one could be promoted at a time, and one rejection reached all that followed.
- **CI at night too.** It would take CI out of the wait. But GitHub would have to accept tada's word that CI passed.

## Revisit trigger

- A commit is lost, or a person's commit during a promotion needs manual work.
- After three months of the pilot, keeping the two in step costs more time than the separation saves.
- GitHub removes the limits that led to this choice, or tada must support another host for products.
