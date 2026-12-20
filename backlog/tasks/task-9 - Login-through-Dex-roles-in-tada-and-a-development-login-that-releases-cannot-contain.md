---
id: TASK-9
title: >-
  Login through Dex, roles in tada, and a development login that releases cannot
  contain
status: Done
assignee:
  - '@claude'
created_date: '2026-12-19T20:11:00Z'
updated_date: '2026-12-20T12:06:00Z'
labels:
  - phase-1
  - security
milestone: m-1
dependencies:
  - TASK-12.2
references:
  - docs/adr/0019-dex-for-people-and-own-credentials-for-each-run.md
  - docs/threat-model.md
priority: high
type: feature
ordinal: 38000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
From the first real run, it must be clear who started and who approved it. Today the API has no login at all. ADR-0019 decided on Dex with GitHub; the first user is the command line, because the UI follows in phase 2. Dex lets every GitHub account in when no organisation is configured, so the roles in tada are the real barrier. Threat T27.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A person logs in with GitHub through Dex on the command line, tried with the real GitHub
- [x] #2 A GitHub account without a role in tada is refused, and removing a role takes effect at the next request
- [x] #3 Each role can do what ADR-0019 lists and nothing more, shown by a test per role
- [x] #4 Sessions end after 12 hours or 1 hour without use, and an approval needs a login that is less than 1 hour old
- [x] #5 Approving a run that the same person steered is marked as an exception
- [x] #6 A release build exits at the start with auth: dev or without a value, and the release check fails on an image that contains the development login
- [x] #7 The auth profile of the local stack runs Dex with fixed users, and a test logs in through it
- [x] #8 An administrator can stop all runs on the server without a login
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Migration: table sessions (hash of the token, person, start, last use). Ends after 12 hours or 1 hour without use, checked in SQL with the clock of the database.
2. internal/auth: roles (each includes the ones before it) and the actions of ADR-0019; a check in front of every RPC that refuses an RPC without a rule; sessions; login through the device flow of Dex, which api does for the command line, so that Dex's client secret and ID token stay on the server; the first administrator from the configuration; the rules on approvals as a function for TASK-12.12.
3. Development login: an own RPC, compiled only with the tag devauth, and only with ENVIRONMENT=dev. AUTH has no default. Sessions belong to one issuer, so a session of the development login is worth nothing with oidc.
4. cmd/tada: login, logout, whoami, people, role grant and revoke. cmd/orchestrator-worker: stop-all-runs, which needs only the database.
5. Compose: profile auth with Dex and fixed users. Charts: auth per environment; helm-lint checks that staging and prod have oidc. deploy/release-check.sh checks an image.
6. Tests: unit tests, make auth-test on a throwaway Postgres, and in dev-e2e a login through Dex with the release build of api and the real command line.
7. Docs: services, schema, deployment, environments, supply chain, dev setup, a note in ADR-0019, a runbook to stop all runs.
8. Merge main, renumber the migration, run all checks, then ask the owner for the login with the real GitHub.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Evidence, 2026-12-20. make dev-e2e passed on 7031c12 and make kind-e2e on the commit before it, which differs only in the compose command and the runbook.
#2 TestWithoutRole, and TestLogin through Dex. #3 TestRoles has the full list for each role; TestRulesAreComplete and TestNothingWithoutLogin cover every RPC. #4 TestSessionsEnd, TestApprovals. #5 TestApprovals. #6 deploy/release-check.sh: passes the release image in dev-e2e, and must fail on the kind image in kind-e2e. #7 TestLogin. #8 TestStopAllRuns, and TestCredentialsEnd in both suites.
#1 is open: the owner has to log in with make github-login-test.

For later tasks: TASK-12.10 checks that a run has not ended before it changes its status, and ends the sandbox of a run that stop-all-runs stopped; no run has a sandbox yet. Whoever lets a person steer or take over a run writes the event auth.RunSteered or auth.RunTakenOver. TASK-12.12 calls auth.Decide in its transaction. A new RPC needs a line in rules in internal/auth/check.go. A stream is checked only when it starts (TASK-12.13). TASK-12.15 deploys Dex and runs make release-check on the image.

#1 The owner logged in with their GitHub account through make github-login-test on 2026-12-20, as they reported.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
People log in with GitHub through Dex on the command line, and roles in tada decide what each may do. api checks a session and a role before every RPC and refuses an RPC without a rule. Sessions end after 12 hours or 1 hour without use; an approval needs a login less than 1 hour old and is marked when the approver started or steered the run. The development login exists only in builds with the tag devauth, and make release-check rejects an image that has it. orchestrator-worker stop-all-runs stops all runs without a login.

Verified with make test generate-check lint helm-lint supply-chain-due, auth-test, migrations-test, scan, dev-e2e and kind-e2e, and a login with the real GitHub by the owner.

Left for others: how Dex is deployed (TASK-12.15), the sandboxes of stopped runs (TASK-12.10, TASK-12.14), and the browser session with the UI in phase 2.
<!-- SECTION:FINAL_SUMMARY:END -->
