---
id: TASK-9
title: >-
  Login through Dex, roles in tada, and a development login that releases cannot
  contain
status: To Do
assignee: []
created_date: '2026-12-19T20:11:00Z'
updated_date: '2026-12-19T20:42:00Z'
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
