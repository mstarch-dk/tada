---
id: TASK-12.20
title: integrations on the pilot, so that tada can open pull requests
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-21T20:21:00Z'
updated_date: '2026-12-26T15:18:00Z'
field_updated_at:
  status: '2026-12-22T13:23:42.902Z'
  assignee: '2026-12-22T13:23:42.902Z'
  content: '2026-12-26T15:18:00.379Z'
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
modified_files:
  - cmd/integrations/main.go
  - internal/promotion/github.go
  - deploy/pilot/platform/compose.yaml
  - deploy/pilot/platform/firewall.nft
  - deploy/pilot/platform/github.sh
  - deploy/pilot/platform/github-addresses.txt
  - deploy/pilot/platform/secrets.sh
  - deploy/pilot/platform/config/alerts.yaml
  - deploy/pilot/test/run.sh
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 57500
workflow_history:
  - at: '2026-12-22T13:23:42Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T14:48:48Z'
    checked: {ac: [2, 4, 6]}
  - at: '2026-12-24T13:43:12Z'
    checked: {ac: [1, 5]}
  - at: '2026-12-26T15:18:00Z'
    checked: {ac: [3]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The pilot servers run without the service integrations, because it needed a GitHub App that did not exist. Since 2026-12-21 the app exists and is installed on market-radar, and GitHub refuses what it may not do. Without the service, an approved change on the pilot never reaches GitHub, and TASK-12.18 [Pilot: ten tasks through tada] cannot start. It is the only service with a credential for GitHub, and it would be the first on the platform server that can write there, so its key and its way out need the same care as the other secrets. It changes the same files in deploy/pilot as TASK-12.15 step 7 and the alert of TASK-12.16. The test key of the app is on the owner's machine; whether the pilot gets a key of its own is open. The owner says yes before the deployment.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 integrations runs on the platform server, reaches only Postgres, Forgejo and GitHub, and nothing connects to it
- [x] #2 The key of the app is kept with SOPS, only integrations can read it, and changing it is described and was tried
- [x] #3 On the pilot, a change that a person approved becomes a pull request on the test repository at GitHub, and its merge is recorded in tada
- [x] #4 A stopped integrations, and one that cannot reach GitHub or use its key, raise an alert
- [x] #5 The rehearsal of the pilot covers the service, and the proof passed on the servers after its deployment
- [x] #6 The diagrams, the README of deploy/pilot and the runbooks for the app, the secrets and the update describe it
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22: built and rehearsed, not deployed. make pilot-test passed in 1791 s: networks, the real GitHub reached over git and no other address, no listening port, key only in the container of integrations, key change without a restart with the old key withdrawn, refused key and GitHub that does not answer noticed, alert for a stopped service, restore.
The step of the protected paths in pilot-test could not pass on main since #73 (program name missing, tada-bot not a collaborator of the test repository); repaired here, together with the session of TASK-21.20 [UI v1].
Open for the owner: criteria 1, 3 and 5 on the real servers, with docs/runbooks/update-pilot.md "integrations for the first time". The same setup installs the timer of TASK-12.16 [Protected paths]. Recommended: an app key only for the pilot.

2026-12-24: on the pilot, updated by docs/runbooks/update-pilot.md with the owner's yes, d4688b1 (the code of 66db1da). The app has a key of its own for the pilot, made by the owner.
- Criterion 1: seen on the server, integrations is only in the networks integrations-postgres, integrations-forgejo and out-github. It reached api.github.com, but not 1.1.1.1, example.com, minio, temporal, model-gateway or api. No port is published and only the DNS of Docker listens. 'integrations check' says that GitHub answers and takes the credential.
- Criterion 5: make pilot-test passed on 66db1da before, and pilot proof passed after the deployment (36 checks).
- Open: criterion 3. It needs a repository on the pilot, an approval in tada and a merge on GitHub by the owner.

2026-12-26: criterion 3 was shown in TASK-12.22 [Rehearsal on the pilot], with tada-rehearsal as the test repository: approved, pull request 1 with exactly the approved tree, merged by the owner, and recorded as merged in tada.
<!-- SECTION:NOTES:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-22T14:48:48Z by @claude

> Does the pilot get a key of the app of its own, or the test key from the owner's machine? Recommended: its own. Each can then be deleted without stopping the other, and the pilot's key is only in SOPS.

Answered 2026-12-22T15:15:06Z by @mstarch

> Its own key, decided by the owner on 2026-12-22. Made on the page of the app and kept only in secrets.sops.yaml (docs/runbooks/github-app.md, step 5); the test key stays on the owner's machine.
<!-- SECTION:QUESTIONS:END -->
