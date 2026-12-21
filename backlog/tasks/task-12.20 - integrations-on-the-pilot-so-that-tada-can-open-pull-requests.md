---
id: TASK-12.20
title: integrations on the pilot, so that tada can open pull requests
status: To Do
assignee: []
created_date: '2026-12-21T20:21:00Z'
labels:
  - phase-1
  - infrastructure
  - security
milestone: m-1
dependencies:
  - TASK-12.15
  - TASK-12.16
references:
  - >-
    docs/adr/0025-a-small-private-github-app-is-tadas-only-credential-for-github.md
  - docs/runbooks/github-app.md
  - deploy/pilot/README.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 57500
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The pilot servers run without the service integrations, because it needed a GitHub App that did not exist. Since 2026-12-21 the app exists and is installed on market-radar, and GitHub refuses what it may not do. Without the service, an approved change on the pilot never reaches GitHub, and TASK-12.18 [Pilot: ten tasks through tada] cannot start. It is the only service with a credential for GitHub, and it would be the first on the platform server that can write there, so its key and its way out need the same care as the other secrets. It changes the same files in deploy/pilot as TASK-12.15 step 7 and the alert of TASK-12.16. The test key of the app is on the owner's machine; whether the pilot gets a key of its own is open. The owner says yes before the deployment.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 integrations runs on the platform server, reaches only Postgres, Forgejo and GitHub, and nothing connects to it
- [ ] #2 The key of the app is kept with SOPS, only integrations can read it, and changing it is described and was tried
- [ ] #3 On the pilot, a change that a person approved becomes a pull request on the test repository at GitHub, and its merge is recorded in tada
- [ ] #4 A stopped integrations, and one that cannot reach GitHub or use its key, raise an alert
- [ ] #5 The rehearsal of the pilot covers the service, and the proof passed on the servers after its deployment
- [ ] #6 The diagrams, the README of deploy/pilot and the runbooks for the app, the secrets and the update describe it
<!-- AC:END -->
