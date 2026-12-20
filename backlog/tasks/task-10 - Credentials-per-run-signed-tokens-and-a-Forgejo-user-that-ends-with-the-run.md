---
id: TASK-10
title: 'Credentials per run: signed tokens and a Forgejo user that ends with the run'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T20:11:00Z'
updated_date: '2026-12-20T10:43:00Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The seeded agent has one long-lived token and one user for all runs, so a run could reach the branch of another. Forgejo 15 tokens have no expiry, which is why ADR-0019 gives each run its own user and blocks it at the end. Needed before the first run on a real repository (minimum controls of the threat model). Threat T14, open item O6.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 With the credentials of run A, these are refused: a push to the branch of run B and to staging/main, another repository, and an artifact of B
- [ ] #2 A signed token is refused by another service, after its expiry, and at most 10 seconds after the run ended
- [ ] #3 After a normal end, a failure and a killed worker, the Forgejo user of the run is blocked within 5 minutes, and its token is refused for the API and git
- [ ] #4 Blocking also ends a push that is under way, or it is recorded that it does not
- [ ] #5 No administrator password is stored in tada, and the administrator token cannot be found in a sandbox
- [ ] #6 The signing key can be changed while runs are active
- [ ] #7 100 users are created and blocked in a row without errors, and blocked users are deleted when the data of their run is
- [ ] #8 A run that waited for a person gets new credentials when it goes on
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
