---
id: TASK-11
title: Record merges and reverts of promoted changes
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T20:11:00Z'
updated_date: '2026-12-21T21:12:06Z'
field_updated_at:
  content: '2026-12-21T21:12:06.339Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Success criterion 4 allows less than 5 % reverted within 30 days, and nothing measures that yet. ADR-0018 decided which signals count and that only certain links do. The record must start with the first promotion, because merges that nobody recorded cannot be linked later without manual work.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A merged promotion is recorded with its merge commits for a merge commit, a squash and a rebase
- [ ] #2 A revert is linked to the right promotion and its runs, for git revert and for the revert button of GitHub; a revert of a revert cancels the first
- [ ] #3 Caused-by: #<number> in a pull request counts only when its author has write access
- [ ] #4 A signal without a certain link is shown, but is not in the revert rate
- [ ] #5 The revert rate within 30 days is shown with the number of merges behind it, and leaves out changes whose 30 days are not over
- [ ] #6 Text of a signal reaches no agent, and a signal starts no run
- [ ] #7 It works without a public address of the platform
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
<!-- SECTION:NOTES:END -->
