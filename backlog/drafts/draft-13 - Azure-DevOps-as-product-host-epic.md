---
id: DRAFT-13
title: Azure DevOps as product host (epic)
status: Draft
assignee: []
created_date: '2027-01-01T17:51:21Z'
labels:
  - epic
  - product-hosts
dependencies: []
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A provider for Azure DevOps, behind the contract of TASK-68 [Product hosts]. It is the largest of the hosts that were compared.

Start rule: TASK-68 is done, and a product on Azure DevOps needs it.

docs/research/product-hosts.md compares the hosts from the documentation. Nothing was tried.

To decide first, with a trial: can a merge into main be refused to one account that may push other branches? The documentation does not say it. If not, tada has to refuse this host.

Features to refine into sub-tasks:
- A service principal as tada's account, with a licence.
- Branch policies and permissions in place of rulesets. No rule was found that a branch must be up to date; a build that expires when main moves comes close.
- Pull requests with threads and votes.
- Pipelines: results, logs and what they can reach.
- Names with organisation, project and repository.
<!-- SECTION:DESCRIPTION:END -->
