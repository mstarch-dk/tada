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

## Result of the prototype

*Added on 2026-12-20, TASK-12.11. `internal/stagingsync` and its tests are the evidence: `make staging-test` runs them on two real Forgejos with the rules of ADR-0016.*

**The owner decided on 2026-12-20 to go on with the two layers,** knowing the four rules and the gaps below.

**The two layers can be kept in step.** Nothing in the tests lost a commit, and only a real conflict needed a person.

| Question | Result |
| --- | --- |
| A person commits to the product while a change is being promoted | Staging has both. The change has a new tree, so its gate results and approval no longer count, and the database refuses to promote it |
| Merge commit, squash, rebase; also with a person's edits in the pull request | Staging is correct after each. The merged change is not applied twice |
| A conflict | The change leaves staging, the others go on. A branch on Forgejo keeps both sides, with markers in the files |
| A damaged staging | tada stops. [repair-staging.md](../runbooks/repair-staging.md) repairs it with an ordinary push; the test follows its commands |

**Staging is reset with a new commit, and no rule is ever lifted.** The commit has the product's tree and both histories as parents ([picture](../architecture/promotion.md#how-staging-is-reset)). The other way was tried too. While the rule was lifted, the token of `tada-agent` could overwrite `staging/main`. It would also need the administrator credential for every reset, and the old staging would disappear from the history.

This adds four rules:

1. **Promotion is in order, one change at a time for each repository.** The tree of a later change also contains the ones before it. In a row of changes, each waits until a person merged the one before.
2. **The ruleset on GitHub must demand that a branch is up to date before the merge** (*Require branches to be up to date before merging*, a part of the required status checks). Otherwise, a person's commit after the pull request was opened leads to a merged tree that nobody approved. Forgejo has the same setting, and it refused the merge in the test. ADR-0016 does not list it yet; TASK-12.12 and TASK-12.16 must. *Note 2026-12-21: [ADR-0025](0025-a-small-private-github-app-is-tadas-only-credential-for-github.md) lists it, with the status check that it needs.*
3. **Whether a change was merged comes from its pull request,** not from git. So each change needs the number of its pull request in `promotions`.
4. `staging/main` is the default branch on Forgejo, which then refuses to delete it even without a rule.

*Note 2026-12-21: `integrations` runs this since TASK-12.12 [Promotion to GitHub] ([internal/promotion](../../internal/promotion/README.md)). When a change gets a new tree, the gates do not run again by themselves yet: a person starts a new run.*

**Not shown:** anything on the real GitHub, which the tests replace with a Forgejo. The flow in a service, with Temporal and with large repositories. What happens to the branch of a run that is still working (TASK-12.10).

**Compared with the revisit triggers below:**

| Trigger | State |
| --- | --- |
| Loses a commit, or needs manual work for a person's commit | Not met. A real conflict needs a person, in every design with two branches. After a person's commit, the gates run again and the approval must be given again |
| Repair costs more time than the separation saves | Cannot be known before the pilot. Every conflict and repair must be recorded for it |
| GitHub removes its limits, or another host is needed | Not met |

*Note 2026-12-22, decided and not built yet: each change gets its own pull request, made and checked on the product's `main` alone, so the rule of one promotion at a time ends ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)). A prototype comes first. Until then, everything here holds.*

## Note 2026-12-22: independent changes, and a prepared row for the merges

*From the prototype of TASK-30.1 [Independent changes side by side]; [dev/sidebyside](../../dev/sidebyside/README.md) has the numbers and tests. Decided, but not built yet: it replaces rule 1 above when TASK-30.2 [Pull requests without an approval in tada] is done. Until then, everything above holds.*

**Each change is made and judged on the product's `main` alone and has its own pull request. Before the morning, tada also tests what `main` will be after each merge: change 1, then 1 and 2, then 1 to 3, and so on. After a merge, it brings only the next pull request up to date. Its tree was tested at night, so the gates do not run again, only GitHub's CI.**

Five merges in one sitting, on the stand-in for GitHub. The waits are **simulated**, with gates of 20 minutes, CI of 8, and 5 to read each change. CI is an assumption.

| Way | Wait in all | Gates again, night + morning | CI again | Wait if a person commits to `main` in between |
| --- | --- | --- | --- | --- |
| Bring all up to date after each merge | 1 h 36 min | 0 + 10 | 7 | 1 h 41 min |
| Only the next one | 1 h 36 min | 0 + 4 | 4 | 1 h 41 min |
| **Prepared row** (chosen) | **16 min** | **4 + 0** | **4** | **43 min** |
| Prepared row, with CI at night too | 0 | 4 + 0 | 4 | 39 min |
| All in one pull request | 0 | 1 + 0 | 1 | 29 min |
| Without the rule on up-to-date branches | 0 | none | none | 0, but `main` can break |

**Why this one:** it keeps every rule on GitHub and the merge of each pull request by a person. CI at night saves the last 16 minutes, but GitHub would then have to accept tada's word that CI passed for the same tree. One pull request for all would end the separate decision on each. Without the rule, two changes that passed alone broke `main` in the test.

**Nothing was lost.** A conflict, or two changes that break only together, is known before the morning. The later change waits on its own branch, and the others go on. After a commit by a person on `main`, GitHub refuses the merge until the branch is tested again. A person's commit on a pull request is never overwritten.

**The new role of staging:** a workshop, and no longer a queue.

- `product/main` on Forgejo is a plain copy of GitHub's `main` and only moves forward. Runs start there.
- Forgejo keeps the branches of the runs, and one for each foreseen state while its gates run.
- `staging/main`, with its resets and replays, goes away. So does its repair.

**What it costs:**

- **One more round of gates for each change after the first,** about 20 minutes in a sandbox. Five changes need about 40 minutes more at night with two at a time, ten about 100. The gates also need a record of each foreseen `main`, about 8 minutes, unless the tests of the step before can serve.
- **The order counts.** If a person closes a change or takes another one first, the results after it are lost: 34 minutes of wait in the test. A commit on `main` loses all of them.
- **Each update removes an approval on GitHub,** so a person approves each pull request only when it is its turn.
- **Not shown:** the real GitHub, real gates and real CI. The time of CI on market-radar has to be measured. With 4 minutes nobody waits, with 15 it is 44.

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
