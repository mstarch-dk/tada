---
id: TASK-56.3
title: 'Knowledge: the next run on an item knows why the last one failed'
status: Done
assignee: []
created_date: '2026-12-28T16:20:57Z'
updated_date: '2027-01-01T15:43:04Z'
field_updated_at:
  status: '2027-01-01T15:43:04.257Z'
  content: '2026-12-31T14:01:08.731Z'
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
  - at: '2026-12-31T13:22:06Z'
    from: To Do
    status: In Progress
  - at: '2026-12-31T14:01:08Z'
    checked: {ac: [1, 2, 3, 4, 5, 6]}
  - at: '2027-01-01T15:43:04Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
When a person rejects a change and releases the item again, the new run starts as if nothing had happened. ForStart in internal/backlog/agent.go gives it the criteria, the parent, the results of the items before it and the answers of people, and nothing about earlier runs of the same item. So it can make the same mistake again, although a person has written down what was wrong. Checked in the code on 2026-12-28.

The parts differ in how far they can be trusted. The reason of a person who rejected in tada is that person's word. What a gate or tada measured is a fact, but its output contains text of the repository. What the agent or the reviewer wrote is only a claim, and a hostile run could use it to steer the next one.

A pull request that was closed on GitHub has only a fixed text as its reason. Comments there belong to TASK-21.19 [PR follow-up].
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A new run gets, for the last run on its item, how it ended and the reason of the person who rejected it, marked as data
- [x] #2 It gets which gates failed or that a finding of the reviewer stood, in fixed words of tada and without text of an agent or output of a check
- [x] #3 A reason that belongs to an older text of the item is marked as such
- [x] #4 A change that was closed on GitHub says only that, and invents no reason
- [x] #5 The page of the release shows what the agent will get from the earlier run
- [x] #6 ADR-0038 and docs/architecture/agent-run.md say so, with the owner's yes for the ADR, and a test with a hostile earlier run shows that none of its text arrives
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
The owner accepted the change of ADR-0038 on 2026-12-31, with two choices: a rejection stays known until a newer one replaces it, and the reason stays out where agents may read only public items.

1. ADR-0038: point 1 names it, and point 6 has the rules. Draft pull request.
2. internal/backlog/earlier.go, called by ForStart: how the last run ended, which gates failed at its last checks, whether a finding stood, and the last rejection. Only status, kinds and names come from the database. Every sentence is fixed in the code, and the stored end reason, summaries and findings are never read. An unknown gate gets a general name. The only free text is the reason of the person, without secrets. No migration.
3. A reason is marked as older if the title, the description or a criterion changed after its run began.
4. PreviewRelease returns the same text, and the page of the release shows it for each item.
5. Tests: each kind of end, the rejection, older text, closed on GitHub, public repositories, and a hostile earlier run that writes into every field an agent can reach.
6. agent-run.md, the READMEs, the threat model, the guide and the changelog. Then make check.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built in PR 236. Evidence: TestReasonOfARejection (1, 3, 4), TestHowTheLastRunEnded and TestFailedGatesOfTheLastRun (1, 2), TestPrivateReason (public repositories), TestHostileEarlierRun (6). Each compares the text at the start with that of the preview, and web/src/release.test.tsx shows it on the page (5). Not opened in a browser, and no real model has used it.

Decided: the end reason, summaries of gates and findings are never read; each value of tada becomes a fixed sentence in internal/backlog/earlier.go. A gate without words there is 'another check'. A change of the parent does not mark a reason as older, only one of the title, the description or a criterion. No migration.

make check passed on 639682c1. The task becomes Done when the owner merges.
<!-- SECTION:NOTES:END -->
