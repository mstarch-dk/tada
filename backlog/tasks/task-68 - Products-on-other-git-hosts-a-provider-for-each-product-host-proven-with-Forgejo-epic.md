---
id: TASK-68
title: >-
  Products on other git hosts: a provider for each product host, proven with
  Forgejo (epic)
status: To Do
assignee: []
created_date: '2027-01-01T17:50:40Z'
labels:
  - epic
  - product-hosts
dependencies: []
references:
  - docs/research/product-hosts.md
  - >-
    docs/adr/0053-a-core-that-names-no-language-and-a-provider-for-each-ecosystem.md
  - docs/adr/0010-forgejo-as-staging-layer-with-github-as-product.md
  - >-
    docs/adr/0025-a-small-private-github-app-is-tadas-only-credential-for-github.md
priority: medium
type: feature
ordinal: 187000
workflow_history:
  - at: '2027-01-01T17:50:41Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
tada delivers finished work only to GitHub. It should also deliver to other git hosts, such as Forgejo, Gitea, GitLab and Azure DevOps. GitHub becomes one provider behind a contract, along the lines of the language providers of TASK-63 [Any kind of project].

docs/research/product-hosts.md has the findings with their places in the code, the hosts compared, and the proposal.

Decided by the owner on 2027-01-01:
- A provider is Go code in tada, compiled in, as for languages.
- The first host after GitHub is Forgejo or Gitea. The study suggests Forgejo.
- Each repository names its host, so one installation can serve several.
- tada refuses a host where its own account could merge, push to main or push tags. Other missing rules are shown, and then the approval in tada stays.

For whoever works on these tasks:
- An ADR changes only after the owner has accepted the text, in the same pull request as the code. Affected are 0010, 0016, 0018, 0025 and 0040, and a new one beside 0053. The study says what changes in each.
- internal/promotion changes often, and guards what reaches a product. Merge these tasks one at a time.
- No provider may have an address with which it could merge or approve. TestNothingMerges shows that for GitHub only.

Not in this epic: providers for GitLab, Gitea and Azure DevOps, which are drafts; a login with another provider than GitHub; another host for staging; private repositories, which are in DRAFT-5 [Connect a repository].
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The core of tada names no product host, and a test shows it
- [ ] #2 One installation serves a repository on GitHub and one on Forgejo at the same time
- [ ] #3 tada refuses a host where its own account could merge, push to main or push tags, and shows every other rule that is missing
- [ ] #4 A change by tada is merged by a person in a product on Forgejo
- [ ] #5 One consolidated test on main after the last sub-task that changes code has passed
<!-- AC:END -->
