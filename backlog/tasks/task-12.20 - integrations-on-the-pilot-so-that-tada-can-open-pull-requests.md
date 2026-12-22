---
id: TASK-12.20
title: integrations on the pilot, so that tada can open pull requests
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-21T20:21:00Z'
updated_date: '2026-12-22T13:23:42Z'
field_updated_at:
  status: '2026-12-22T13:23:42.902Z'
  assignee: '2026-12-22T13:23:42.902Z'
  content: '2026-12-22T13:23:42.902Z'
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
workflow_history:
  - at: '2026-12-22T13:23:42Z'
    from: To Do
    status: In Progress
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Command `integrations check`: asks GitHub about the installation and a token for each repository, with the key that is there now
2. Service in deploy/pilot/platform/compose.yaml with networks integrations-postgres, integrations-forgejo and out-github; firewall.nft lets out-github reach only the published addresses of GitHub
3. Key github_app/private.pem in SOPS, as a file that only the container of integrations mounts; app ID and installation number in pilot.env
4. Timer tada-github writes a metric; alert GitHubUnusable, next to ServiceDown; unit tests of the rules
5. make pilot-test: networks, key change (old key refused), both alerts; outside.py checks the signature of the app
6. README, runbooks, diagrams; make check WITH=pilot-test; pull request
Left for the owner: criterion 3 and the proof on the servers of criterion 5
<!-- SECTION:PLAN:END -->
