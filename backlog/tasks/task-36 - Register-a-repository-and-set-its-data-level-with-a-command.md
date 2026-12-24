---
id: TASK-36
title: Register a repository and set its data level with a command
status: To Do
assignee: []
created_date: '2026-12-24T07:32:05Z'
labels:
  - administration
  - security
dependencies: []
references:
  - db/migrations/00003_core_schema.sql
  - dev/seed/repositories.sql
  - >-
    docs/adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md
  - docs/admin/repositories.md
priority: medium
type: feature
ordinal: 117000
workflow_history:
  - at: '2026-12-24T07:32:05Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
No command registers a repository in tada or sets its data level. The local stack gets both from dev/seed/repositories.sql; on the pilot a server administrator has to write SQL as tada_migrator, which nobody has tried there and which leaves no entry in the audit log. Found while writing the guide for administrators (TASK-35.3).

The data level decides which model providers see the code of a repository, so a slip here can send private code out. ADR-0004 says that the owner sets it with name, date and reason, and that it is stored in platform-config, a protected path. Today only the row in the table repositories counts. The work has to settle which of the two is the source, and change the ADR if it is no longer platform-config.

Not part of this: making the repository on Forgejo, its rules, the GitHub App and the environment.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A command adds a repository with its names on staging and on GitHub, at the data level none, and refuses a name that exists already
- [ ] #2 A command changes the data level with a person and a reason, and shows the level of each repository
- [ ] #3 Assistants, agents and the roles below admin cannot do either, and a test shows it
- [ ] #4 Both changes leave an entry in the audit log
- [ ] #5 It is decided and written down whether platform-config or the database is the source of the data level, and ADR-0004 agrees with the code
- [ ] #6 A stricter level counts from the next call of a model, also for a run that is active
- [ ] #7 docs/admin/repositories.md shows the commands in place of the SQL
<!-- AC:END -->
