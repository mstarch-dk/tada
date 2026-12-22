---
id: TASK-11
title: Record merges and reverts of promoted changes
status: Done
assignee:
  - '@claude'
created_date: '2026-12-19T20:11:00Z'
updated_date: '2026-12-22T07:22:07Z'
field_updated_at:
  content: '2026-12-21T21:45:35.247Z'
  status: '2026-12-22T07:22:07.339Z'
labels:
  - phase-1
milestone: m-1
dependencies:
  - TASK-12.12
references:
  - docs/adr/0018-tada-ends-at-the-merged-product-pull-request.md
priority: medium
type: feature
ordinal: 40000
workflow_history:
  - at: '2026-12-21T21:32:07Z'
    checked: {ac: [1, 2, 3, 4, 5, 6, 7]}
  - at: '2026-12-22T07:22:07Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Success criterion 4 allows less than 5 % reverted within 30 days, and nothing measures that yet. ADR-0018 decided which signals count and that only certain links do. The record must start with the first promotion, because merges that nobody recorded cannot be linked later without manual work.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A merged promotion is recorded with its merge commits for a merge commit, a squash and a rebase
- [x] #2 A revert is linked to the right promotion and its runs, for git revert and for the revert button of GitHub; a revert of a revert cancels the first
- [x] #3 Caused-by: #<number> in a pull request counts only when its author has write access
- [x] #4 A signal without a certain link is shown, but is not in the revert rate
- [x] #5 The revert rate within 30 days is shown with the number of merges behind it, and leaves out changes whose 30 days are not over
- [x] #6 Text of a signal reaches no agent, and a signal starts no run
- [x] #7 It works without a public address of the platform
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Merge commits (internal/promotion/outcome.go): when integrations records a merge, it stores every commit that the merge put on main. Merge commit: the merge and the commits below it that main did not have. Squash: the one commit. Rebase: the commits of the pull request, found again on main by message and author date; if they do not match, only the last one.
2. Migration 00012_outcomes.sql: table outcome_signals (one row per revert commit on main, per merged pull request with Reverts #n, and per merged pull request with Caused-by: #n), only hashes, numbers and the login, never text. A row in outcome_metrics for every merged promotion, made with the merge.
3. Watcher in the round of the keeper, once an hour per repository and under the same lock: reads the new commits on the product's main and the pull requests merged since the last look. integrations asks GitHub; nothing calls tada, so no public address is needed. Fixed patterns only: 'This reverts commit <sha>', 'Reverts #<n>' or 'Reverts <owner>/<repo>#<n>', 'Caused-by: #<n>'. The write access of the author of a pull request is asked from GitHub.
4. Links, worked out again each round from all signals: a revert of a commit of a promotion, or of its pull request, is exact. Signals that share commits are one revert (the commit and its pull request). A revert of a revert cancels it. Caused-by counts only from authors with write access, Reverts #n likewise. Uncertain: a reverted commit that says it is a change of tada, but tada did not record it, and Caused-by or Reverts from an author without write access. These are shown and not counted.
5. outcome_metrics gets reverted_at and blamed_at with their events (promotion.reverted, promotion.revert_cancelled, promotion.blamed, with the run). Revert rate: merges whose 30 days are over, and among them those reverted or blamed within 30 days.
6. api: OutcomeService.GetOutcomes for the role viewer; tada outcomes shows the rate, the number of merges behind it, those still in their 30 days, and the signals with their link.
7. Nothing of a signal reaches an agent: no text is stored, and integrations cannot start a run. Tests check both.
8. Tests: unit tests of the patterns and the links; make promotion-test with merge commit, squash, rebase of two commits, git revert, the revert button (a revert pull request as GitHub makes it), revert of a revert, Caused-by with and without write access, an uncertain signal, and no new runs.
9. Diagram docs/architecture/promotion.md, READMEs, dev/affected rules; make check, pull request.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built in internal/promotion (outcome.go, outcome_api.go), migration 00012_outcomes.sql, OutcomeService and tada outcomes.

- What a merge put on main: merge commit = the merge and the commits below it; squash = one commit; rebase = each new commit, found again by message and author date of the pull request's commits (GitHub lists them oldest first, the stand-in newest first; both are tried, every commit must match in place). Otherwise only the last.
- The watch runs in the round of the keeper, under its lock, at most once an hour (Keeper.Watch). It begins at the first promotion of a repository. It reads new commits on main and pull requests changed since the last look (GitHub sort=updated, the stand-in sort=recentupdate).
- Signals keep only hashes, numbers and the login, never text. Links are worked out again from all signals in every look. Signals that share a commit are one revert (the revert button: the pull request and its commit). Reverts #n and Caused-by count only from an author with write access, asked from GitHub at that time.
- Uncertain and shown, not counted: Caused-by or Reverts from an author without write access, and a revert of a commit that says it is 'Change of tada run <id>' but that tada did not record.
- Rate: merges whose 30 days are over, and among them those with a certain revert or blame within 30 days. Caused-by counts like a revert (ADR-0018 rule 4: a partial revert is marked with Caused-by).

Found on the stand-in: its squash does not keep git's 'This reverts commit' line, and tada-bot is not a writer there. Only an admin may read the rights of others on Forgejo, so TestOutcomes switches the keeper to the admin token after the promotions. The contract test at GitHub now also checks CanWrite and MergedPulls with the app; it has not run.

Limits: a partial revert by hand is invisible without Caused-by; merges recorded before this change keep only the last commit (no merged promotions exist yet); a rewritten main is read again from the first promotion.

Evidence (make promotion-test RUN=TestOutcomes and go test ./internal/promotion):
- #1: TestOutcomes merges three changes as merge commit (the merge and tada's commit), squash (one commit) and rebase of two commits (both); TestRebased.
- #2: git revert -m 1 of the merge commit, the revert button (pull request with Reverts owner/repo#n, opened by a writer), and the button on that revert, which cancels it (events promotion.reverted, promotion.revert_cancelled with the run); TestLinks also has a third revert.
- #3: Caused-by from a writer is exact; from a person whose write access was taken away it is uncertain; TestLinks.
- #4: those and a revert of a look-alike commit of tada are uncertain, shown by GetOutcomes, and not in the rate.
- #5: GetOutcomes: 0 merges and 3 waiting today; 3 merges, 2 reverted, 0 waiting after 30 days.
- #6: a marker text in a pull request is in no signal and no event; runs and work items stay the same; integrations has no way to start a run.
- #7: the keeper reads the stand-in, which has no webhook; integrations listens on no port.
make check: all quick checks, auth-test, dev-e2e, kind-e2e and promotion-test passed; migrations-test failed on the fill of TestExistingDatabase, was fixed and passed alone.

2026-12-21, after the merge: make github-contract-test passed at GitHub on mstarch-dk/tada-promotion-test with the app tada-mstarch (without WAIT_FOR_APPROVAL). The app may read the write access of a person (yes for the owner, no for an unknown login) and list merged pull requests. This closes the open risk of the summary.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
integrations now records every commit that a merge put on main (merge commit, squash, rebase), and once an hour reads the product's main and merged pull requests for reverts and Caused-by. Only fixed patterns count and no text is kept. Links are exact or shown as uncertain, a revert of a revert cancels the first, and Caused-by and Reverts count only from authors with write access. tada outcomes shows the revert rate within 30 days with the merges behind it and the merges still in their window.

Verified with make promotion-test (TestOutcomes on the stand-in), unit tests and make check.

Risks: write access and the pull request list have run only against the stand-in; the GitHub contract test now checks them with the app, but has not run. A partial revert by hand is invisible without Caused-by.
<!-- SECTION:FINAL_SUMMARY:END -->
