---
id: DRAFT-1
title: Knowledge that outlives a run (epic)
status: Draft
assignee: []
created_date: '2026-12-28T16:09:00Z'
updated_date: '2026-12-28T16:09:21Z'
labels:
  - epic
  - research
dependencies: []
references:
  - docs/research/agent-orchestration.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
priority: medium
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A later run should know what an earlier one learned, and no unread text of an agent may steer it. Epic A of docs/research/agent-orchestration.md, which has the evidence and how sure it is.

Today a closing note reaches later agents only after an approval in tada. A change that goes to GitHub without one keeps its note hidden for good, so unattended work collects no knowledge. The text for a new run does not name the reason of an earlier rejection either.

Features to refine into sub-tasks:
- A1 (S to M, first): a person sees the notes of merged changes on one page and accepts several at once. A merge alone does not count.
- A2 (S): the next run on an item knows why the last one failed. Check first what it gets today. The reason of a person counts as their word, what an agent tried is a claim.
- A3 (M, after months of real runs): from rejections, edits before the merge and repeated findings, an agent drafts one short rule with its source. A person puts it into AGENTS.md, which is a protected path.
- A4 (S): the same items with and without notes. Can share runs with TASK-21.28 [Comparison of the pipelines].

The owner decides first: may a person accept a note without having seen the change (recommended: yes, for merged changes, each note shown in full)? This probably changes ADR-0038, and touches threats T25 and T31.

Not in this epic: a vector database, memory that agents write unread, and general notes about a repository.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each feature is a sub-task that is done, or declined with a reason
- [ ] #2 The owner's decision is recorded, and the ADR says what holds
- [ ] #3 Knowledge from a change that went out without an approval in tada reaches a later run, and only after a person accepted its text
<!-- AC:END -->
