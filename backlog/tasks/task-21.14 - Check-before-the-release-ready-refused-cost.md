---
id: TASK-21.14
title: 'Check before the release: ready, refused, cost'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:36Z'
updated_date: '2026-12-25T13:25:27Z'
field_updated_at:
  status: '2026-12-25T13:25:27.233Z'
  assignee: '2026-12-25T12:10:56.268Z'
  content: '2026-12-25T13:25:14.563Z'
labels:
  - phase-2
  - intake
milestone: m-2
dependencies:
  - TASK-29.6
references:
  - plans/01-platform-plan-v3.md
  - docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md
  - docs/threat-model.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - internal/backlog/release.go
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 67140
workflow_history:
  - at: '2026-12-22T07:39:37Z'
    status: To Do
  - at: '2026-12-25T12:10:56Z'
    from: To Do
    status: In Progress
  - at: '2026-12-25T13:25:14Z'
    checked: {ac: [1, 2, 3, 4]}
  - at: '2026-12-25T13:25:27Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A person releases items on a page (29.6), and alone judges whether a text is clear and what it will cost. Work of a refused type is only stopped by the gate on the changed files, after an agent was paid for it. This task adds what fixed rules can say before the release.

The rest of the intake of plan v3, section 3.1, exists or has its place, so there is no requirements-analyst here: 29.10 [Planner] splits, 31.7 [Agent proposes criteria] proposes criteria, 29.8 [Follow-ups] finds likely duplicates, and the release itself is the confirmation by a person.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The preview of a release names what is missing: a description, a type, and criteria for a small feature; without these the item cannot be released
- [x] #2 Work of a refused type of ADR-0006 is recognised by fixed rules before an agent costs money, and shown with its fixed message; a person can say that the rule is wrong
- [x] #3 The preview shows an estimate of the cost for all chosen items, from earlier runs of that type and model, against the limits; without data it says so
- [x] #4 Likely duplicates, which drafts show already, are also in the preview
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
**Proposed on 2026-12-25. The owner decides on Q1 and Q2 before step 3 is built.**

### What the code does today

- `PreviewRelease` and `release` (internal/backlog/release.go) refuse an item without a description, for a person, in the wrong state, with children, or from a plan without criteria (`unfinished`). Only `bug_fix` can be released.
- `foresee` asks a question when a text names a protected path (R6) or a registry that the mirror does not have. The other refused types are only seen by the gate `changed_files`, after an agent was paid.
- `ListSimilarItems` finds likely duplicates of any item, but `Get` calls it only for drafts.
- `model_calls` has the cost, and `runs.settings` the models of each role. A run does not know its type of work, because the release type of an item is cleared when the release ends.

### Steps

1. **Ready (criterion 1),** in a new file ready.go: one list of what is missing. A description; a type, proposed from the type of the item (bug: `bug_fix`; feature, enhancement: `small_feature`) and otherwise chosen by the person; criteria for `small_feature`. The preview shows it for each item, and `release` checks the same rule again. The rule for each type is a table with all types of ADR-0006, so 21.23 [General pipeline] only adds types to `ReleaseTypes`.
2. **Likely duplicates (criterion 4):** the preview calls `similar` for every item that it shows.
3. **Refused work (criterion 2),** in a new file refused.go, with the fixed messages of ADR-0006 for a request, without the sentence with the files. The messages move to one place that the gate uses too.
   - R1, R2, R4, R5: a phrase of a verb and the thing ("add a migration", "change the login"), or a path that `definitions/refused-files` lists for this repository. R3: a phrase such as "in both repositories". R7: an item of the type `docs` or `spike`. R6 stays the question that `foresee` asks.
   - A start by hand (`tada start`) checks the same.
   - "The rule is wrong" is stored with the rule, the person, the reason, the time and the hash of the text. It ends when the text changes. It is in the history of the item and in the audit log.
4. **Cost (criterion 3),** in a new file estimate.go: for each item, the median and the highest cost of the last 20 paid runs that ended, with the same type of work and the same model of the implementer; first of this repository, otherwise of all, and the preview says which. The sum for the chosen items stands against the limit of a run and what is left of the day. With fewer than 3 runs it says that there is no data, and shows only the most that the limits allow. Runs with the modes fake and replay do not count.
5. **Migration:** `runs.work_type`, filled for the runs that exist from their pipeline, and a table for the statements of step 3. The number is taken when the draft pull request is opened (00040 and 00041 are in use by 132 and 134).
6. **Show it** on the page of the release (web/src/release.tsx) and in `preview_release` of `tada mcp`. There is no command for a release, and none is added.
7. **Tests:** tables for the rules, with the tasks of docs/research/baseline-tasks and evals/stockroom as texts that must pass; database tests for each criterion; page tests.
8. **Documentation:** docs/guide/backlog.md, docs/assistants.md, docs/user-stories.md (story 5), ADR-0006 and ADR-0038 (dated notes), docs/architecture/pipeline.md and schema.md, docs/limits, internal/backlog/README.md.

### Trial of the rules, 2026-12-25

| Texts | Narrow rule: a verb with the thing | Wide rule: the word alone |
| --- | --- | --- |
| 21 tasks that tada can do (baseline, stockroom) | stops 1 | stops 1 |
| 160 tasks of this backlog | stops 7, most of them wrongly | stops 96 |

The narrow rule also misses real cases, for example 12.2 [Core database schema]. The gate on the changed files still finds those, after the agent was paid.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: made smaller, because TASK-29 built the drafts, the duplicates, the split and the release by a person. The analyst agent and the state draft for each new item are dropped.

2026-12-25: built in PR 136. Migration 00042 adds runs.work_type and work_items.rule_wrong. The messages of ADR-0006 moved from internal/gates to definitions/refused-files. A command, tada item rule-wrong, was added for servers without pages, where a start by hand would otherwise be stuck. For 21.23 [General pipeline]: add the types to ReleaseTypes and to the check of release_type, and give a start by hand its type of work in bugfix.start, which says bug_fix today.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The preview of a release names what is missing, holds back work of a refused type until the operator says that the rule is wrong, estimates the cost against the limits, and shows likely duplicates. Tests: TestReleaseNamesWhatIsMissing, TestRefusedWorkIsNotReleased, TestReleasedRefusedWork, TestRuleWrong, TestCostOfRelease, TestReleaseShowsDuplicates, and web/src/release.test.tsx. The rules miss work that is described in other words; the gate on the changed files finds that.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-25T12:12:06Z by @claude

> Q1: When a rule recognises refused work in a text, does it block the release until a person says that the rule is wrong, or does it only warn?

Answered 2026-12-25T12:18:16Z by @claude

> Decided by the owner on 2026-12-25: it blocks the release until a person says that the rule is wrong.

### Q2

Asked 2026-12-25T12:12:07Z by @claude

> Q2: Who may say that a rule is wrong: the operator who releases, or only somebody with the role approver?

Answered 2026-12-25T12:18:16Z by @claude

> Decided by the owner on 2026-12-25: the operator who releases, with a reason. It stays in the history of the item and ends when the text changes. It is no exception from ADR-0006: the gate on the changed files stays as it is.
<!-- SECTION:QUESTIONS:END -->
