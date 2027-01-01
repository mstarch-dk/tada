---
id: TASK-68.2
title: 'Product hosts: one contract, with GitHub and the stand-in behind it'
status: To Do
assignee: []
created_date: '2027-01-01T17:50:44Z'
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
- [ ] #1 The owner has accepted an ADR about the core and the providers of product hosts
- [ ] #2 GitHub and the stand-in each have a provider, and nothing asks any more whether a host is a stand-in
- [ ] #3 make promotion-test and make github-contract-test pass, and their expectations are the same as before
- [ ] #4 A test fails if the core names a product host
- [ ] #5 For each provider, a test fails if it makes a call that could merge or approve
- [ ] #6 Providers are protected paths
<!-- AC:END -->
