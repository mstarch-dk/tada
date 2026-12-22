---
id: TASK-29.6
title: 'Backlog: release items, and start the next one by itself'
status: To Do
assignee: []
created_date: '2026-12-22T20:42:40Z'
updated_date: '2026-12-22T21:19:08Z'
field_updated_at:
  content: '2026-12-22T21:19:08.486Z'
labels:
  - backlog
  - pipeline
dependencies:
  - TASK-29.2
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
parent_task_id: TASK-29
priority: high
type: feature
ordinal: 79000
workflow_history:
  - at: '2026-12-22T20:42:41Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An operator starts each run by hand, so their time grows with the number of items. ADR-0038 replaces this with a release: a decision of a person about one text, after which tada may start the item later. This changes a rule that protects against T22, so it needs special care.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A person releases one item, several or an epic on a page, with a supported type of ADR-0006 for each
- [ ] #2 A change of title, text or criteria by an assistant or an agent ends the release; one by a person who may release does not
- [ ] #3 A released item starts when everything that blocks it is done, nothing is paused and the limits allow it; the highest priority goes first
- [ ] #4 A failed item goes to a person and holds up only what depends on it
- [ ] #5 No other way starts an item, shown with an import, an assistant and a run
- [ ] #6 The pipeline diagram and the threat model are updated
- [ ] #7 The release shows the requests that tada can foresee for the chosen items, and a person can answer them there
- [ ] #8 An item begins only when all requests that it waits for have a yes; a need that shows during a run ends the run and raises one request
- [ ] #9 A run of a released item has the right of the person who released it to pull packages, looked up when it begins
<!-- AC:END -->
