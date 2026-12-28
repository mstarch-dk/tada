---
id: TASK-21.13
title: Risk tiers
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:36Z'
updated_date: '2026-12-28T13:16:14Z'
field_updated_at:
  status: '2026-12-28T13:13:33.122Z'
  assignee: '2026-12-28T13:13:33.122Z'
  content: '2026-12-28T13:16:14.496Z'
labels:
  - phase-2
  - gates
milestone: m-2
dependencies:
  - TASK-21.3
references:
  - plans/01-platform-plan-v3.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
parent_task_id: TASK-21
priority: low
type: feature
ordinal: 67130
workflow_history:
  - at: '2026-12-22T07:39:36Z'
    status: To Do
  - at: '2026-12-28T13:13:33Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Not every change needs the same attention. Plan v3 section 6.2 gives each change a tier from path and diff rules. ADR-0039 uses it to ask for more reviewers. ADR-0040 decides that a person always merges on GitHub, so no tier skips that; in auto there is no approval in tada that a tier could require.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each change gets a tier, docs/test-only, low, medium or high, from rules in a definition
- [ ] #2 The tier and the rule that set it are shown to the approver and on the pull request
- [ ] #3 A tier can require another reviewer and never takes a check away
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
One pull request, one commit for each part.

A. Rules in the definition of a pipeline: an optional field `tiers` in `bugfix` and `work`, and no new kind of definition. A rule has a name, a tier, and either a CEL expression over what tada measured (`change`) or a list of paths. `another_review` names the tiers that a second reviewer must look at. The validator refuses a rule that cannot work, and `another_review` in a pipeline without a reviewer.
B. internal/gates works out the tier after the gates, for exactly the tree that it judged, from the changed files and the typed results. The highest tier that matches wins. No match, a rule that cannot be evaluated, a missing measurement or no rules: high. No text or plan of an agent, and not the type of the item, is an input.
C. Another reviewer is a second, independent look by the reviewer agent in a new sandbox, after the first one passed. It never is a person, so mode auto gets no new stop. A finding that blocks is a failed try. The cautious answer of the two counts. Without a usable second review the change is not finished: a draft in auto and plan, an approval with a reason in manual. The limits per run stay.
D. The tier is stored with the change (runs.tier, migration 00057) and shown first on the page, in tada review and on the pull request, with the rule. Never takes a check away: the tier is no input of the selection of gates or of the fixed minimum. Tests with hostile definitions show it.
E. Docs, diagrams, threat model. ADR-0039 gets a proposal for the owner and no change before the yes. Runs and histories from before have no tier and go on as they are.

Tests: unit tests of the rules, of the validator, of the workflow with one and two reviews and of the promotion; whole runs with the fake model; web and command line; replay of the recorded histories. Then make check once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: no longer needed before 21.23. The criterion that no tier skips the approval of a person is dropped, because the mode decides about that.
<!-- SECTION:NOTES:END -->
