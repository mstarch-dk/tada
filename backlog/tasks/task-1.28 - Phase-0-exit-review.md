---
id: TASK-1.28
title: Phase 0 exit review
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-19T21:32:00Z'
labels:
  - phase-0
  - review
milestone: m-0
dependencies:
  - TASK-1.2
  - TASK-1.3
  - TASK-1.4
  - TASK-1.5
  - TASK-1.6
  - TASK-1.7
  - TASK-1.8
  - TASK-1.9
  - TASK-1.10
  - TASK-1.11
  - TASK-1.12
  - TASK-1.13
  - TASK-1.14
  - TASK-1.15
  - TASK-1.16
  - TASK-1.17
  - TASK-1.18
  - TASK-1.19
  - TASK-1.20
  - TASK-1.21
  - TASK-1.22
  - TASK-1.23
  - TASK-1.24
  - TASK-1.25
  - TASK-1.26
  - TASK-1.27
  - TASK-1.29
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: high
type: task
ordinal: 29000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Phase 0 exists to remove unknowns before platform code is written. The exit review checks that it did, and that decisions which changed the plan are reflected in it before phase 1 starts building on them.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Every child task is Done and each task acceptance criteria are checked
- [x] #2 All ADRs listed in plan v3 section 16 phase 0 are Accepted
- [x] #3 The hello-path test is green in CI on a clean runner for compose and kind
- [x] #4 Threat model open items are triaged into tasks or explicitly accepted
- [x] #5 Plan v3 is updated (or a v3.1 note added) for every decision that changed it
- [x] #6 Draft task outlines for phase 0.5 and phase 1 exist in the backlog
- [x] #7 The owner records a go or no-go decision for phase 1
- [x] #8 The diagrams in docs/architecture match the accepted ADRs, and what they mark as built or planned is correct
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Check that all child tasks are done with their criteria. 2. Check the ADRs of plan section 16. 3. Compare plan v3 with every accepted ADR and add missing notes. 4. Triage the open items and the untracked phase 1 threats. 5. Compare the diagrams with the ADRs, cmd/ and compose. 6. Run the local end-to-end tests; the run on GitHub needs the owner's request. 7. Give the owner a summary for the go or no-go.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-19: phase 1 is outlined for criterion 6: milestone m-1 with the epic TASK-12, its 19 subtasks, and TASK-2, 3, 4, 9, 10 and 11. The owner has not reviewed the outlines yet. TASK-5 is not in the milestone, because the threat model needs it before staging; decide in this review whether the pilot needs it.

2026-12-19: the owner approved the outlines of phase 1.

2026-12-19, review:
Tasks: the other 29 child tasks are done with all criteria checked. CI runs less than criterion 1 of TASK-1.4 says, by the owner's decision.
ADRs: all listed in plan section 16 are accepted. ADR-0017 (Mistral) is on the branch task-6-baseline, not on main.
Plan: notes added for goose, the minimum controls, Dex in the local stack and the reduced CI.
Threat model: every minimum control and open item names the task that builds it. O11 closes with TASK-6. Phase 2 and later threats have no tasks yet.
Diagrams: compared with the ADRs, cmd/ and compose. pipeline.md names the tasks for its open points; the data flows of the threat model now show the login.
Found and fixed: make kind-e2e failed, because the worker kept an old Forgejo token after a new seed. Local end-to-end tests pass on compose and kind.
Open: criterion 3, a run of e2e.yml on GitHub, which the owner must ask for; the last green one was on 2026-12-18, before several changes. Criterion 7, the go or no-go of the owner.

2026-12-19: e2e.yml is green on GitHub for compose and kind, on main at 16bb812: https://github.com/mstarch-dk/tada/actions/runs/50541335463
2026-12-19: the owner decided: go for phase 1.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Phase 0 is reviewed and closed. The owner gave a go for phase 1 on 2026-12-19.

The plan, the threat model and the diagrams match the accepted ADRs, and every minimum control names the task that builds it. The end-to-end test is green on GitHub from a clean checkout, on compose and on kind. The review found and fixed one bug: the worker in kind kept an old Forgejo token after a new seed.

Known risks at the go: phase 1 has more work than the three weeks in the plan suggest, and it cannot yet show the advantage of an independent reviewer, which comes in phase 2. TASK-12.1 and TASK-12.11 can change the plan, so they come early.
<!-- SECTION:FINAL_SUMMARY:END -->
