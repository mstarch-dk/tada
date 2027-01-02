---
id: TASK-68.2
title: 'Product hosts: one contract, with GitHub and the stand-in behind it'
status: Done
assignee:
  - '@claude'
created_date: '2027-01-01T17:50:44Z'
updated_date: '2027-01-02T09:16:09Z'
field_updated_at:
  status: '2027-01-02T09:16:09.214Z'
  assignee: '2027-01-02T08:11:06.290Z'
  content: '2027-01-02T09:16:09.214Z'
labels:
  - product-hosts
dependencies: []
references:
  - docs/research/product-hosts.md
  - internal/promotion/github.go
  - internal/promotion/remarks.go
  - internal/promotion/keeper.go
parent_task_id: TASK-68
priority: medium
type: feature
ordinal: 189000
workflow_history:
  - at: '2027-01-01T17:50:45Z'
    status: To Do
  - at: '2027-01-02T08:11:06Z'
    from: To Do
    status: In Progress
  - at: '2027-01-02T08:36:34Z'
    checked: {ac: [2, 4, 5, 6]}
  - at: '2027-01-02T09:09:31Z'
    checked: {ac: [1]}
  - at: '2027-01-02T09:16:09Z'
    from: In Progress
    status: Done
    checked: {ac: [3]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The keeper uses the type GitHub directly, and eight places ask whether it is a Forgejo. Both become providers below internal/producthost, and the keeper knows only the contract.

Things to respect:
- This moves code and changes no result. Split it if one pull request gets too large to review.
- Only integrations may use the part that writes. cmd/protection and env-builder have smaller contracts and their own credentials.
- TestNothingMerges and the recorder in without_forgejo_test.go know the addresses of GitHub. Each provider needs its own list of calls that may write.
- The contract must have room for GitLab, which the study checks on paper: references such as !7, discussions, pipelines and nested names.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The owner has accepted an ADR about the core and the providers of product hosts
- [x] #2 GitHub and the stand-in each have a provider, and nothing asks any more whether a host is a stand-in
- [x] #3 make promotion-test and make github-contract-test pass, and their expectations are the same as before
- [x] #4 A test fails if the core names a product host
- [x] #5 For each provider, a test fails if it makes a call that could merge or approve
- [x] #6 Providers are protected paths
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. internal/producthost: the contract Host with neutral types (pull request, remark, check, conditions), an optional Signer, and its errors
2. internal/producthost/rest: the calls that GitHub and Forgejo answer alike; internal/producthost/github and /forgejo: what differs. No standIn() is left: the configuration chooses the provider, by the credential as today
3. internal/producthost/producthosts: the list of providers, opening one from the environment, the test that the core names no host (exceptions name the task that removes them), and for each provider a test of the calls that it may write
4. internal/promotion and cmd/integrations use only the contract. The conditions of GitHub for unattended work move into its provider; cmd/protection and env-builder keep their own code and credentials
5. Protected paths, CODEOWNERS, dev/affected, READMEs, diagrams
6. The text of the new ADR goes to the owner first; it is added after the yes
7. make promotion-test, make github-contract-test, make check
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2027-01-02: make check passed at ff3bbabe with promotion-test, scoreboard-test, dev-e2e and protection-test; kind-e2e skipped, because the configuration of the service is the same. TestGitHubContract passed on tada-promotion-test, without the merge after an approval. Open: that part and TestGitHubContractTags, which need the owner, and the owner's yes to the ADR (proposed: 0054, a core that names no product host, and a provider for each).

2027-01-02: the owner accepted ADR-0054.

2027-01-02: the owner ran make github-contract-test at 35ac13b1 on tada-promotion-test, with an approval and the part about tags. Both passed: with the approval, GitHub still refused the merge by the app, because updates of main are restricted.
<!-- SECTION:NOTES:END -->
