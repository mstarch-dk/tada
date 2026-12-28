---
id: TASK-56.3
title: 'Knowledge: the next run on an item knows why the last one failed'
status: To Do
assignee: []
created_date: '2026-12-28T16:20:57Z'
labels:
  - backlog
dependencies: []
references:
  - docs/research/agent-orchestration.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - internal/backlog/agent.go
  - internal/promotion/keeper.go
parent_task_id: TASK-56
priority: medium
type: feature
ordinal: 150000
workflow_history:
  - at: '2026-12-28T16:20:58Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
When a person rejects a change and releases the item again, the new run starts as if nothing had happened. ForStart in internal/backlog/agent.go gives it the criteria, the parent, the results of the items before it and the answers of people, and nothing about earlier runs of the same item. So it can make the same mistake again, although a person has written down what was wrong. Checked in the code on 2026-12-28.

The parts differ in how far they can be trusted. The reason of a person who rejected in tada is that person's word. What a gate or tada measured is a fact, but its output contains text of the repository. What the agent or the reviewer wrote is only a claim, and a hostile run could use it to steer the next one.

A pull request that was closed on GitHub has only a fixed text as its reason. Comments there belong to TASK-21.19 [PR follow-up].
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A new run gets, for the last run on its item, how it ended and the reason of the person who rejected it, marked as data
- [ ] #2 It gets which gates failed or that a finding of the reviewer stood, in fixed words of tada and without text of an agent or output of a check
- [ ] #3 A reason that belongs to an older text of the item is marked as such
- [ ] #4 A change that was closed on GitHub says only that, and invents no reason
- [ ] #5 The page of the release shows what the agent will get from the earlier run
- [ ] #6 ADR-0038 and docs/architecture/agent-run.md say so, with the owner's yes for the ADR, and a test with a hostile earlier run shows that none of its text arrives
<!-- AC:END -->
