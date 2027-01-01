---
id: TASK-68.1
title: 'Product hosts: trial of a real Forgejo as product, by hand'
status: To Do
assignee: []
created_date: '2027-01-01T17:50:42Z'
labels:
  - product-hosts
dependencies: []
references:
  - docs/research/product-hosts.md
parent_task_id: TASK-68
priority: medium
type: spike
ordinal: 188000
workflow_history:
  - at: '2027-01-01T17:50:43Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The stand-in for GitHub in the tests is a Forgejo, but the tests help it with the token of an administrator. tada's own account may not ask who may write, and may not read the rules of a branch. The promises of tada depend on both, so this comes before the contract.

Use a throwaway Forgejo of the version in dev/compose, with an account for tada that is no administrator and a token for one repository. No pilot, no real model and no change of code in tada.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 With tada's account, merging a pull request, pushing to main and pushing a tag were tried through git and the API, and each was refused
- [ ] #2 It is written down how tada learns who may write and that the rules are in place, without a right to change them, and the owner has accepted that way
- [ ] #3 It is known whether a workflow on a branch of tada gets the secrets of the repository
- [ ] #4 It is known what Forgejo says about failed checks, drafts and signed commits
- [ ] #5 The findings are in docs/research, with what the contract must allow for
<!-- AC:END -->
