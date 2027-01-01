---
id: DRAFT-12
title: GitLab as product host (epic)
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
A provider for GitLab, behind the contract of TASK-68 [Product hosts].

Start rule: TASK-68 is done, and a product on GitLab needs it.

docs/research/product-hosts.md compares the hosts from the documentation. Nothing was tried.

To decide first: GitLab.com or an own server, and which tier. On Free, merging, pushing and tags can be limited to maintainers, so the hard minimum is met. Code owners and required approvals need Premium, and so does the token of a project on GitLab.com.

Features to refine into sub-tasks:
- A trial with tada's account against the rules, as for Forgejo.
- Merge requests, discussions and references such as !7.
- Pipelines and logs of jobs.
- What CI can reach, from a format of its own with includes. A variable that is not protected seems to reach every branch.
- Names with nested groups.
<!-- SECTION:DESCRIPTION:END -->
