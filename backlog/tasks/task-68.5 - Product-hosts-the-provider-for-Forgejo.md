---
id: TASK-68.5
title: 'Product hosts: the provider for Forgejo'
status: To Do
assignee: []
created_date: '2027-01-01T17:50:58Z'
updated_date: '2027-01-01T20:19:16Z'
field_updated_at:
  content: '2027-01-01T20:19:16.279Z'
labels:
  - product-hosts
dependencies:
  - TASK-68.1
  - TASK-68.3
  - TASK-68.4
references:
  - docs/research/product-hosts.md
  - internal/protection/forgejo.go
  - docs/research/product-hosts-forgejo-trial.md
parent_task_id: TASK-68
priority: medium
type: feature
ordinal: 192000
workflow_history:
  - at: '2027-01-01T17:51:03Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The stand-in becomes a full provider. Its account at a product is never tada-bot, which is that of staging.

Known differences from GitHub: no call that makes a signed commit from a tree, no logs of failed checks, drafts by their title, comments on lines below their reviews, and workflows in other directories. The trial says how tada learns who may write.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The rules of a Forgejo product are made and compared with a command, as for GitHub
- [ ] #2 No test needs the token of an administrator for a call that integrations makes
- [ ] #3 One contract test passes for GitHub and Forgejo, and every later provider has to pass it
- [ ] #4 What CI can reach is judged from all directories that Forgejo reads workflows from
- [ ] #5 A page for developers says how to add a product host, and the architecture diagrams are right
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
From 68.1, accepted by the owner on 2027-01-01: integrations gets a second credential for a Forgejo product, of an account that is administrator of the repositories where tada works, with a token of the scope read:repository only. It reads the rules and who may write. With its own account, tada asks whether it could push or merge. Criterion 2 is about a token that can write as an administrator, not about this one.
<!-- SECTION:NOTES:END -->
