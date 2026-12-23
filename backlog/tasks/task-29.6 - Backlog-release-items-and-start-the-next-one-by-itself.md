---
id: TASK-29.6
title: 'Backlog: release items, and start the next one by itself'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:40Z'
updated_date: '2026-12-23T12:36:51Z'
field_updated_at:
  status: '2026-12-23T12:36:51.224Z'
  assignee: '2026-12-23T11:53:43.342Z'
  content: '2026-12-23T12:36:51.224Z'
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
  - at: '2026-12-23T11:53:43Z'
    from: To Do
    status: In Progress
  - at: '2026-12-23T12:36:51Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5, 6, 7, 8, 9]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An operator starts each run by hand, so their time grows with the number of items. ADR-0038 replaces this with a release: a decision of a person about one text, after which tada may start the item later. This changes a rule that protects against T22, so it needs special care.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A person releases one item, several or an epic on a page, with a supported type of ADR-0006 for each
- [x] #2 A change of title, text or criteria by an assistant or an agent ends the release; one by a person who may release does not
- [x] #3 A released item starts when everything that blocks it is done, nothing is paused and the limits allow it; the highest priority goes first
- [x] #4 A failed item goes to a person and holds up only what depends on it
- [x] #5 No other way starts an item, shown with an import, an assistant and a run
- [x] #6 The pipeline diagram and the threat model are updated
- [x] #7 The release shows the requests that tada can foresee for the chosen items, and a person can answer them there
- [x] #8 An item begins only when all requests that it waits for have a yes; a need that shows during a run ends the run and raises one request
- [x] #9 A run of a released item has the right of the person who released it to pull packages, looked up when it begins
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Rules (internal/backlog): release several items or an epic in one transaction (all or none); a preview with the texts that the person accepts, what cannot be released, the open requests, and those that fixed rules foresee (a protected path or an unknown registry in the text). A change of the parent's text by somebody who may not release ends the release too, because the agent gets that text.
2. Data: migration 00031, only new columns: repositories.start_settings (NULL: nothing starts by itself) and runs.pull_packages.
3. Start: the worker takes the most important startable item under the lock of run_controls and of the backlog, looks again, creates and admits the run in one transaction, as the person who released it. An administrator sets with `orchestrator-worker auto-start` which model and agent it uses. A start by hand also needs a yes for each request.
4. Packages: new right PullPackages (admin). Looked up when a run is admitted, stored on the run, used for the sandbox of the agent and the gates.
5. Need during a run: a tool backlog/ask for agents raises one request, ends the run as stopped and gives the item back with its release. After a yes it begins again, and the agent gets the answer.
6. API in a new file release.proto (PreviewRelease, ReleaseItems, EndRelease), page /backlog/<repository>/release, where requests are answered too. An assistant is refused by default; a test shows it.
7. Tests for each criterion, diagrams, threat model T22, ADR notes, READMEs, dev/affected, make check, pull request.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
People release one item, several or an epic on a page, and orchestrator-worker starts the most important startable one by itself, as the person who released it (pull request 106).

Decided while building: nothing starts by itself until an administrator runs orchestrator-worker auto-start for the repository; a release covers the text of the parent too; tada foresees requests by fixed rules (protected files, unknown registries); a question of an agent (tool backlog/ask) ends its run, keeps the release and needs an administrator; if the releaser lost the right, the release ends at the start.

Evidence: 1 TestReleaseSeveral and web/src/release.test.tsx; 2 TestReleaseEnds; 3 TestReleasedStarts, TestReleasedOnce; 4 TestReleasedFails; 5 TestReleasedIsTheOnlyWay; 6 pipeline.md and threat-model.md; 7 TestForeseen and the web test; 8 TestReleasedWaitsForAnswers, and TestReleased with a real worker and sandbox; 9 TestReleasedPulls. An assistant is refused: assistants_test.go, TestReleaseRights.

make check on 6d6510c passed except migrations-test, whose comparison did not know the new column; fixed, and it passes. After merging #105 only the quick checks, auth-test and backlog-test ran again.

Open: no real model has used the tool ask. An installation needs a new signed version of the definitions and an approval of backlog/ask.
<!-- SECTION:FINAL_SUMMARY:END -->
