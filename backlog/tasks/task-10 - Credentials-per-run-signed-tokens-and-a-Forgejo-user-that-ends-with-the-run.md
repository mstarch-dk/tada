---
id: TASK-10
title: 'Credentials per run: signed tokens and a Forgejo user that ends with the run'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-19T20:11:00Z'
updated_date: '2026-12-22T12:45:08Z'
field_updated_at:
  content: '2026-12-22T12:45:08.112Z'
  status: '2026-12-22T12:45:08.112Z'
labels:
  - phase-1
  - security
milestone: m-1
dependencies:
  - TASK-12.2
references:
  - docs/adr/0019-dex-for-people-and-own-credentials-for-each-run.md
  - docs/adr/0016-protected-paths-and-dogfooding-rules.md
  - docs/adr/0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md
priority: high
type: feature
ordinal: 39000
workflow_history:
  - at: '2026-12-22T12:19:58Z'
    checked: {ac: [1]}
  - at: '2026-12-22T12:45:08Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The seeded agent has one long-lived token and one user for all runs, so a run could reach the branch of another. Forgejo 15 tokens have no expiry, which is why ADR-0019 gives each run its own user and blocks it at the end. Needed before the first run on a real repository (minimum controls of the threat model). Threat T14, open item O6.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 With the credentials of run A, these are refused: a push to the branch of run B and to staging/main, another repository, and an artifact of B
- [x] #2 A signed token is refused by another service, after its expiry, and at most 10 seconds after the run ended
- [x] #3 After a normal end, a failure and a killed worker, the Forgejo user of the run is blocked within 5 minutes, and its token is refused for the API and git
- [x] #4 Blocking also ends a push that is under way, or it is recorded that it does not
- [x] #5 No administrator password is stored in tada, and the administrator token cannot be found in a sandbox
- [x] #6 The signing key can be changed while runs are active
- [x] #7 100 users are created and blocked in a row without errors, and blocked users are deleted when the data of their run is
- [x] #8 A run that waited for a person gets new credentials when it goes on
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. internal/runcreds: Issue, Renew, End and Sweep. Issue makes the branch run/<run id> from the run's base commit, a new Forgejo user run-<run id>-<n> with access to one repository, the branch rule that names this user and the protected paths, and a signed token for the step. A second Issue, after a wait for a person, first ends the earlier user.
2. Ending takes the access to the repository away first and then blocks the user. Tried on 15.0.14: blocking alone does not end a push that is under way, taking the access away does.
3. Sweep runs in orchestrator-worker at the start and every 30 seconds: ends users without a running run, deletes users whose run is no longer in the database. It reads the users from Forgejo, so no migration is needed.
4. runtoken: at most 2 hours, and the signing key is read from a file at each signature. A runbook changes the key while runs are active; the test runs its commands.
5. Own administrator tada-run-admin on staging with a token limited to write:admin and write:repository, in the seed, compose and the chart. tada stores no password.
6. make credentials-test on throwaway Forgejos: criteria 1 to 4 and 6 to 8, with a killed process. dev-e2e and kind-e2e: the real worker blocks and deletes, and a sandbox does not contain the administrator token.
7. Diagrams, threat model, notes in ADR-0016 and ADR-0019, environments.
Criterion 1 stays open for the artifact of run B: nothing gives runs access to artifacts yet.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Evidence, on 2026-12-20 with Forgejo 15.0.14:
- #1 OPEN, only for the artifact of run B: nothing gives runs access to artifacts yet. The branch of run B, main, a new branch, a tag and another repository are refused (TestOneRunCannotReachAnother). Whoever builds access to artifacts takes the run from the token, and tries this.
- #2 TestSignedTokens with the real model-gateway: 401 for another audience and after the expiry, 403 at once after the run ended, since the gateway keeps no answer.
- #3 TestEnd, TestKilledWorker (a process killed with SIGKILL). The real worker blocked a user that was left behind after 6 s on compose and 16 s on kind. While no worker runs, nobody blocks.
- #4 Blocking alone does not end a push that is under way. The end of a run also takes the access to the repository away, which does (TestPushUnderWay).
- #5 tada has only tokens. A search through all files and processes of a Docker sandbox with the credentials of a run finds its own token, and not the administrator's token, the token of tada-bot, the signing key or the database address (dev-e2e).
- #6 TestChangeOfTheKey runs the commands of docs/runbooks/change-run-token-key.md.
- #7 TestHundredUsers: about one per second. A user is deleted by the clean-up after its run is gone from the database, so TASK-3 only deletes the rows.
- #8 TestWaitForAPerson.
For TASK-12.7 and 12.10: runcreds.Keeper has Issue, Renew and End. Set run and step to running before Issue, and write the end to the database before End. Credentials must not be the result of a Temporal activity; encoding them fails on purpose. Only status running counts as active, so a run that stays running without a worker keeps its credentials until TASK-12.14 finds it.

2026-12-22: TASK-21.6 [Typed artifacts] gives runs access to artifacts and has the test of criterion 1 for an artifact of run B, which finishes this criterion.

2026-12-22, criterion 1 is met with TASK-21.6 [Typed artifacts]: runcreds also issues a token for artifacts, and TestOneRunCannotReadAnother (make artifacts-test) shows that an artifact of run B is refused with the token of run A, with the same answer as for one that does not exist. Also refused: a token with the run of A and the step of B, one for another service, an expired one, and one of a run that has ended. make credentials-test passed on the same commit, 699eb32. This tests the handler itself: no service serves it to sandboxes yet, so a real sandbox reaches no artifact at all.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Each run gets its own credentials, which end with it: a signed token for a step, and a Forgejo user that can push only to run/<run id>. internal/runcreds issues, renews and ends them. orchestrator-worker cleans up at its start and every 30 seconds, and deletes the users of deleted runs. The signing key can be changed without a restart. New: make credentials-test.

Criterion 1 was open for artifacts until 2026-12-22. TASK-21.6 [Typed artifacts] met it: the token of run A is refused for an artifact of run B. This was tested on the handler; no service serves artifacts to sandboxes yet.
<!-- SECTION:FINAL_SUMMARY:END -->
