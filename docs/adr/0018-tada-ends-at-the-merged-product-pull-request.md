# ADR-0018: tada ends at the merged product pull request

- **Status:** Accepted
- **Date:** 2026-12-19
- **Deciders:** Martin Starch

## Context

tada must know where its job ends. If this stays open, either the outcome metrics of phase 4 have nothing to measure, or tada slowly grows into a deployment tool. The [adversarial review](../../plans/03-adversarial-review.md) (S2) allows both answers, but not an unclear one. [Plan v3, section 3.5](../../plans/01-platform-plan-v3.md#35-release-deploy-and-incident-scope-decision-recorded-in-an-adr-in-phase-0) proposes the merged pull request as the end.

A merge is not yet success. The owner set success criteria for tada on 2026-12-19, from the baseline of phase 0.5 (TASK-6). The fourth asks for less than 5 % reverted within 30 days, over at least 30 merged pull requests. So tada must look at what happens after its job ends.

Facts about the pilot, [market-radar](0014-market-radar-is-the-pilot-repository.md), checked on 2026-12-19:

- The owner decides when to release, with a version tag. There are two tags so far, so a merged change can wait weeks for a release.
- It has no issues on GitHub, no label for incidents, and nothing that sends alerts.
- Merge commits, squash and rebase are all allowed.
- The last 100 commits on `main` contain no revert.

## Decision

**tada is responsible for a change until its pull request is merged on GitHub. It never releases, deploys or rolls back. After the merge it only watches: it records signals that a change was bad and links them to the run that made it. A signal never starts a run or changes code by itself.**

| tada's job | The product's job |
| --- | --- |
| From the work item to the merged pull request | Version, changelog and release |
| Follow-up on that pull request until it is merged or closed | Deployment, feature flags and rollback |
| Recording outcomes after the merge | Monitoring, alerts and handling an incident |
| Telling the owner when a merged change was reverted or blamed | Deciding to revert, and doing it |

### Signals

| Signal | How it is recognised | From phase | Link to the run |
| --- | --- | --- | --- |
| **Revert** | A commit on the product's `main` with `This reverts commit <sha>`, or a merged pull request with `Reverts #<number>`. Git and GitHub write these texts themselves | 1 | **Exact:** `promotions` has the product pull request, and gets the commits that the merge put on `main` |
| **Blame by a person** | The line `Caused-by: #<number>` in an issue or pull request, written by somebody with write access | 1 for pull requests, 4 for issues | **Exact,** through the same table |
| **Incident label** | An issue with the label `incident` | 4 | Through `Caused-by`. Without that line: "not linked", and a person is asked |
| **Alert webhook** | A signed request with product, version, time and severity | 4, when the first product sends alerts | **Candidates only:** tada's changes between the last good version and this one. A person confirms |

Rules:

1. **Only a certain link counts in a metric:** an exact one, or one that a person confirmed. Candidates and signals without a link are shown and counted apart. A guess would distort the number that decides whether tada is worth it.
2. **The link leads to a promotion, and from there to every run** that worked on it, with its manifest: model, prompt, gates and reviewer.
3. **The window is 30 days from the merge.** It stays open for every merged change. When a release contains the change, the version is recorded too, because an unreleased change has not been tried by users. Signals after 30 days are recorded, but do not count in the revert rate.
4. **A revert of a revert** cancels the first one. A partial revert by hand has no fixed text, so a person marks it with `Caused-by`.
5. **tada asks GitHub, GitHub does not call tada.** In phase 1, `integrations` reads `main` and merged pull requests once an hour. The platform needs no public address for this. Webhooks come with the GitHub App in phase 3.
6. **Signals are untrusted text.** Anybody can write an issue on a public repository. Only fixed patterns are read, and the write access of the author is checked. The text goes to no agent ([T22](../threat-model.md)).

Signals are stored in `events`, and the result per change in `outcome_metrics`. Both are planned in plan v3, section 2.

### Postponed to phase 6

Each needs its own decision before it is built:

- **A `release` pipeline:** version, changelog, tag and release notes
- **Deployment:** starting it, feature flags, gradual rollout and checks after it
- **Rollback,** or an automatic revert pull request
- **An `incident` pipeline:** an alert becomes a work item or starts a run. Section 3.4 of the plan names the production alert among the triggers of phase 3. This decision moves it to phase 6

Dependency upgrades, CI failures and the other triggers of section 3.4 are not affected.

## Consequences

- **tada never needs credentials for production,** neither for servers nor for registries. This removes a whole class of threats.
- **The revert rate can be measured from phase 1,** with read access to GitHub and one more column for the merge commits. The ten merged changes of Mistral in the baseline can be checked by the same rule on 2027-01-18.
- **The revert rate is a lower limit.** A bad change that is quietly repaired by a new commit stays invisible unless a person writes `Caused-by`. Three of twelve patches in the baseline were wrong in some case without a failing test, so a low revert rate alone proves little. The criterion that examines a sample of patches in depth stays the stronger measure.
- **Nobody is warned by tada when production breaks.** That stays with the product's own monitoring, also when tada caused it.
- A revert on GitHub is a person's commit like any other. The sync controller brings it to staging, and running work on that repository gets a new base.
- **On acceptance:** a note in sections 3.4 and 3.5 of plan v3, the signals in [promotion.md](../architecture/promotion.md), and a task for phase 1 to record merges and reverts.

## Alternatives considered

- **Own release and deployment as well:** tada would see its effects directly and could roll back by itself. But every product deploys differently, tada would hold production credentials, and the most distinctive parts of the plan would come later.
- **End at the merge and measure nothing after it:** the smallest scope. The success criterion on reverts could not be checked, and improvements in phase 5 would aim at merged pull requests instead of good ones.
- **Only git history, without labels and alerts:** exact and cheap, and all that the pilot needs now. It is phase 1 of this decision. It misses incidents that end in a correction instead of a revert.
- **Let a model find the guilty change:** finds more, but its mistakes would enter the metric. It may suggest candidates later, under rule 1.
- **Open a revert automatically:** fast, but a wrong link would remove a good change, and anybody who can write the signal could trigger it.

## Revisit trigger

- A product of the owner is deployed automatically after each merge. Then the time until a bad change does harm is short, and a rollback is worth more.
- More than a third of the signals in three months have no link.
- Phase 6 starts, or a second person wants tada to release for them.
