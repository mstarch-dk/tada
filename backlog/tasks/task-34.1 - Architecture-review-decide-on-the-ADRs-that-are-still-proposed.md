---
id: TASK-34.1
title: 'Architecture review: decide on the ADRs that are still proposed'
status: Done
assignee: []
created_date: '2026-12-23T19:49:50Z'
updated_date: '2026-12-28T16:44:24Z'
field_updated_at:
  content: '2026-12-28T16:44:24.339Z'
  status: '2026-12-28T16:44:24.339Z'
labels:
  - architecture
  - adr
dependencies: []
references:
  - docs/adr/0022-environment-snapshots-are-images-with-one-unopened-archive.md
  - docs/adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md
  - docs/adr/0029-delete-the-branches-of-deleted-runs-while-no-run-can-write.md
  - docs/adr/0030-a-small-definition-language.md
  - >-
    docs/adr/0031-eval-cases-live-in-a-private-repository-that-tada-cannot-read.md
  - >-
    docs/adr/0032-a-new-workflow-runs-pipelines-and-its-history-keeps-the-definition.md
  - docs/adr/0033-a-step-gets-its-inputs-when-it-begins.md
  - docs/adr/0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md
  - docs/adr/0035-api-serves-the-pages-and-keeps-the-session-in-a-cookie.md
  - >-
    docs/adr/0037-the-independent-reviewer-is-an-agent-on-the-code-before-the-change.md
  - >-
    docs/adr/0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md
  - docs/adr/0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md
  - >-
    docs/adr/0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md
  - docs/adr/0046-what-a-person-can-approve.md
parent_task_id: TASK-34
priority: medium
type: task
ordinal: 108000
workflow_history:
  - at: '2026-12-23T19:49:51Z'
    status: To Do
  - at: '2026-12-28T10:52:47Z'
    checked: {ac: [1, 2, 3]}
  - at: '2026-12-28T16:43:21Z'
    checked: {ac: [4]}
  - at: '2026-12-28T16:44:24Z'
    from: To Do
    status: Done
    checked: {ac: [5]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Thirteen ADRs still have the status Proposed, although work that follows them is merged. The owner decides on each one: accept, change or reject. The assistant prepares a short summary for each: what it decides, what the owner accepts with it, the evidence, and what is still open. Only the owner decides; nobody sets a status to Accepted without that decision.

**First, because the owner asked about them on 2026-12-23 and then moved the decision here:**

- **ADR-0029, delete the branches of deleted runs (TASK-18 [Delete run branches]).** The assistant recommends accepting it. The owner asked why Forgejo has protections when tada takes them away. Findings from the code: the rule for all branches is lifted only when the branch of a deleted run waits for deletion, and only while no user whom the rule restrains can write. It protects against agents, not against orchestrator-worker, which has an administrator token anyway. To weigh: the few seconds without the rule, against the alternatives in the ADR, above all one staging repository per run. A repository with active runs all day never gets its branches deleted, which matters for TASK-30 [Unattended work].
- **ADR-0031, eval cases in a private repository (TASK-21.1 [Eval harness]).** The assistant recommends accepting it. The ADR names merging it as the owner's decision, and it was merged with pull request 76, so the status may only be a leftover. Not checked: that the GitHub App of tada has no access to tada-evals. That needs the owner's login.

**Also still Proposed, and not yet reviewed for this task:** 0022 [Snapshots as images], 0023 [Seven gates, three tries], 0026 [Limits of runs], 0028 [Job that publishes snapshots], 0030 [Definition language], 0032 [Pipeline workflow], 0033 [Inputs of a step], 0034 [Gates in code and CEL], 0035 [Pages and session cookie], 0037 [Independent reviewer] and 0041 [Typed artifacts and budgets].

Decide on 0026 after TASK-33.1 [No model call paid twice], which may change its values.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The owner has a short summary of each of the thirteen ADRs, with a recommendation and what is still open
- [x] #2 The owner has decided on each one, and its status and the index of the ADRs say so
- [x] #3 For ADR-0029, the decision says whether the short window without the rule is accepted or an alternative is wanted
- [x] #4 It is checked that the GitHub App of tada has no access to tada-evals
- [x] #5 Changes that follow from a decision are tasks of their own
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-28: the list above is out of date. Also Proposed: 0042, 0043, 0044, 0045, 0046 and 0048. After the merges of the clean-up (its own sub-task), 14 remain besides 0048: 0022, 0026, 0029, 0030, 0031, 0032, 0033, 0034, 0035, 0037, 0043, 0044, 0045 and 0046. The owner wants to decide on them one by one, with a summary in the pull request.

2026-12-28: the summaries of these 14 are in pull request 193, with a recommendation for each. The references of this task name them.

2026-12-28: the owner accepted all 14: 0022, 0026, 0029, 0030, 0031, 0032, 0033, 0034, 0035, 0037, 0043, 0044, 0045 and 0046. For 0029 this includes the short window without the branch rule. The statuses are in pull request 193. 0048 stays Proposed until OpenScale has answered. Open: criterion 4, that the GitHub App of tada has no access to tada-evals. Only the owner can see that on GitHub.

2026-12-28: the owner looked at the installation of the GitHub App on GitHub: it has only selected repositories, and tada-evals was not among them. They then added it by mistake and removed it again the same day, and confirmed that it is off the list. Whether anything used the access in between was not examined.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The owner accepted the 14 ADRs that were still proposed after the clean-up of TASK-34.2: 0022, 0026, 0029 to 0035, 0037, and 0043 to 0046. For 0029 this includes the short window without the branch rule. 0048 (OpenScale) stays Proposed until OpenScale has answered.

The statuses came with pull request 193. The owner saw on GitHub that the GitHub App has no access to tada-evals. No change is left without a task: the step pr_followup of ADR-0030 is TASK-21.19, the longer list of protected paths came with pull request 195, and the tool pull_package was dropped.
<!-- SECTION:FINAL_SUMMARY:END -->
