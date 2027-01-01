---
id: TASK-68.1
title: 'Product hosts: trial of a real Forgejo as product, by hand'
status: Done
assignee:
  - '@claude'
created_date: '2027-01-01T17:50:42Z'
updated_date: '2027-01-01T20:19:20Z'
field_updated_at:
  status: '2027-01-01T20:19:20.846Z'
  assignee: '2027-01-01T19:08:39.805Z'
  content: '2027-01-01T20:19:20.846Z'
labels:
  - product-hosts
dependencies: []
references:
  - docs/research/product-hosts.md
  - docs/research/product-hosts-forgejo-trial.md
modified_files:
  - docs/research/product-hosts-forgejo-trial.md
  - docs/research/product-hosts.md
  - docs/developers.md
parent_task_id: TASK-68
priority: medium
type: spike
ordinal: 188000
workflow_history:
  - at: '2027-01-01T17:50:43Z'
    status: To Do
  - at: '2027-01-01T19:08:39Z'
    from: To Do
    status: In Progress
  - at: '2027-01-01T19:16:53Z'
    checked: {ac: [1, 3, 4, 5]}
  - at: '2027-01-01T20:19:20Z'
    from: In Progress
    status: Done
    checked: {ac: [2]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The stand-in for GitHub in the tests is a Forgejo, but the tests help it with the token of an administrator. tada's own account may not ask who may write, and may not read the rules of a branch. The promises of tada depend on both, so this comes before the contract.

Use a throwaway Forgejo of the version in dev/compose, with an account for tada that is no administrator and a token for one repository. No pilot, no real model and no change of code in tada.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 With tada's account, merging a pull request, pushing to main and pushing a tag were tried through git and the API, and each was refused
- [x] #2 It is written down how tada learns who may write and that the rules are in place, without a right to change them, and the owner has accepted that way
- [x] #3 It is known whether a workflow on a branch of tada gets the secrets of the repository
- [x] #4 It is known what Forgejo says about failed checks, drafts and signed commits
- [x] #5 The findings are in docs/research, with what the contract must allow for
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Start a throwaway Forgejo 15.0.14 with its own network, and accounts: site administrator, owner, tada, a writer, a reader and a stranger
2. As the owner, set rules for main and tags; give tada a token for one repository
3. As tada, try to merge, push to main and push tags, by git and by the API, also around the rules (auto-merge, schedule, edit of files, deploy keys, change of the rules)
4. Look for ways in which tada learns who may write and which rules are in place, without administrator rights; propose one to the owner
5. Run the Forgejo runner and see what a workflow on a branch of tada gets, and what the API says of failed checks, drafts and signed commits
6. Write the findings into docs/research, and remove the throwaway Forgejo
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Tried on 2027-01-01 on a throwaway Forgejo 15.0.14 with runner 13.3.0; the servers are removed. Findings: docs/research/product-hosts-forgejo-trial.md. The hard minimum holds. Workflows on a branch of tada get all secrets, and one that the branch brings can write that a check passed; from a fork they get none. Criterion 2 is written down and waits for the owner: a second account, administrator of the repositories where tada works, whose token can only read.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
A real Forgejo 15.0.14 was tried by hand. Its rules keep tada's account from merging, pushing to main and pushing tags. The owner accepted a second account whose token only reads, for the rules and who may write. Workflows on a branch of tada get all secrets, from a fork none; the choice of a fork is a question in 68.4. Findings and what the contract must allow for: docs/research/product-hosts-forgejo-trial.md. Not tried: Gitea, and the code of tada against this Forgejo.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2027-01-01T19:16:55Z by @claude

> May tada learn who may write and which rules are in place from a second Forgejo account, whose token can only read? The alternative is that the check of the rules stores what it saw.

Answered 2027-01-01T20:19:13Z by @claude

> Yes, use the second account (owner, 2027-01-01).
<!-- SECTION:QUESTIONS:END -->
