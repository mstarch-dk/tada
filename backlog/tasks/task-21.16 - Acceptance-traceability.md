---
id: TASK-21.16
title: Acceptance traceability
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:37Z'
updated_date: '2026-12-25T10:34:04Z'
field_updated_at:
  content: '2026-12-25T10:34:04.645Z'
  status: '2026-12-25T10:34:04.645Z'
  assignee: '2026-12-25T10:34:04.645Z'
labels:
  - phase-2
  - gates
  - intake
milestone: m-2
dependencies:
  - TASK-21.7
  - TASK-21.29
references:
  - plans/01-platform-plan-v3.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67160
workflow_history:
  - at: '2026-12-22T07:39:38Z'
    status: To Do
  - at: '2026-12-25T10:34:04Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Confirmed acceptance criteria are worth nothing if nobody checks that each one is met. Plan v3 maps every criterion to a check, a test or an explicit confirmation by a person, and blocks the gate while one is not mapped.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each acceptance criterion of an item (item_criteria) has a link to the test that shows it, from the plan of the agent, or is marked as not shown; the release by a person confirms the criteria
- [ ] #2 tada checks that the named test exists and passed, and the reviewer judges whether it fits the criterion
- [ ] #3 A criterion without a test waits for a person in manual, and is listed as not shown in auto and plan
- [ ] #4 The approver sees each criterion with its test and result
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Built on the branch of 21.27 [Checks by type] (mstarch-dk/tada#127), because both change the gates and the page of a run.

1. **Gate `criteria`** (check and definition), in the pipeline `bugfix` and ready for 21.23 [General pipeline]. `when: work.has_criteria`, `on_failure: warn`: so it never stops a change, in any mode. It needs no sandbox: it reads the plan, the files of the commit and the outcomes of the gate `tests`. A criterion is shown only if every test that the plan names for it is in the named file and passed. Everything else counts as not shown, with a reason in the words of tada: no plan or a wrong one, not named, a missing, skipped or failed test, a language that tada does not read, or a name that two tests can have.
2. **Languages:** Go and Python through `internal/gates/integrity`, where a new language plugs in.
3. **Handover:** `gate-results` version 4 has the criteria with their tests. The reviewer gets them and says for each shown criterion whether the tests fit: `review-findings` version 2. A task without criteria stays word for word the same, so the recordings and the comparison of reviewers stay valid.
4. **Approver:** the evidence of a change has the criteria. The page, `tada review` and `read_change` of an assistant show each with its tests, their result and the word of the reviewer. A test that the reviewer finds not to fit counts as not shown.
5. **Manual:** `ApproveChangeRequest` has the number of criteria that are not shown, like `unseen` for files (ADR-0042). Another number is refused, and the audit log has it. One place knows the mode, and today it says manual; 30.4 [Modes] gives it there.
6. **Pull request:** the numbers of the criteria without a test that passed come first. Only numbers, because the texts of the backlog need not be public and an agent chose the names of the tests.
7. Tests for the cheats, documents, diagrams, limits, and notes on ADR-0039 and ADR-0040.

No migration: `item_criteria` and `gate_results` have what is needed.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22, ADR-0039: needed for features, so it no longer waits for 21.14 [Intake]; a person can write the criteria. In auto, a criterion without a test does not block but is noted on the pull request as not shown. In manual a person confirms it.

2026-12-23: no new table, because 29.1 built item_criteria. The link comes from the plan of 21.29.
<!-- SECTION:NOTES:END -->
