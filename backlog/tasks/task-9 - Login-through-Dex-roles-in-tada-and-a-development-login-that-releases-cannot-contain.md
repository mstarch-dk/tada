---
id: TASK-9
title: >-
  Login through Dex, roles in tada, and a development login that releases cannot
  contain
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T20:11:00Z'
updated_date: '2026-12-20T11:32:00Z'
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
- [ ] #1 A person logs in with GitHub through Dex on the command line, tried with the real GitHub
- [ ] #2 A GitHub account without a role in tada is refused, and removing a role takes effect at the next request
- [ ] #3 Each role can do what ADR-0019 lists and nothing more, shown by a test per role
- [ ] #4 Sessions end after 12 hours or 1 hour without use, and an approval needs a login that is less than 1 hour old
- [ ] #5 Approving a run that the same person steered is marked as an exception
- [ ] #6 A release build exits at the start with auth: dev or without a value, and the release check fails on an image that contains the development login
- [ ] #7 The auth profile of the local stack runs Dex with fixed users, and a test logs in through it
- [ ] #8 An administrator can stop all runs on the server without a login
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
