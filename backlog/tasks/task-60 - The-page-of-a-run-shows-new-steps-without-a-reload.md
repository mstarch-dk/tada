---
id: TASK-60
title: The page of a run shows new steps without a reload
status: Done
assignee:
  - '@claude'
created_date: '2026-12-29T07:54:54Z'
updated_date: '2026-12-30T10:56:09Z'
field_updated_at:
  status: '2026-12-30T10:56:09.563Z'
  assignee: '2026-12-30T09:03:44.813Z'
  content: '2026-12-30T10:56:09.564Z'
labels:
  - pilot
milestone: m-2
dependencies: []
references:
  - web/src/api.ts
  - web/src/run.tsx
  - web/src/lists.tsx
modified_files:
  - web/src/live.tsx
  - web/src/run.tsx
  - web/src/waiting.tsx
  - web/src/api.ts
  - internal/auth/sessions.go
  - db/queries/auth.sql
priority: medium
type: enhancement
ordinal: 158000
workflow_history:
  - at: '2026-12-29T07:54:55Z'
    status: To Do
  - at: '2026-12-30T09:03:44Z'
    from: To Do
    status: In Progress
  - at: '2026-12-30T09:22:55Z'
    checked: {ac: [1, 2, 3, 4]}
  - at: '2026-12-30T10:56:09Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Found in the first real run, 12.21 [First real bug fix by tada]. The pages load their data once. The owner followed a run of 48 minutes on its page and had to reload it to see that it waited for a yes to the plan, or that the change was ready. tada follow shows it at once, but needs a login on the command line, which docs/assistants.md advises against where an assistant works. What somebody is typing or deciding must not change under their eyes: useLoad in web/src/api.ts exists for that.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 While a run is active, its page shows a new step, a wait and the end within a minute, without a reload
- [x] #2 Waiting for me shows a new entry in the same way
- [x] #3 A text that a person is writing stays, and a change that is shown for approval is never exchanged without the person noticing
- [x] #4 A page in a hidden tab asks the server for nothing
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. web/src/api.ts: a second hook, useLive, on top of useLoad. While its tab is visible and the page says that something can still change, it asks every 30 seconds, and at once when the tab comes back. Its answers never switch a button off. The page decides whether an answer may replace what is shown; if not, it is kept as news behind a notice, until the person asks for it. A failure keeps the page and is shown.
2. A small context (held) in which forms say that a person writes or decides something in them. Used by the forms for an answer, steering, resuming, the decision, the mode, the review and a request, and by an opened plan or question.
3. run.tsx: live while the run is queued, running or waiting. It is not live after the end, so a change shown for approval is never loaded again by itself. Another tree, another content of an undecided change, and another plan or question are only announced. The same holds for everything that would take away a form in which somebody writes.
4. waiting.tsx: live always. New entries appear; an entry that the person has open and that changed or went away is only announced.
5. api: a request that a page sends by itself has the header Tada-Unattended and does not count as use of the session, so that an open page does not keep an unused session alive (reason 2 in ADR-0035, point 6).
6. Tests: web (new file live.test.tsx, with fake time) and internal/auth against the database.
7. Docs: docs/guide/runs.md, docs/guide/decide.md if needed, web/README.md, docs/limits if it applies. No diagram shows this.
8. ADR-0035 point 6 becomes untrue. Propose the new text to the owner; the ADR changes only after the yes, in the same pull request.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
useLive (web/src/live.tsx) looks every 30 seconds while the run goes on and the tab is visible. After the end the page never changes by itself. Forms call useHold. api does not count a request with Tada-Unattended as use of the session. ADR-0035 point 6 needs a new text: proposed in the pull request, waits for the owner.

make check passed on d5c1065. Also watched in a headless Chromium on the local stack, with a scripted run in the mode plan and no reload: the wait and its entry on Waiting for me appeared within 30 s, and so did the next step after the yes, and the end of a run. Open: the owner's yes to the new text of ADR-0035, point 6.

The owner accepted the new text of ADR-0035, point 6, on 2026-12-30. It is in the pull request.

Merged as fc1677ac (#219).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The page of a run and Waiting for me look for news every 30 seconds while their tab is visible. What a person reads, writes or decides about is not exchanged: the page says that there is news. Such a request does not count as use of the session. ADR-0035 says so. Tested with make check and in a real browser on the local stack.
<!-- SECTION:FINAL_SUMMARY:END -->
