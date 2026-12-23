---
id: TASK-21
title: 'Phase 2: General pipeline, definitions and choice of models (epic)'
status: To Do
assignee: []
created_date: '2026-12-22T07:37:29Z'
updated_date: '2026-12-23T20:45:04Z'
field_updated_at:
  content: '2026-12-23T20:45:04.890Z'
labels:
  - phase-2
  - epic
milestone: m-2
dependencies: []
references:
  - plans/01-platform-plan-v3.md
  - docs/research/success-criteria.md
  - docs/threat-model.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
priority: high
type: feature
ordinal: 67000
workflow_history:
  - at: '2026-12-22T07:37:30Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Phase 1 makes a pull request for one bug, with a fixed flow and one agent. Phase 2 builds one general pipeline for bug fixes, small features, added tests and refactorings (ADR-0039), definitions instead of a fixed flow, an independent reviewer, and what a person needs to release, answer and steer. It is the ground for TASK-30 [Unattended work].

What tada is measured by, decided by the owner on 2026-12-23: tada contributes tooling, controls, gates and security. It can hardly make a model write better code, so the number of wrong patches does not judge tada. What counts is which model did which work, how much of it was accepted, and at what cost, so that the owner can choose models with it (21.25 [Scoreboard of models], 21.30 [Model for each role]). This replaces the second decision of the success criteria, tada against one review by a second model.

Start rule, decided by the owner on 2026-12-22: tasks that work with the fake or replay model on compose and kind may start now. A task that spends money on real models (label spend) or deploys to the pilot (label pilot) needs the owner's yes first. A real run on a real repository also needs 12.17 [Security review]. (Until 2026-12-23 both also waited for 12.18 [Pilot: ten tasks], which the owner cancelled.)

For whoever works on these tasks:
- Eval cases and their hidden checks live in a private repository (21.1 [Eval harness]). Do not describe new faults in this public repository while they are used for measuring.
- A migration takes its number when it is merged; two branches with the same number were a problem in TASK-18 [Delete run branches].
- 21.29 [Plan with the change], 21.30 [Model for each role] and 21.23 [General pipeline] change internal/bugfix, and 21.8 [Test integrity], 21.12 [Dependencies], 21.16 [Acceptance traceability] and 21.27 [Checks by type] the gates in internal/gates. Merge them one at a time.
- Each task changes its diagram in docs/architecture in the same change.

Order:
1. 21.29 [Plan with the change] and 21.30 [Model for each role]
2. 21.15 [Clarification], 21.8 [Test integrity], 21.16 [Acceptance traceability] and 21.27 [Checks by type]
3. 21.23 [General pipeline]
4. 21.28 [Comparison], 21.31 [Phase 2 on the pilot] and 21.24 [Security review]; 21.19 [PR follow-up] after 30.2

Beside it, at any time: 21.22 [Failure classification] and then 21.25 [Scoreboard of models], 21.12 [Dependencies] (needed before the mode auto), 21.14 [Check before the release], 21.18 [Live steering].
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 All tasks of milestone m-2 are Done
- [ ] #2 The general pipeline is green with the fake model on compose and on kind, for all four types of work
- [ ] #3 The scoreboard shows the first real runs for each model, with accepted work and cost
- [ ] #4 The owner has chosen the default model for each role with it
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: goal, order and criteria changed after ADR-0038 to 0040, TASK-29 and the decision of the owner about the measuring. Before, the phase ended with a decision to go on or stop, from the wrong patches found by tada and by one review with a second model. 21.2 [Simpler competitor] and 21.21 [UI for intake] are archived. 21.9 [Reproducer] and 21.11 [Coverage] left the phase.

2026-12-23: 12.18 [Pilot: ten tasks] is cancelled by the owner. Its go is no longer a condition for phase 2.
<!-- SECTION:NOTES:END -->
