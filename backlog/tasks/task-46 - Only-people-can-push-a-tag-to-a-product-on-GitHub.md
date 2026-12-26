---
id: TASK-46
title: Only people can push a tag to a product on GitHub
status: Done
assignee:
  - '@claude'
created_date: '2026-12-26T11:02:30Z'
updated_date: '2026-12-26T17:58:54Z'
field_updated_at:
  status: '2026-12-26T17:58:54.089Z'
  assignee: '2026-12-26T15:29:01.664Z'
  content: '2026-12-26T17:58:54.089Z'
labels:
  - security
dependencies: []
references:
  - docs/adr/0016-protected-paths-and-dogfooding-rules.md
  - >-
    docs/adr/0025-a-small-private-github-app-is-tadas-only-credential-for-github.md
  - docs/threat-model.md
modified_files:
  - internal/protection/github.go
  - internal/promotion/contract_test.go
  - internal/promotion/look.go
priority: medium
type: feature
ordinal: 133000
workflow_history:
  - at: '2026-12-26T11:02:31Z'
    status: To Do
  - at: '2026-12-26T15:29:01Z'
    from: To Do
    status: In Progress
  - at: '2026-12-26T16:54:49Z'
    checked: {ac: [1]}
  - at: '2026-12-26T17:50:41Z'
    checked: {ac: [2]}
  - at: '2026-12-26T17:58:54Z'
    from: In Progress
    status: Done
    checked: {ac: [3]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Threats T11 and T17. The rules that cmd/protection makes on GitHub cover the default branch. GitHub's right to push a branch also covers tags, so nothing at GitHub stops the app of tada there, only that no code of tada pushes a tag. On Forgejo a rule for all tags exists. It should be closed before tada opens pull requests without an approval (part 4 of TASK-30.2 [Pull requests without an approval]).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 cmd/protection makes a rule for all tags on a product, and the check every 15 minutes notices when it is missing
- [x] #2 The test against GitHub shows that the app cannot create, move or delete a tag, and that the owner can
- [x] #3 The rule is active on market-radar after the yes of the owner
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. internal/protection gets a fourth ruleset, "tada: only people push tags": all tags, creation, update and deletion, with the owner as the only exception. Check, Apply, the timer on the pilot and the conditions of unattended work use the same list, so they miss it when it is gone.
2. make github-contract-test gets TestGitHubContractTags. With the token of the owner it sets the rule on tada-promotion-test. It shows that the app cannot create, move or delete a tag (API, git, release), and that the owner can.
3. Docs: internal/protection, runbooks github-app and update-pilot, threat model T11, ADR-0025 and 0040, promotion diagram.
4. The owner says yes to the run at GitHub (criterion 2) and to the rule on market-radar (criterion 3).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Criterion 1 shown on 2026-12-26: go test ./internal/protection ./internal/promotion for the rule and for one that is missing, and make pilot-test on e5136d4, where the check of the timer names each missing rule set, and nothing after apply-github, for every product in definitions/products. Before, the step knew only market-radar.
Open, for the owner: criterion 2 (make github-contract-test, TestGitHubContractTags has never run at GitHub) and criterion 3 (apply-github for market-radar and tada-rehearsal, before the pilot gets this version).

Criterion 2 shown at GitHub on 2026-12-26, with the yes of the owner: TestGitHubContractTags passed on tada-promotion-test. The rule refused the app when it made, moved and deleted a tag, through the API and with git, and when it made a release with a new tag. The owner could make, move and delete one. No tag or release was left; the rule stays on the test repository.

Criterion 3 met on 2026-12-26, with the yes of the owner: apply-github from main (a731d97) on market-radar and tada-rehearsal. Before, protection check named only the missing rule for tags on both. After, it finds no difference on GitHub, the rule is active for all tags with the owner as the only exception, and the other three rulesets of each repository are unchanged. No tag was made on the products to try it.
<!-- SECTION:NOTES:END -->
