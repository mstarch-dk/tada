---
id: TASK-68.7
title: 'Product hosts: pages, commands and documentation name the host'
status: To Do
assignee: []
created_date: '2027-01-01T17:51:10Z'
labels:
  - product-hosts
  - docs
dependencies:
  - TASK-68.3
references:
  - docs/research/product-hosts.md
parent_task_id: TASK-68
priority: low
type: enhancement
ordinal: 194000
workflow_history:
  - at: '2027-01-01T17:51:15Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Pages, commands and answers of the API say GitHub where they mean the host of the repository. About 585 lines of docs name it too. Most of them are right, because they are about GitHub itself: change only those that mean any product host.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Pages and commands show the name of the host that the repository has
- [ ] #2 A link to a pull request leads to the right address on each host
- [ ] #3 The documentation for users says product host where the host does not matter, and the glossary has the term
- [ ] #4 What is only true for GitHub still says GitHub
<!-- AC:END -->
