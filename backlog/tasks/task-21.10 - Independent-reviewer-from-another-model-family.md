---
id: TASK-21.10
title: Independent reviewer from another model family
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:34Z'
updated_date: '2026-12-23T20:38:57Z'
field_updated_at:
  status: '2026-12-23T20:38:57.957Z'
  assignee: '2026-12-22T13:29:43.424Z'
  content: '2026-12-23T20:38:57.957Z'
labels:
  - phase-2
  - gates
  - spend
milestone: m-2
dependencies:
  - TASK-21.1
  - TASK-21.6
references:
  - docs/research/success-criteria.md
  - docs/threat-model.md
  - docs/adr/0017-approve-mistral-for-public-and-private-code.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67100
workflow_history:
  - at: '2026-12-22T07:39:34Z'
    status: To Do
  - at: '2026-12-22T13:29:43Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T15:42:25Z'
    checked: {ac: [1, 2, 3, 4, 6]}
  - at: '2026-12-23T20:38:57Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The baseline shows what is missing: a check that finds faults which tests miss. In the baseline, Claude Code did that by hand outside the process. This is the reviewer that does it inside tada, and criterion 1 is its target: at least 4 of 5 wrong patches stopped, at most 2 of 8 right ones. The reviewer reads a diff that can address it (lethal trifecta table), so it cannot push or approve, and its findings are advice to a gate. It is built as a step that the eval harness can run on its own, so that it is measured before the pipeline of 21.23 [Bug-fix pipeline v2] uses it. Recording it costs money; replays do not.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A reviewer step gets the diff and the deterministic findings of the gates first, and returns review-findings with severity, file, line and whether it blocks
- [x] #2 The validator refuses a reviewer of the same model family as the implementer
- [x] #3 The reviewer runs without internet and on the version of the code before the fix
- [x] #4 Text of findings is shown safely to a person, and never goes to GitHub without the approval
- [x] #5 The recording is replayable, so make test runs the reviewer on the fixture suite without cost
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Agent definition reviewer (role reviewer, claude-sonnet-5-5, OpenHands) and its prompt. It gets work-item, gate-results and diff as marked data, gate results first.
2. internal/agentrun: an attempt can leave a file (Output) instead of a patch. What the reviewer changes in its sandbox is thrown away. No repository address, so no Forgejo and no credential for git.
3. internal/review: checkout of the version before the change with the patch as a file next to it, task text, reading and checking of the findings as artifact review-findings, and a text for people that shows hidden and control characters.
4. internal/evals: a reviewer from a definition. The gates run once for each case and hand their results over as gate-results; the review step reads only its declared inputs. A patch is stopped when a finding blocks. A gate report of an earlier evaluation can be used again, because the tests of market-radar are heavy. A case can name the model that wrote its patch, and the report counts those of the reviewer's family.
5. Recordings: make eval ARGS='run -save-recording' writes gate results, hash of the task and output for each repeat of a public suite, and refuses a private one. make test replays the committed one through the same code. The modes record and replay of model-gateway stay for the whole agent.
6. Tests: the validator with the shipped reviewer, no service but model-gateway, no path from findings to GitHub, dev-e2e with the fake model.
7. ADR, threat model, diagrams, READMEs, rules in dev/affected.
Not here: paid model calls (criterion 5 waits for the yes of the owner), the pipeline (TASK-21.23), the comparison (TASK-21.2).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built: agent and prompt reviewer, internal/review, internal/untrusted, Attempt.Output in internal/agentrun (migration 00019, because agent_runs refused a finished agent without a patch), the reviewer agent:reviewer of tada eval, and a recording of the public suite that make test replays. ADR-0037.

Seen on the local stack with scripts (mode fake, no cost): 7 cases, k = 3, wrong 3 of 3, right 1 of 3, minor 1 of 1, 2 split, 1 without an answer, as the scripts say. That run also found two faults that stand-ins did not: the database rule about the patch, and sandboxes that stayed after a failed repeat. Both are fixed.

make check passed on ad84ccd: migrations-test, artifacts-test, dev-e2e, bugfix-test; agentrun-test on ca557b1, and with gVisor on 07b62b7. After the last merge of main only the unit tests ran: the owner asked to stop dev-e2e and open the pull request. kind-e2e was skipped. Criterion 5 is open: it needs the owner's yes for the costs, a key for Anthropic, and the data level standard for eval:market-radar.

2026-12-23: Criterion 5, the result on the replay set against criterion 1, is dropped: the number of wrong patches found no longer judges tada. The reviewer has not run with a real model yet; 21.28 [Comparison] records its first real use, with findings and cost. All other criteria are met.
<!-- SECTION:NOTES:END -->

## Comments

<!-- COMMENTS:BEGIN -->
created: 2026-12-22T21:08:18Z

---

2026-12-22, ADR-0039 and ADR-0040: the reviewer later also gets the criteria and the plan (21.23), and its findings go on the pull request as cleaned plain text (30.3). Nothing changes for the criteria here.

---
<!-- COMMENTS:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Closed on 2026-12-23 by decision of the owner. Criterion 5, the result on the replay set against criterion 1, is dropped: the number of wrong patches found no longer judges tada. The reviewer has not run with a real model yet; 21.28 [Comparison] records its first real use, with findings and cost. All other criteria are met.
<!-- SECTION:FINAL_SUMMARY:END -->
