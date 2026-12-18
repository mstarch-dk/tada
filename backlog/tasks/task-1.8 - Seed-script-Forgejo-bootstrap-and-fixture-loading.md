---
id: TASK-1.8
title: 'Seed script: Forgejo bootstrap and fixture loading'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T09:21:00Z'
labels:
  - env
  - compose
milestone: m-0
dependencies:
  - TASK-1.7
  - TASK-1.6
parent_task_id: TASK-1
priority: high
type: feature
ordinal: 9000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A fresh Forgejo has no users, tokens, repos or webhooks. A repeatable seed turns an empty stack into the starting state every end-to-end test assumes, and makes dev-reset cheap.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 make dev-seed is idempotent: running it twice produces no errors and no duplicate resources
- [x] #2 It creates admin and service users, organisations and API tokens on both Forgejo instances and writes tokens to a gitignored file
- [x] #3 Fixtures are loaded into staging as working repos and into the github-standin as product repos with branch protection on main
- [x] #4 Webhooks from both instances to a placeholder receiver URL are configured
- [x] #5 After make dev-reset, make dev-up and make dev-seed the observable state matches the first run, verified by an API check script
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. dev/seed/seed.sh (make dev-seed), bash with curl and jq like the other dev scripts. Per Forgejo: admin tada-admin through the forgejo CLI, everything else through the API, each step creating only what is missing: bot user tada-bot, org acme with a services team, private fixture repos built by dev/fixtures/build.sh, org webhook, API tokens.
2. Staging gets all fixture branches; github-standin gets only main, protected: no direct push, one approval. Existing branches are never overwritten, so seeding again does not destroy work.
3. Tokens and webhook secrets go to dev/.env.forgejo (mode 600, already gitignored). A token that still works is kept, otherwise it is replaced, so it recovers after dev-reset.
4. Webhooks point at the future integrations service, http://integrations:8083/webhooks/{staging,product}. Compose must allow private webhook targets, which Forgejo blocks by default.
5. dev/seed/check.sh (make dev-seed-check) reads the state back through the API and compares it with expected.json and with the commit ids from build.sh.
6. Verify: seed twice, reset/up/seed, lost token file, real webhook delivery, protected main. Document.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Evidence: three dev-reset, dev-up, dev-seed cycles all pass dev-seed-check (seeding takes about 16 s); a second dev-seed creates nothing and the check still passes; after deleting dev/.env.forgejo only tokens and webhooks are replaced. On github-standin the bot cannot push to main, change the protection or merge without approval; it can merge after tada-admin approves. Webhooks from both instances reached a throwaway container named integrations with a valid HMAC signature. shellcheck, make lint, make test and gitleaks are clean.
Decisions: the same organisation name (acme) on both instances, so staging and product repositories share a full name. Staging gets all fixture branches, the product only main. One webhook per organisation instead of per repository. Compose now sets webhook ALLOWED_HOST_LIST to private, because Forgejo blocks such targets by default. main has no required status checks, because they would never report without an Actions runner (ci profile). dev-seed never overwrites branches; changed fixtures need dev-reset.
Not included: the staging/main branch from plan v3 section 5 (belongs to the promotion design in phase 1), and the fixture issue texts as Forgejo issues.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
make dev-seed fills both local Forgejos: admin tada-admin, service user tada-bot, organisation acme, the three fixture repositories, webhooks to http://integrations:8083/webhooks/{staging,product}, and protected main on github-standin. Tokens and webhook secrets go to the gitignored dev/.env.forgejo. It only creates what is missing, so it can be repeated.

make dev-seed-check reads the state back through the API and compares it with dev/seed/expected.json and the commits of the fixtures; it passes after repeated reset, up and seed.

Open: webhook deliveries fail until the integrations service exists, and required status checks on main need the ci profile.
<!-- SECTION:FINAL_SUMMARY:END -->
