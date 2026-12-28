---
id: TASK-30.3
title: Drafts, notes on the pull request and the overview of a night
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T21:07:52Z'
updated_date: '2026-12-28T12:10:41Z'
field_updated_at:
  status: '2026-12-28T12:10:41.152Z'
  assignee: '2026-12-28T09:20:04.430Z'
  content: '2026-12-28T12:10:41.152Z'
labels:
  - promotion
  - ui
dependencies:
  - TASK-30.2
  - TASK-21.23
references:
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
parent_task_id: TASK-30
priority: medium
type: feature
ordinal: 88000
workflow_history:
  - at: '2026-12-22T21:07:52Z'
    status: To Do
  - at: '2026-12-28T09:20:04Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T11:48:09Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-28T12:10:41Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
In auto, tada decides what it is unsure of and says so. The pull request then has to show in a minute what needs attention, and work that did not pass must be easy to use.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The pull request shows first the assumptions, changed tests, new packages, criteria not shown and findings of the reviewer
- [x] #2 Text of agents appears there as plain text without links, images or HTML, marked, and after the secret scan
- [x] #3 After the last try, a change that is safe to show becomes a draft that says what failed; a secret, a protected path or a refused type never reaches GitHub
- [x] #4 Items that were too hard do not pause the repository, and an unusual cost ends only the run
- [x] #5 tada status lists a night: ready, drafts, left with a reason, and the cost
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
One pull request, one commit for each part.

A. Notes on the pull request (criteria 1 and 2, threat T20)
- The guard TestNoWayToGitHub stays: the code that writes to GitHub still cannot import the review or the artifacts. The worker writes a small, bounded extract (promotion.Notes) to a new column of runs, and only that is read.
- The extract has the assumptions, changed tests, new packages, criteria not shown (by number) and findings of the reviewer. Before it is stored, each text goes through the redaction and gitleaks in a sandbox; a text with a hit is left out and the note says so.
- The promotion does not trust the database and cleans again: one line for each text, as inline code, without links, images, HTML, mentions, references, hidden characters or lines that tada or GitHub reads as commands. Length and number are limited. A heading says that an agent wrote it and nobody checked it.
- The approver sees the same text before the decision. Runs without notes stay as they are.

B. Drafts (criterion 3), only in the modes auto and plan with the permission of the owner
- Safe to show: changed_files, secrets and dependencies passed for exactly this tree, no refused type or other stop, no file that the diff does not show, real model. A warning is not a pass. Otherwise nothing goes to GitHub.
- After the last try, failed other gates, a reviewer that still blocks, no usable review, or a warning that the reviewer did not answer or does not accept give a draft that says so first.
- A protected path, a secret or a refused type ends the run as today.
- If GitHub refuses drafts, the change waits for a person; it never becomes a normal pull request.
- Drafts stay out of the row of prepared changes while they are drafts.
- Recorded workflow histories must still replay.

C. Pauses (criterion 4)
- Endings that were only too hard do not count towards the failures in a row. A lost sandbox, a provider failure or a broken main still count.
- The unusual cost (EUR 1.50) no longer pauses the repository: the run begins no other try after it. The hard limit of EUR 2 stays.

D. tada status (criterion 5): the runs that ended in the last 24 hours: ready, draft, waits for approval, left with the reason, and the cost of each and in total.

E. Docs, threat model, ADR notes, limits, runbooks and diagrams. Migration 00056, because pull request 191 has 00055.

Decisions settled here
- No answer to a warning, or no usable review, in the mode auto: a draft. ADR-0040 always wants the reviewer, and what tada cannot finish it delivers as a draft. 30.4 did not decide this.
- The two costs do not conflict: EUR 1.50 stops new tries, EUR 2 cuts off the model.
- Left out: an agent that repairs conflicts, and updating the text of an open pull request. They belong to 21.19 [PR follow-up].
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Pull request 194 (mstarch-dk/tada). Built as planned.
Evidence: 1 and 2: unit tests of the notes with hostile text, TestDrafts and TestReview (whole runs), TestGates (SecretsIn). 3: TestDrafts, TestNeverADraft (14 cases that never reach the stand-in for GitHub), TestNoDraftsThere, TestOpenDraft. 4: make runcontrol-test, TestUnusualCost. 5: TestNight and the test of tada status.
make check: all required suites passed, on 799d6200 and 12a1437e. Not run: kind-e2e, kill-test.
Found on the way: backlog-tools ends the runs of a planner with the same query, so it has a right to runs.too_hard as well.
Open: ADR-0026, 0037, 0040 and 0046 have sentences that this change makes untrue. The proposed wording is in the pull request. It stays a draft until the owner has accepted it.
Migration 00056 has to follow 00055 of pull request 191.

The owner accepted the wording on 2026-12-28. ADR-0026, 0037, 0040 and 0046 are changed in pull request 194.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Merged on 2026-12-28 in pull request 194. A pull request starts with what needs attention, as cleaned and scanned text of agents; unfinished work that is safe to show becomes a draft; items that were too hard no longer pause a repository, and an unusual cost only prevents another try; tada status lists the last 24 hours. Evidence is in the notes. Not run: kind-e2e and kill-test, and dev-e2e and the whole runs with drafts not again after main was merged in.
<!-- SECTION:FINAL_SUMMARY:END -->
