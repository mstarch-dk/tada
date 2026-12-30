---
id: TASK-65.1
title: 'Page of a run: show what a person wrote with a yes, an answer or a message'
status: To Do
assignee: []
created_date: '2026-12-30T11:45:37Z'
labels:
  - pilot
milestone: m-2
dependencies: []
references:
  - web/src/steer.tsx
  - cmd/tada/show.go
  - proto/tada/v1/run.proto
  - docs/adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md
parent_task_id: TASK-65
priority: medium
type: enhancement
ordinal: 179000
workflow_history:
  - at: '2026-12-30T11:45:38Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Found on the pilot on 2026-12-30, in the run of TASK-10 of market-radar. The owner said yes to a plan with a comment that changed what the agent had to build, and then could not find the comment anywhere. It was stored and the agent had it, but *What people did* and `tada show` say only that somebody answered. Whoever approves the change needs it: the plan alone no longer says what was asked for.

The page leaves the text out on purpose, because its list comes from the audit log, which does not keep texts of messages and answers. That stays. The texts are in two other places: `run_waits.answer`, and `run_messages.text`, which is deleted together with the transcript 30 days after the run. ADR-0027 names neither of them, so who may read them and for how long has to be decided first. A change of the ADR needs the yes of the owner.

The text is by a person and is not checked. It can contain a secret, so it needs the same care as other texts on the page.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The owner has decided who may read these texts and for how long, and ADR-0027 says it
- [ ] #2 The page of a run shows the comment that came with a yes to the plan, next to that plan, with the person and the time, while the run works and when its change waits for a decision
- [ ] #3 The page shows the text of an answer and of a message in the same way, and `tada show` prints all three
- [ ] #4 When a text has been deleted, the page and the command say so, and do not show an empty one
- [ ] #5 The audit log still keeps no text of a message or an answer
<!-- AC:END -->
