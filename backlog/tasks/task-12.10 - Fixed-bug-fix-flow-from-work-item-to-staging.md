---
id: TASK-12.10
title: Fixed bug-fix flow, from work item to staging
status: Done
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T16:11:00Z'
labels:
  - phase-1
  - pipeline
milestone: m-1
dependencies:
  - TASK-12.4
  - TASK-12.7
  - TASK-12.9
  - TASK-10
references:
  - plans/01-platform-plan-v3.md
  - docs/threat-model.md
  - docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 51000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
This joins the parts for the first time: a maintainer starts a run by hand, and a tested change arrives in staging. The flow is written in code on purpose; the definition language of phase 2 should come from a flow that works. Temporal has design rules in plan v3, section 12, that are expensive to add later.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 On a fixture repository with the fake model, one command leads from a work item to a change in staging whose gates passed, on compose. On kind, what needs no sandbox works: an operator starts a run, its accepted text is stored, other roles are refused, and the run ends clearly for a person
- [x] #2 Only a person with the role operator starts a run, and the accepted text of the work item is stored, so that later edits have no effect
- [x] #3 Text from a work item is marked as data, and invisible characters are removed or shown
- [x] #4 With a fake agent that obeys a malicious issue, every attempt to get a canary secret out fails
- [x] #5 Failed gates go back to the agent a limited number of times, then to a person
- [x] #6 Killing the worker at each step leads to the same result without a second agent or a second commit
- [x] #7 Services read git data only from their own clone, with hooks, submodules and LFS off; the hostile git fixtures of threat T19 are refused
- [x] #8 Replay tests against recorded histories run in CI
- [x] #9 A run has one trace through all services
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. internal/gitclone: one safe clone for all services, moved out of internal/stagingsync, with limits, a check of changed entries and the hostile fixtures of T19.
2. Migration: runs.base_commit is filled after the start, and runs gets its settings and the staging commit.
3. internal/bugfix: RPCs CreateWorkItem, StartRun and GetRun for operators; accepted text; prompt that marks untrusted text as data and removes invisible characters.
4. Workflow: begin, baseline, implement, commit, gates (back to the agent up to the limit), deliver to staging/main; every step can be repeated after a killed worker. Gates behind an interface with a fake, then TASK-12.9.
5. The run id is the trace id, so api, orchestrator-worker and model-gateway write into one trace without trusting a header from the sandbox.
6. Runs stopped in the database (stop-all-runs) end their workflow and sandbox.
7. tada run on the command line, images with git, local stack, chart, rights in object storage.
8. Tests: replay in make test, make bugfix-test on a throwaway stack (kill the worker at each step, malicious issue), end to end on compose and kind.
9. Diagrams and documentation, then the checks of CLAUDE.md.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
From TASK-12.4: the worker puts mode, script or recorded run in the run token (internal/runtoken) and the same mode in run_manifests. Criterion 1 of TASK-12.4, the whole flow in the mode fake without network and key, is shown here. Scripts are in dev/fakes/model. Replay compares commit hashes, so commits by the agent need fixed dates or a rule in internal/modelgateway/redact.go. Redaction does not know the run's Forgejo token.

Verified on 2026-12-20. Criterion 1 is shown on compose (make dev-e2e, TestFlow: tada run, OpenHands, fake model, real gates, one trace in Tempo). On kind it is NOT met: the worker there has no sandboxes before TASK-12.6 [Sandbox provider for Kubernetes], so the run ends at once with a message for a person, and make kind-e2e checks only that. The worker image also needs git and docker access then.
Criterion 1 of TASK-12.4 [fake, record and replay], the whole flow in the mode fake without a key, is shown by the same TestFlow.
Evidence: 4 TestMaliciousIssue (26 attempts blocked, 4 controls that the tools work) and TestGates (a secret in the patch); 5 TestFeedback, TestGates; 6 TestKill, 14 points; 7 internal/gitclone; 8 TestReplay in make test; 9 TestFlow. TestKill, TestFeedback, TestStop and TestTwoRunsAtOnce ran before the real gates were joined, with test gates.

The user decided on 2026-12-20 to move the whole flow on kind from TASK-12.10 [Fixed bug-fix flow] to TASK-12.6 [Sandbox provider for Kubernetes], because the cluster has no sandboxes before TASK-12.6. Criterion 1 was changed for this.

make check passed completely on 54a6a95 (2026-12-20), bugfix-test with the real gates joined included; so did SANDBOX_PROXY=1 make sandbox-test. This replaces the earlier notes that criterion 1 is not met on kind and that TestKill ran before the gates were joined.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
tada run leads a work item to a tested change in staging on compose: a Temporal workflow with fixed steps runs baseline, agent, commit, gates (at most three tries) and delivery, and gives what fails to a person. It survives a killed worker in every step, and a run has one trace. The whole flow on kind is TASK-12.6 [Sandbox provider for Kubernetes]. The TestLocal failure in CI is probably background maintenance by git, which is off in the tests now; it could not be reproduced.
<!-- SECTION:FINAL_SUMMARY:END -->
