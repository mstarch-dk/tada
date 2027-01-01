---
id: TASK-21.37
title: The review of an operator's own assistant, stored in tada
status: Done
assignee:
  - '@claude'
created_date: '2026-12-28T16:58:06Z'
updated_date: '2027-01-01T19:33:27Z'
field_updated_at:
  status: '2027-01-01T19:33:27.442Z'
  assignee: '2027-01-01T19:08:02.920Z'
  content: '2027-01-01T19:33:27.442Z'
labels: []
dependencies: []
references:
  - >-
    docs/adr/0037-the-independent-reviewer-is-an-agent-on-the-code-before-the-change.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/assistants.md
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 155000
workflow_history:
  - at: '2026-12-28T16:58:06Z'
    status: To Do
  - at: '2027-01-01T19:08:02Z'
    from: To Do
    status: In Progress
    checked: {ac: [1]}
  - at: '2027-01-01T19:33:27Z'
    from: In Progress
    status: Done
    checked: {ac: [2, 3, 4, 5]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner wants an operator to be able to have a change reviewed by hand, through MCP, with an assistant on their own subscription, such as Claude Code (2026-12-28, TASK-21.24). Today the assistant can read a change with tada mcp, and its opinion stays in the conversation. tada itself keeps to ADR-0004: it holds no login of a subscription and starts nothing. Open: whether such a review is only advice, or can count in place of the reviewer of the pipeline. The assistant works outside the sandbox, tada cannot check its model or its family, and the data level does not limit it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The owner has decided whether the review is advice or can count, and has accepted the changes to ADR-0037 and ADR-0038 that this needs
- [x] #2 An operator can hand in the findings of their assistant for exactly one tree of a change; a later tree does not have them
- [x] #3 The approver sees who handed it in, that an assistant wrote it, and that tada did not check its model
- [x] #4 Findings are cleaned of secrets and shown as text of strangers, as those of the reviewer
- [x] #5 An assistant can still approve, release and start nothing, and the threat model covers the new way in
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
The review is advice (owner, 2027-01-01). Building begins when the owner has accepted the ADR texts at the end.

1. Database: a table for handed-in reviews, with run, tree, person, name of the assistant, verdict-free summary, findings and time. Rows are only added. They go with the recorded data of the run (ADR-0027). The migration takes its number at the merge.
2. Rights: a new action HandInReview for the role operator, and on the list of what an assistant may (internal/auth/assistants.go). It may not start, approve, reject or release anything with it.
3. ChangeService.HandInReview: run, tree, summary and findings, each with file, line, severity and text, the same fields as those of the reviewer but without "blocks". Refused: a tree that is not the one that waits now, a change that somebody has decided, more or longer findings than the limits allow. Findings are cleaned of known forms of secrets and of invisible characters before they are stored. The same assistant may hand in again for the same tree; the newest is shown, the earlier ones stay in the record.
4. tada mcp: a tool hand_in_review, which the prompt for "Go through this change" offers after the person has seen the findings. On the command line: tada review --hand-in <file>.
5. Page of the run and tada review: a part of its own below the reviewer of tada, "Advice from the assistant of <person>", with the line "tada did not check which model wrote this or what it read", marked as text of strangers. Only for the tree that it saw.
6. It changes no decision of tada: not reviewer:missing, not the gates, not the risk tier, not the mode, not the scoreboard. It reaches no agent and not GitHub. A test reads the code of promotion and pipeline for this, as the one for findings does.
7. Audit log: who handed it in and with which assistant.
8. Tests: auth-test (TestAssistant), backlog-test or promotion-test for tree, decided change and limits, a planted secret, mcp_test, web-test for the page.
9. Threat model T32 (a misled assistant can now leave a wrong opinion where the approver reads it) and T12, docs/assistants.md, docs/guide/decide.md, commands.md, limits, schema.md, CHANGELOG.

ADR texts to accept:
- ADR-0037, Decision, new point 8: "The review of a person's own assistant is advice, and not this review. It is kept for the tree that it saw and shown to the approver with the name of the person. It blocks nothing, and a change that only an assistant has looked at counts as not reviewed: tada cannot check which model wrote it or what it read."
- ADR-0050, table of point 1, new row: "Hand in its review of a change that waits, as advice" | "Make it count as a review, or send it to an agent".
- ADR-0038: no change. Its table says that an assistant approves no change, and that stays true.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-29, the owner decided in TASK-21.24: the review in the general pipeline should be opt-in, applied through MCP and through the operator's own agent when desired, and not by Claude for every run. This widens the task: today the reviewer is a fixed part of the pipeline work (ADR-0037, ADR-0039, internal/promotion/required.go). Open for the owner: the new text of the ADRs, what replaces the reviewer where an existing test changes (ADR-0039, point 4, and ADR-0045), whether a pull request without an approval may go without a review, and whether a review that somebody asked for can block.

2027-01-01: the owner decided that the review is advice. That also settles, for this task, the open points of 2026-12-29: it replaces no reviewer where a test changes, lets no pull request go without a review that is due, and cannot block.

2027-01-01: the owner accepted the texts of ADR-0037 and ADR-0050 ("Accept, build it").

Differences from the plan: ADR-0038 did not need a change, ADR-0050 did. That nothing else reads the advice is shown by the rights in the database, and not by a test that reads code. Starting values: 20 reviews for a change, 30 findings each.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
An operator keeps what their own assistant found in a change that waits, with the tool hand_in_review or tada review --hand-in. The approver sees it on the page and in tada review as advice, with the person, the assistant and a line that tada did not check its model. It has a table that only api may read, so no gate, agent or pull request gets it, and a missing review stays missing. Evidence: make check passed on ecb553f8, with TestHandInReview, TestToStore, TestEachServiceIsRefused, TestAssistantMay and the page tests with hostile text. Not done: kind-e2e, and no look at the page in a browser.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-29T16:39:54Z by @claude

> Is the review of an operator's own assistant advice, or can it count? Recommended: advice. It stands on the page of the change with the name of the person and the assistant, blocks nothing, and does not count as a review that passed, because tada cannot check which model wrote it or what it read.

Answered 2027-01-01T17:48:14Z by @mstarch-dk

> Advice only, decided by the owner on 2027-01-01. It blocks nothing and does not count as a review that passed.
<!-- SECTION:QUESTIONS:END -->
