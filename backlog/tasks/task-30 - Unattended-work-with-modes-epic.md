---
id: TASK-30
title: Unattended work with modes (epic)
status: To Do
assignee: []
created_date: '2026-12-22T21:07:51Z'
updated_date: '2027-01-01T17:39:32Z'
field_updated_at:
  content: '2027-01-01T17:39:32.097Z'
labels:
  - pipeline
  - git-layer
dependencies: []
references:
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
  - docs/user-stories.md
priority: high
type: feature
ordinal: 85000
workflow_history:
  - at: '2026-12-22T21:07:51Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A night of work gives at most one pull request today, and only after an approval in tada. ADR-0040 decides that a person releases items with a mode (auto, plan or manual) and merges on GitHub, and that tada waits in between only where the mode says so. The release itself is TASK-29.6, the general pipeline TASK-21.23. The way with an approval in tada stays as the mode manual.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Ten released items on a product run through one night in auto without a person acting; each ends as a pull request, a draft or a stated reason
- [ ] #2 One item each goes through plan and manual, and waits exactly where ADR-0040 says
- [ ] #3 tada merges nothing in any mode, shown against the rules on GitHub
- [ ] #4 The owner merges the results of a night in one sitting, and the time it took is recorded
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Plan for the trial night (2027-01-01), for criteria 1 to 4. 30.5 [Sound direction of a run] is not part of it and comes later: the night gives it recorded runs to measure on.

**Setup:** the product is market-radar on the pilot, with the pipeline `work`, Mistral as implementer, the data level `eu` and the review policy `never`, as the owner decided on 2026-12-29. The first real run there cost €0.24 and was merged. Each step marked *owner's yes* needs one at that moment.

**A. Get the pilot ready (by day)**
1. Repeat `make github-contract-test`. It last passed on 2026-12-26, before drafts and the reading of checks. It needs one approval by the owner on tada-promotion-test.
2. Update both servers from 99239525 to main, by docs/runbooks/update-pilot.md (*owner's yes*). Needed for 21.40 [Gate that reached its time limit]: without it, a hanging test ends a run whose change is complete. Passed suites are not repeated; `make check-plan` says what is missing. Look whether the environment of market-radar needs a new snapshot and the definitions a new signed version.
3. Optional, and together with 2: the three read rights of the GitHub App for 21.19 [PR follow-up] (*owner's yes*). Without them tada does not notice failed checks on a pull request. The night does not depend on it.

**B. Choose the items (owner, with an assistant)**
1. Twelve items: ten for `auto`, one for `plan`, one for `manual`. Known so far are TASK-11 and TASK-12 of market-radar. TASK-12 is the test that hangs, so do it first, in `plan`.
2. Each of the ten stands alone: none blocks another, and they touch different files where possible. An item that waits for another does not begin before that one is merged.
3. Prefer work in Python that adds tests. With the policy `never`, a change that alters an existing test waits for an approval, and so does one that changes a TypeScript test file, because tada cannot tell those tests apart.
4. Mix the types, and take one or two that are likely too hard, so that the night also shows a draft or a stated reason.
5. The owner reads each text and marks it as public. Agents may put any of it on GitHub.

**C. Open the way (owner only)**
1. Look at the two places on GitHub that tada cannot see: exceptions in the rulesets, and the default rights of the Actions token.
2. `tada unattended allow --exceptions-checked --token-checked mstarch-dk/market-radar "trial night of TASK-30"`. This is a new decision: the yes of 2026-12-29 does not cover pull requests without an approval (docs/admin/security-review.md). Then `tada unattended` must show nothing missing.
3. Switch on the start of released items with `pipeline=work`, by docs/runbooks/stop-runs.md. From here on each released item costs money without another question.

**D. Plan and manual (by day, criterion 2)**
1. Release the `plan` item. It must wait once, after the plan, and then open its pull request by itself.
2. Release the `manual` item after the permission is given. It must wait after the plan and before anything goes to GitHub, although the repository may work without an approval. That is what the run of 2026-12-30 could not show.
3. Record each waiting point with its time. Merge or close both pull requests: open ones count towards the limit of ten.

**E. The night (criterion 1)**
1. Before: no open change of tada on market-radar, no pause, no alert, and the limits as they are. Ten runs at about €0.25 are about €2.50, far below the limit of the day. Two runs work at once. How long ten take is not known; D gives the first figure, so release early in the evening.
2. Release the ten in `auto`. Then nobody acts until the morning.
3. The backup at 02:30 UTC stops services for a minute or so. Note whether a run was hurt by it.
4. Expected stops: three failed runs in a row pause the repository. That is a result, and is recorded as such.

**F. The morning (criteria 3 and 4)**
1. Save what `tada status` lists for the last 24 hours: ready, draft, undecided, left, and the cost. Each of the ten needs a line.
2. For criterion 3, read at GitHub who merged, who approved and whether auto-merge was on, for every pull request of D and E, before and after the sitting. No merge or approval may be by the app. Together with A1 that shows it against the rules.
3. The owner decides about all pull requests in one sitting. Look at the checks before each merge, because the owner's exception skips the rules. Note the start, the end, and the time per pull request, also waiting for CI.
4. Note for each one: merged or closed, wrong assumptions, and defects that the notes should have shown. These are the figures of the revisit trigger of ADR-0040.

**G. Afterwards**
1. The owner decides whether the permission and the start by itself stay. To go back: `tada unattended end`, and `auto-start … off`.
2. Write the results into the notes, check the criteria that were shown, and make a task for each fault.
3. Criterion 1 is met only if all ten have an end that fits. Otherwise repair and repeat the night with new items.

**Stop at once** (`tada stop repository`) if something is on GitHub that should not be public, a gate was passed over, or the app merged or approved anything.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: 12.18 [Pilot: ten tasks] is cancelled by the owner. This epic no longer waits for it.

2027-01-01, step A1 of the plan: `make github-contract-test` passed on tada-promotion-test at f5416385, both the part about pull requests and the part about tags.
- With the owner's approval and a green check, GitHub refused the merge by the app only because updates of main are restricted. It also refused the app's own approval, a push to main, a workflow, a ruleset, and making, moving or deleting a tag.
- Auto-merge was refused because the test repository does not allow it at all. That shows nothing about a repository that does.
- Pull request 10 is closed and not merged, main did not move, and no branch, tag or release is left.
- Not covered: the test opens no draft and reads no check, although A1 names both as the reason to repeat it. For the checks, run `integrations check` on the pilot after step A2. A draft is first seen in the night, unless the test gets a step for it.
<!-- SECTION:NOTES:END -->
