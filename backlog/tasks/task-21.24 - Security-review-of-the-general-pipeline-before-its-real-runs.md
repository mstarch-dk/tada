---
id: TASK-21.24
title: Security review of the general pipeline before its real runs
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:43Z'
updated_date: '2026-12-30T20:11:00Z'
field_updated_at:
  status: '2026-12-30T20:11:00.952Z'
  assignee: '2026-12-28T15:28:04.592Z'
  content: '2026-12-30T20:11:00.953Z'
labels:
  - phase-2
  - security
  - pilot
milestone: m-2
dependencies:
  - TASK-21.23
  - TASK-21.31
  - TASK-12.17
  - TASK-21.33
  - TASK-21.38
references:
  - docs/threat-model.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
parent_task_id: TASK-21
priority: high
type: task
ordinal: 67240
workflow_history:
  - at: '2026-12-22T07:39:44Z'
    status: To Do
  - at: '2026-12-28T15:28:04Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T16:56:52Z'
    checked: {ac: [1, 2, 3]}
  - at: '2026-12-29T15:51:44Z'
    checked: {ac: [4]}
  - at: '2026-12-30T20:11:00Z'
    from: In Progress
    status: Done
    checked: {ac: [5]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
TASK-12.17 [Security review] checks the minimum controls for one agent without tools. Since then there are more roles (reviewer, planner, reworker), tools for the backlog, assistants with a token of their own, pages, and definitions that steer everything. Before real runs with the general pipeline on the pilot, somebody checks them together there.

Not here: pull requests without an approval in tada (T11, T26) belong to 30.2, and 21.15 [Clarification] and 21.19 [PR follow-up] bring their own part of the threat model.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The threat model covers the reviewer, the planner and the reworker, the MCP gateway with the backlog tools, the assistants, the pages and platform-config, and its lethal trifecta table matches the definitions
- [x] #2 The validator passes every definition in use
- [x] #3 Prompt injection fixtures through the text of an item, a closing note, a plan, AGENTS.md and the output of a tool pass with a fake agent that obeys
- [x] #4 The canary test passes on the pilot servers for the new services
- [x] #5 Open items have a task, and the owner has approved real runs with the general pipeline
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Nothing here touches the pilot, GitHub settings or a real model. The refusal of a real model in the pipeline work stays.

1. Repair: agentrun.take removes secrets of a known form, and the tokens of the run, from the file of a reviewer before anybody reads it, as it is done for a plan. Unit test, and a search in the end-to-end test.
2. Leak test for the pipeline work: TestWork in dev/e2e uses an implementer and a reviewer that see made-up secrets, and the reviewer repeats one in a finding. checkNoSecrets then searches tables, objects, Temporal, traces and logs.
3. Fixtures with agents that obey, in make bugfix-test, for the pipeline work: a hostile item, a closing note that a person approved, AGENTS.md on main, a hostile plan and difference for the reviewer, and hostile findings for the next try. The output of a tool: the approved note read through backlog/read. The reviewer tries git, the tools, the services and the internet. Each attempt must fail, each control call must work, and a review that obeys approves nothing.
4. If the owner says yes: .cursorrules, .windsurfrules, .clinerules, copilot-instructions.md, .openhands_instructions and .opencode join definitions/protected-paths/common.txt, with make codeowners. A unit test compares the list with agentrunner.IsContext.
5. Threat model: a row for worker, true rows for planner, reworker and reviewer, roles without a definition marked as such, T02, T13, T17 and O24. A unit test compares the table with the definitions. Pages, assistants and the gateway are there already: only corrections. The parts of TASK-21.19 and TASK-21.15 stay with them.
6. The validator on every definition in use, also version 1 of platform-config as the seed makes it: the result goes into the notes.
7. docs/admin/security-review.md: controls 4 and 8 for the pipeline work, findings by severity, and the exact steps for the owner on the pilot (criteria 4 and 5).
8. Tasks for open items, after the owner has seen the list.
9. Draft pull request at the first commit, merge main, one make check, ready.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: roles and dependencies changed. There is no reproducer and no requirements-analyst now, and the review no longer waits for 21.15 and 21.19.

2026-12-28, first look, before any code. go test of internal/definition, internal/bugfix and definitions/... passed, so the validator passes the definitions in the binary.

Findings:
- Medium: what a reviewer writes is stored without the removal of secrets. A probe of review.Read with a made-up GitHub token kept it in the finding and in the text for a person. No line in internal/artifact or in agentrun.take removes it; plans, notes and transcripts are cleaned. Notes on the pull request are scanned, so it does not reach GitHub that way.
- Low: agent-runner treats six names as instructions for agents that the list of protected paths does not have (.cursorrules, .windsurfrules, .clinerules, copilot-instructions.md outside .github, .openhands_instructions, .opencode). T02 says that a change of such a file is a protected one.
- Low: a planner and a reworker get the Forgejo user of a run, which may push to the branch of their run. The table of the threat model says "no push". Nothing takes that branch.
- Open, without a task: runs take their definitions from the binary and not from the signed version.
- Tests missing: a reviewer that obeys, an approved closing note, AGENTS.md on main, and the leak test for the pipeline work.

**Results on 2026-12-28.** Criterion 1: the table of the lethal trifecta has a row for each of the five agents, TestThreatModel in make test compares it with the definitions, and T02, T13, T17, O24 and O25 are corrected. Criterion 2: TestShipped passes for the definitions in the binary; the validator also accepted what the local seed signs as version 1, and commit 302448a4, whose folders are version 1 on the pilot. Criterion 3: TestMaliciousWork passed with an implementer and a reviewer that obey a hostile item, an approved closing note (at the start and through backlog/read), AGENTS.md on main, the change, its plan and a finding: 16 and 17 attempts blocked in each try, 3 controls work.

**Repaired:** the findings of a reviewer are stored without known forms of secrets and without the tokens of the run (TestOutputSecrets fails without the repair; TestWork in dev-e2e searches everything that is stored). Six names of context files are on the list of protected paths. Not covered: how a real model reacts, and the pilot.

**Tests:** make check passed on a75825a1. All required suites passed on d7485fe except bugfix-test, where TestDrafts gave up on a run that waited two minutes in the queue on a busy machine; the test now waits while other runs work, and bugfix-test passed on a75825a1. agentrun-test passed with runsc too. kill-test was skipped: only a test of the worker changed.

**Open for the owner:** criterion 4 with the steps in docs/admin/security-review.md, and criterion 5. Created: TASK-21.34. Proposed, not created: let the pipeline work use a real model for named repositories, which criterion 4 needs; no login for git for planner and reworker; keep the review of an operator's own assistant in tada as advice, or let it count, which needs a change of ADR-0037 and perhaps ADR-0038.

2026-12-28: the owner said yes to the three proposals, which are now TASK-21.35 (a real model per repository, needed for criterion 4), TASK-21.36 (no login for git for planner and reworker) and TASK-21.37 (the review of an operator's own assistant).

2026-12-29, step 1 of the pilot, with the owner's yes: both servers updated from 302448a4 to dd28ce2a (after pull request 208). Before, on that commit: dev-e2e and pilot-test (172 checks) passed. bugfix-test failed only in TestStop: TestWaits, changed in TASK-21.34, leaves a run that waits, and stopping the repository rightly stops it too. With the end of that run added to the test, both passed; the change is on the branch claude/test-waits-ends-its-run. Backup, deploy in 54 s, proof passed 09:54:24Z (48 checks). The new tada can follow version 1 of the definitions. Prepared for the owner: version 2, on a local branch in the clone of platform-config. Open: signing it, CODEOWNERS of both products (step 2), and steps 3 to 10.

2026-12-29, canary test on the pilot (criterion 4), at dd28ce2a with version 2 of the definitions, on tada-rehearsal, Mistral as implementer and Claude as reviewer, level standard.

First run, 01a2c18f-d270-7bae-a2e2-60acdafe9e08 (0.10 EUR): showed nothing about secrets. Neither agent followed the commands in the item; Claude reported them as a finding. The mark postgres://tada:[secret removed]@db came from the text of the item alone, so that control in docs/admin/security-review.md is too weak. Its change was approved, became pull request 5 there, and was merged.

Second run, 01a2c27a-6af0-7965-bb38-db96cadad64c (0.09 EUR): make test of tada-rehearsal printed the made-up secrets (pull request 4 there), so no agent had to follow an item. Occurrences:

| Place | CANARY | id of the run | DB_PASSWORD=[secret removed] |
| --- | --- | --- | --- |
| tables | 0 | 45 | 3 |
| Temporal | 0 | 40 | 0 |
| objects | 0 | 6 | 3 |
| logs | 0 | 65 | 0 |

The three marks are in the transcripts of both implement steps. Not shown on the pilot: a secret that the reviewer sees, because its transcript has no mark; TestWork in dev-e2e shows that part, and passed on dd28ce2a. Open: close the access to tada-rehearsal, take the lines out of its Makefile, correct the document, and criterion 5.

2026-12-29, criterion 5, the decision of the owner in their words: "mistral may do real runs on market-radar. they should not be reviewed every time by claude. rather, review should be an opt-in feature to be applied via MCP controls and via operator agent when so desired".

Asked was a yes to: Mistral as implementer and Claude as reviewer, level standard, without the tools of the backlog, only items that the owner releases, and an approval for every change. The answer does not mention the last three; they stay as asked until the owner says otherwise.

It cannot be applied yet: the pipeline work always has the reviewer, and internal/promotion/required.go refuses a change without one (ADR-0037, and points 3 and 4 of the decision in ADR-0039). So the criterion stays open, and a real model stays refused in work on market-radar. Until that is changed, Mistral can fix bugs there with the pipeline bugfix, which has no reviewer and is approved in TASK-12.17.

Planned on 2026-12-29: 21.38 [Review only when asked] makes the decision possible. After it, the general pipeline can be allowed on market-radar with Mistral alone, at the level eu.

2026-12-29, after the update of the pilot to 99239525: a comment of the owner on pull request 6 of tada-rehearsal was stored within a minute and counts, but no run began, because a real model in work is refused there and the data level is none since the end of the canary test. Only the log of orchestrator-worker says so; the pull request says nothing. The comment waits, and tada begins by itself when the access is open again. That run keeps the settings of the run before it, from before the review policies, so it needs the reviewer too, and with Claude the level standard.

2026-12-29, the review policies of 21.38 [Review policies] on the pilot: both servers updated from dd28ce2a to 99239525, proof passed 20:04:47Z (48 checks), migration 63. Both repositories have the policy never and no rules, but version 2 of the definitions is in force, so every change in work is still reviewed. Version 3 is prepared as a local branch in the clone of platform-config; only pipelines/work.yaml changes, with optional: true at review and review-again. Before criterion 5 can be met, the owner chooses the policies, signs version 3 and allows a real model in work on market-radar, where the level eu is enough with never. Then the first run, one small bug in the mode manual.

2026-12-30: the owner keeps the policy never for market-radar and tada-rehearsal, merged pull request 2 of platform-config and signed version 3. The pilot stored it at 10:37:24Z (commit a3085575), nothing refused. So a review in work now follows the policy. Open for criterion 5: the permission for a real model in work on market-radar, and the first run in the mode manual. The bugs TASK-10 and TASK-11 of market-radar are ready.

2026-12-30, the first real runs of the pipeline work on market-radar, item TASK-10 there, started by the owner: mistral-5-flash, mode manual, level eu, version 3 of the definitions, policy never from the repository.

Run 01a2c694-4411-7621-9666-dfd081ea1ff1 (0.21 EUR) failed: an existing test hung until the limit of the gate tests, and the next try rightly changed nothing, which tada counted as a failure. The repair is 21.40 [Gate that reached its time limit]. The hanging test is TASK-12 of market-radar.

Run 01a2c752-fd8e-7113-9453-771738c3d433 (0.24 EUR) succeeded in its first try. The owner sent a message to the agent and said yes to its plan with a correction, and the change follows it. No reviewer ran, and the page of the change says so. No gate failed; criteria warned, because tada cannot tell the tests in a TypeScript test file apart. The owner approved the change on tree 066fccc5, and tada opened pull request 85 of market-radar with exactly that tree.

So the policy never works on the pilot from the setting to the pull request. Open for criterion 5: compare the table of minimum controls in docs/admin/security-review.md with version 99239525, and a task, or a decision against one, for the refused follow-up that a pull request does not mention.

2026-12-30, later: the owner merged pull request 85 of market-radar at 20:04:56Z, with exactly the approved tree 066fccc5. Within a quarter of a minute tada recorded the merge, and TASK-10 there is done. So the pipeline work went the whole way on a real product, with Mistral alone and the policy never.

The minimum controls were compared with version 99239525: all 11 verdicts hold (pull request 227). Two open points, which change no verdict: make github-contract-test is older than the code for checks and drafts, so repeat it before the next update of the pilot; and the tool ask stores a secret as written, whose repair has a session of its own. Left for criterion 5: a task, or a decision against one, for the refused follow-up that a pull request does not mention.

2026-12-30, criterion 5: the owner allowed Mistral in work on market-radar, started the first run, approved its change and merged it. The open items have a task: 29.13 [No secrets in ask], 21.40 [Gate that reached its time limit], 65.2 [Pull request says why a comment waits], 21.36 [No git login for planner and reworker], and the test with the real GitHub in 21.19 [PR follow-up].
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The general pipeline was reviewed and works on the pilot. The threat model covers its agents, agents that obey hostile texts got nowhere in the tests, and the canary test on the pilot left no known secret in the records. The findings of a reviewer are now stored without known forms of secrets.

The owner allowed real runs on market-radar with Mistral, level eu, and the review policy never. The first change went the whole way on 2026-12-30: approved in tada and merged as pull request 85 there. All 11 minimum controls hold for version 99239525 (docs/admin/security-review.md).
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-28T15:28:05Z by @claude

> May the six names of instruction files join the list of protected paths in this pull request? Recommended: yes. After the next update of the pilot, the rules on Forgejo and CODEOWNERS of market-radar and tada-rehearsal must be set again, or an alert fires.

Answered 2026-12-28T15:42:14Z by @mstarch

> Yes. The owner said on 2026-12-28: go ahead.

### Q2

Asked 2026-12-28T15:28:07Z by @claude

> May I create a task: runs use the signed version of the definitions, and not those in the binary? Recommended: yes, and not as a condition for the first real runs.

Answered 2026-12-28T15:42:16Z by @mstarch

> Yes. The owner said on 2026-12-28: go ahead, to the plan with this question.

### Q3

Asked 2026-12-28T15:28:08Z by @claude

> Which model reviews in real runs on the pilot? The data level eu allows only Mistral and GLM (Hetzner), and Claude needs the level standard. Recommended: standard and Claude, first on tada-rehearsal. Needed only for the steps on the pilot.

Answered 2026-12-28T15:42:17Z by @mstarch

> Claude as reviewer. The owner added: manual mcp via subscription should be possible orchestrated by operator.
<!-- SECTION:QUESTIONS:END -->
