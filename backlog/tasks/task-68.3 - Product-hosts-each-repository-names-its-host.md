---
id: TASK-68.3
title: 'Product hosts: each repository names its host'
status: To Do
assignee: []
created_date: '2027-01-01T17:50:46Z'
labels:
  - product-hosts
dependencies:
  - TASK-68.2
references:
  - docs/research/product-hosts.md
  - internal/repositories/repositories.go
  - internal/environment/checks.go
parent_task_id: TASK-68
priority: medium
type: feature
ordinal: 190000
workflow_history:
  - at: '2027-01-01T17:50:51Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
product_name is unique without a host, and an environment is found by https://github.com/ and that name. So the same name on two hosts cannot exist, and nothing says where a product is.

The server administrator defines the hosts in the configuration, with kind, addresses and credential. The database has only the name of the host, so that nobody can send a credential to another address through a page or a command.

GitLab has names with more than two parts. The copy in staging always has two, so its name must not depend on that of the product.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A repository has a host and a name, and both together are unique
- [ ] #2 After the migration, every repository of today is on GitHub and works as before
- [ ] #3 tada repositories add takes a host, and refuses one that the configuration does not have
- [ ] #4 No page, command or call of the API can set the address of a host
- [ ] #5 integrations works on repositories of two hosts in the same round, and a host that does not answer stops only its own
<!-- AC:END -->
