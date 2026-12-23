---
id: TASK-29.5
title: 'Backlog: pull requests of people name and complete items'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:40Z'
updated_date: '2026-12-23T07:05:28Z'
field_updated_at:
  status: '2026-12-23T07:05:28.751Z'
  assignee: '2026-12-23T07:05:28.751Z'
  content: '2026-12-23T07:05:28.751Z'
labels:
  - backlog
  - promotion
dependencies:
  - TASK-29.1
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Work without tada is invisible to it today. When a merge completes an item, whatever waited for it can begin, and the backlog stays right without anybody maintaining it. integrations already reads merged pull requests with fixed patterns (ADR-0018).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The lines Item and Completes with a number are found in merged pull requests, and only from authors with write access
- [ ] #2 Completes makes the item done and is in its history; a second look changes nothing
- [ ] #3 Branches, commits and pull requests of tada carry the number of the item
- [ ] #4 No other text of a pull request is stored or reaches an agent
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
