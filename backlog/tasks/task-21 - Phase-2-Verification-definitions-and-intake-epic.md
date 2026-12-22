---
id: TASK-21
title: 'Phase 2: Verification, definitions and intake (epic)'
status: To Do
assignee: []
created_date: '2026-12-22T07:37:29Z'
updated_date: '2026-12-22T07:40:01Z'
field_updated_at:
  content: '2026-12-22T07:40:01.837Z'
labels:
  - phase-2
  - epic
milestone: m-2
dependencies:
  - TASK-12.18
references:
  - plans/01-platform-plan-v3.md
  - docs/research/success-criteria.md
  - docs/threat-model.md
priority: high
type: feature
ordinal: 67000
workflow_history:
  - at: '2026-12-22T07:37:30Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Phase 1 makes a pull request, but its gates only show that tests pass, and in the baseline 3 of 12 patches were wrong although every test passed. Phase 2 builds what the plan calls the differentiator: verification that finds such faults, definitions instead of a fixed flow, and intake with clarification. The phase ends with the second decision of the success criteria: tada must stop more of the patches with wrong results than the same agent followed by one review with a second model. So the measurement (21.1 [Eval harness], 21.2 [Simpler competitor]) and the reviewer (21.10 [Independent reviewer]) come first.

Start rule, decided by the owner on 2026-12-22: tasks that work with the fake or replay model on compose and kind may start now. A task that spends money on real models (label spend) or deploys to the pilot (label pilot) does that part only after the go of TASK-12.18 [Pilot: ten tasks], and with the owner's yes.

For whoever works on these tasks:
- Eval cases and their hidden checks live in a private repository (21.1 [Eval harness]). Do not describe new faults in this public repository while they are used for measuring.
- A migration takes its number when it is merged; two branches with the same number were a problem in TASK-18 [Delete run branches].
- 21.5 [Interpreter], 21.9 [Reproducer] and 21.23 [Bug-fix pipeline v2] change internal/bugfix, and 21.7 [Gates as definitions], 21.8 [Test integrity], 21.11 [Coverage] and 21.12 [Dependencies] the gates in internal/gates. Merge them one at a time.
- Each task changes its diagram in docs/architecture in the same change.
- Code-health tracking stays in phase 4; mutation testing is only a spike here (21.11 [Coverage]).

What can run in parallel:
- Now: 21.1 [Eval harness], 21.3 [Definition language], 21.20 [UI v1] and 21.22 [Failure classification].
- After 21.3: 21.4 [platform-config], 21.5 [Interpreter], 21.6 [Typed artifacts], 21.7 [Gates as definitions], 21.13 [Risk tiers] and 21.17 [MCP gateway]; then the gates 21.8, 21.11 and 21.12, the reviewer 21.10 and steering 21.18.
- Critical path: 21.3, 21.5, 21.9, 21.23, 21.24, 21.25, with 21.1 and 21.10 alongside.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 All tasks of milestone m-2 are Done
- [ ] #2 The result of criterion 1 on the replay set is recorded for tada and for one review with a second model
- [ ] #3 The bug-fix pipeline as a definition is green with the fake model on compose and on kind
- [ ] #4 The owner has recorded the decision to go on, change course or stop
<!-- AC:END -->
