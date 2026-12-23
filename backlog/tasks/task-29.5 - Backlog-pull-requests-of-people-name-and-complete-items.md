---
id: TASK-29.5
title: 'Backlog: pull requests of people name and complete items'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:40Z'
updated_date: '2026-12-23T07:53:06Z'
field_updated_at:
  status: '2026-12-23T07:53:06.188Z'
  assignee: '2026-12-23T07:05:28.751Z'
  content: '2026-12-23T07:53:06.188Z'
labels:
  - backlog
  - promotion
dependencies:
  - TASK-29.1
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
modified_files:
  - db/migrations/00027_item_pulls.sql
  - db/queries/item_pulls.sql
  - db/queries/promotion.sql
  - dev/affected/rules.go
  - dev/schema/migrations_test.go
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/architecture/pipeline.md
  - docs/architecture/promotion.md
  - docs/architecture/schema.md
  - docs/architecture/services.md
  - docs/threat-model.md
  - docs/user-stories.md
  - internal/README.md
  - internal/backlog/README.md
  - internal/backlog/pull.go
  - internal/backlog/pull_test.go
  - internal/gen/db/item_pulls.sql.go
  - internal/gen/db/models.go
  - internal/gen/db/promotion.sql.go
  - internal/promotion/README.md
  - internal/promotion/change.go
  - internal/promotion/contract_test.go
  - internal/promotion/forgejo_test.go
  - internal/promotion/github.go
  - internal/promotion/github_test.go
  - internal/promotion/items.go
  - internal/promotion/items_forgejo_test.go
  - internal/promotion/items_test.go
  - internal/promotion/keeper.go
  - internal/promotion/outcome.go
  - internal/promotion/outcome_forgejo_test.go
parent_task_id: TASK-29
priority: medium
type: feature
ordinal: 78000
workflow_history:
  - at: '2026-12-22T20:42:40Z'
    status: To Do
  - at: '2026-12-23T07:05:28Z'
    from: To Do
    status: In Progress
  - at: '2026-12-23T07:53:06Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Work without tada is invisible to it today. When a merge completes an item, whatever waited for it can begin, and the backlog stays right without anybody maintaining it. integrations already reads merged pull requests with fixed patterns (ADR-0018).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The lines Item and Completes with a number are found in merged pull requests, and only from authors with write access
- [x] #2 Completes makes the item done and is in its history; a second look changes nothing
- [x] #3 Branches, commits and pull requests of tada carry the number of the item
- [x] #4 No other text of a pull request is stored or reaches an agent
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Migration 00027: item_pulls keeps what a merged pull request said about an item (numbers, author, access, result), so that a second look changes nothing; item_pull_watch keeps how far a product was read; promotions.branch keeps the name of a branch that exists already.
2. internal/backlog/pull.go: one transaction that records the line, links the pull request and completes the item. The rules for declined items and for items that tada works on are there.
3. internal/promotion/items.go: finds the lines Item and Completes in merged pull requests, asks GitHub for the write access of the author, and calls the backlog. Every five minutes, also before the first promotion of tada.
4. Naming: branch tada/MR-12-<run>, commit "Change of tada run <run> for MR-12", title and table of the pull request.
5. Tests: patterns without GitHub, rules in make backlog-test, the whole way on the throwaway Forgejo in make promotion-test, with a search for the text of the pull request in every table.
6. Docs: promotion.md, services.md, schema.md, pipeline.md if needed, threat model, READMEs, rules of dev/affected. Then make check and the pull request.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Decided here:

- integrations looks every five minutes, not once an hour as for reverts, because something may wait for a completed item. It starts at its first look at a repository, also before the first promotion of tada. Pull requests merged before that do not count.
- Each line counts once (table item_pulls). So an item that a person opens again stays open. A line that is added after the merge counts.
- Write access is asked at the first look, and that answer stays.
- Completes makes an item done also with open criteria, which stay open. A declined item only gets the link. If tada works on the item, it waits until tada does not.
- The link in the item is made by tada from the number. The login of the author is in item_pulls and in the event work_item.completed.
- The number is in the branch, the commit and the pull request on the product. Branches and commits in staging keep only the run id: the rights of the agent, the check of the history of staging and the clean-up depend on these names. This reads criterion 3 as ADR-0038 does ("the branch, the commit and the pull request").
- promotions.branch keeps the name, so a promotion under way at the update keeps its old branch.
- The GitHub App needs no new right: the permission of the author is read as for Caused-by.

To know:
- goose refuses a lower migration number after a higher one. If 00027 is applied first, 29.2 (00025) needs a higher number.
- The shared compose database has 00027 and 00028 (from the branch of 29.7). 00027 was applied with goose -allow-missing.
- In the local stack the bot of the stand-in may not read the rights of others, so a line about an item gives an error in each round there. GitHub lets the app do it.
- Not tried against GitHub itself.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
integrations reads "Item: MR-12" and "Completes: MR-12" in merged pull requests of authors with write access. Completes makes the item done, once. tada names the item in its branch, commit and pull request on the product.

Evidence:
1. TestItemLines (the pattern); TestItems on the throwaway Forgejo, with an author who may write and one who may not
2. TestItems (history, event, second look after the item was opened again); TestMergedPulls (each state of an item)
3. TestPromotion, TestPullRequestText, TestOlderBranch
4. TestItems searches every table for the other text of the pull requests, and no run started

make check passed: backlog-test and dev-e2e on 53f33ca, migrations-test and promotion-test on 606119c with nothing for them changed since. Skipped although recommended: kind-e2e, because dev-e2e applies the same migration.
<!-- SECTION:FINAL_SUMMARY:END -->
