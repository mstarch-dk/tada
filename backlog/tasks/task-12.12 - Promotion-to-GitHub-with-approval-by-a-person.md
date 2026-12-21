---
id: TASK-12.12
title: Promotion to GitHub with approval by a person
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-21T11:49:00Z'
labels:
  - phase-1
  - promotion
  - security
milestone: m-1
dependencies:
  - TASK-12.10
  - TASK-12.11
  - TASK-9
references:
  - docs/adr/0010-forgejo-as-staging-layer-with-github-as-product.md
  - docs/adr/0016-protected-paths-and-dogfooding-rules.md
  - docs/adr/0018-tada-ends-at-the-merged-product-pull-request.md
  - docs/threat-model.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 53000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
This is the step with an effect outside tada: after it, code is in the product. Threat T20 is that something else is merged than what was tested. tada has no GitHub App before phase 3, so it must also be decided which limited credential opens the pull request; ADR-0016 expects an author who cannot approve or change workflows.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 It is decided and recorded which GitHub credential phase 1 uses and what it can do; it is limited to market-radar, and tests show that it cannot merge, change a workflow or change the rules
- [ ] #2 Only a person with the role approver can approve, and the approval belongs to one tree hash
- [ ] #3 Changing the tree after the approval, also at the last moment, stops the promotion
- [ ] #4 The approver sees the diff, the gate results, the cost, what was not checked, and the effect in plain words with an example of before and after
- [ ] #5 A rejection stores its reason, and the work item goes to a person
- [ ] #6 The pull request opens on the stand-in for GitHub in the tests and on a test repository at GitHub
- [ ] #7 No branch of a private repository reaches GitHub before the approval
- [ ] #8 Only integrations holds the credential
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Service integrations (cmd/integrations, internal/promotion): the only one with the credential for GitHub. A loop per repository, whose state is in Postgres and on the two git hosts, so it needs no Temporal and can be killed at any point. A database lock and a unique index allow one promotion at a time for each repository. workflow.go stays as it is.
2. After the delivery, orchestrator-worker stores what the approver will see (the step deliver, internal/bugfix): the diff between staging without and with the change, its files, and the explanation of the agent with an example of before and after. The prompt asks the agent for it. It is marked as the agent's own words, next to the test that failed before and passes now.
3. api: ChangeService with GetChange, ApproveChange and RejectChange. A decision is for one run and one tree hash, through auth.Decide. api may read only the stored changes in object storage. A rejection stores its reason, takes the change out of staging and gives the work item to a person.
4. One check says whether a run may be promoted: all gates passed for exactly this tree, and only calls to real models, at least one. api uses it before an approval and integrations again before the promotion. There is no switch to turn it off. The tests of the success write the rows of a real run into a throwaway database; the test of the whole flow with the fake model shows the refusal.
5. integrations: Sync of staging and product, then for the first approved change: Ready, a row in promotions, a commit with exactly the approved tree on the product's main, push to the branch tada/<run>, read back and compare, Ready again, open the pull request. A change whose tree is no longer the judged one leaves staging and goes to a person, and an open pull request for it is closed.
6. GitHub with an app (token of an hour for one repository, commit signed by GitHub) or with a fixed token for the stand-in, which is a Forgejo.
7. Migration 00009 (number only before the pull request): when and why a change left staging, the repository of a promotion, and one open promotion for each repository.
8. Commands: tada review, tada approve, tada reject. Characters that nobody sees are shown in the diff.
9. Tests: unit tests with local git and a stand-in for the GitHub API; make promotion-test with two throwaway Forgejos and Postgres, with a change at the last moment, killed steps and no branch before the approval; rights and network of the services in the end-to-end tests.
10. ADR-0025 with the choice of the credential, proposed. Diagrams, threat model, READMEs, a runbook for the credential.
11. Stop and ask the owner for the decision, a test repository and a credential at GitHub. Then the same contract test against GitHub, make check and the pull request.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
From TASK-12.4: refuse to promote a run that has model_calls with the provider fake or replay, or no model calls. Only a check here stops it.
<!-- SECTION:NOTES:END -->
