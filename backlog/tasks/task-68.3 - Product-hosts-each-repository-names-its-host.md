---
id: TASK-68.3
title: 'Product hosts: each repository names its host'
status: In Progress
assignee:
  - '@claude'
created_date: '2027-01-01T17:50:46Z'
updated_date: '2027-01-02T11:22:26Z'
field_updated_at:
  status: '2027-01-02T09:21:14.180Z'
  assignee: '2027-01-02T09:21:14.180Z'
  content: '2027-01-02T11:22:26.969Z'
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
  - at: '2027-01-02T09:21:14Z'
    from: To Do
    status: In Progress
  - at: '2027-01-02T11:21:06Z'
    checked: {ac: [1, 2, 3, 4, 5]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
product_name is unique without a host, and an environment is found by https://github.com/ and that name. So the same name on two hosts cannot exist, and nothing says where a product is.

The server administrator defines the hosts in the configuration, with kind, addresses and credential. The database has only the name of the host, so that nobody can send a credential to another address through a page or a command.

GitLab has names with more than two parts. The copy in staging always has two, so its name must not depend on that of the product.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A repository has a host and a name, and both together are unique
- [x] #2 After the migration, every repository of today is on GitHub and works as before
- [x] #3 tada repositories add takes a host, and refuses one that the configuration does not have
- [x] #4 No page, command or call of the API can set the address of a host
- [x] #5 integrations works on repositories of two hosts in the same round, and a host that does not answer stops only its own
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Migration: repositories.product_host, 'github' for all rows of today; host and name together are unique. A function in Postgres finds a repository by a name: the one in staging first, and a name on a host only if one repository has it
2. internal/producthost/hosts: reads the hosts from one file without secrets (PRODUCT_HOSTS), with kind, addresses and where the credential is. api uses only the names. Without the file there is one host, github, from the variables of today, so no installation changes
3. integrations runs one keeper for each host, which reads only its own repositories, so one that hangs holds up no other. integrations check names repositories whose host is missing in the configuration
4. API and tada repositories add take the name of a host and refuse an unknown one. Without a name, the only host is taken; with several, the caller has to say which
5. Environments are found by host and name. What a tool of an agent may reach does not include a name that means another repository
6. Tests, documentation, and the line Not built of ADR-0054 after the owner's yes
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
make check passed at 190c5caa with all 13 required suites. Skipped: kind-e2e and kill-test, for the joint test at the end of the epic. Criteria 1, 3 and 4: TestHostOfARepository; 2: migrations-test and dev-e2e with the variables of before; 5: TestTwoHosts, with one host that never answers.
Found by TestTwoHosts: a cancelled git fetch left git-remote-http behind, which kept its connection. gitclone now ends the whole process group (TestSilentHost).
A name that two hosts have means neither: the name in staging decides. So nobody reaches another repository by accident.
Open: the line Not built of ADR-0054 waits for the owner's yes.

The owner accepted the change of ADR-0054, and the line is changed.
<!-- SECTION:NOTES:END -->
