---
id: TASK-36
title: Register a repository and set its data level with a command
status: Done
assignee:
  - '@claude'
created_date: '2026-12-24T07:32:05Z'
updated_date: '2026-12-26T10:49:41Z'
field_updated_at:
  status: '2026-12-26T10:49:41.533Z'
  assignee: '2026-12-25T21:31:45.615Z'
  content: '2026-12-26T08:58:00.456Z'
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
modified_files:
  - cmd/api/main.go
  - cmd/tada/item_database_test.go
  - cmd/tada/main.go
  - cmd/tada/repositories.go
  - cmd/tada/repositories_database_test.go
  - db/queries/model_calls.sql
  - db/queries/repositories.sql
  - dev/affected/rules.go
  - docs/admin/README.md
  - docs/admin/repositories.md
  - >-
    docs/adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md
  - docs/guide/commands.md
  - internal/auth/assistants_test.go
  - internal/auth/check.go
  - internal/modelgateway/provider.go
  - internal/modelgateway/store_test.go
  - internal/repositories/repositories.go
  - proto/tada/v1/repository.proto
priority: medium
type: feature
ordinal: 117000
workflow_history:
  - at: '2026-12-24T07:32:05Z'
    status: To Do
  - at: '2026-12-25T21:31:45Z'
    from: To Do
    status: In Progress
  - at: '2026-12-26T08:58:00Z'
    checked: {ac: [1, 2, 3, 4, 5, 6, 7]}
  - at: '2026-12-26T10:49:41Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
No command registers a repository in tada or sets its data level. The local stack gets both from dev/seed/repositories.sql; on the pilot a server administrator has to write SQL as tada_migrator, which nobody has tried there and which leaves no entry in the audit log. Found while writing the guide for administrators (TASK-35.3).

The data level decides which model providers see the code of a repository, so a slip here can send private code out. ADR-0004 says that the owner sets it with name, date and reason, and that it is stored in platform-config, a protected path. Today only the row in the table repositories counts. The work has to settle which of the two is the source, and change the ADR if it is no longer platform-config.

Not part of this: making the repository on Forgejo, its rules, the GitHub App and the environment.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A command adds a repository with its names on staging and on GitHub, at the data level none, and refuses a name that exists already
- [x] #2 A command changes the data level with a person and a reason, and shows the level of each repository
- [x] #3 Assistants, agents and the roles below admin cannot do either, and a test shows it
- [x] #4 Both changes leave an entry in the audit log
- [x] #5 It is decided and written down whether platform-config or the database is the source of the data level, and ADR-0004 agrees with the code
- [x] #6 A stricter level counts from the next call of a model, also for a run that is active
- [x] #7 docs/admin/repositories.md shows the commands in place of the SQL
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. The owner decides the source of the data level (question 1). Recommended: the row in the database, changed only by the command. Nothing that sets the level is built before the answer.
2. A new RepositoryService in api, built like ModelService: ListRepositories (viewer), AddRepository and SetDataLevel (action ChangeRepositories, so admin, and never an assistant or an agent). Add takes the name on staging and on GitHub, no level, and refuses either name if it exists, also in other capitals. The repositories "failures:*" that tada makes for its own questions are not shown and cannot be changed.
3. Each change and its event (repository.added, repository.data_level_changed with the level before, the new one and the reason) are one transaction, so without the entry nothing changes.
4. Commands: tada repositories, tada repositories add <staging> <GitHub>, tada repositories level <owner/name> <none|eu|standard> <reason>.
5. Tests: each role, an assistant and an agent are refused; a duplicate name; no change when the event cannot be written; model-gateway refuses the next call of an active run after a stricter level, through the command's own code. model-gateway reads the level for each call already, with the run locked, so no change is expected there.
6. ADR-0004, the comment on the column, docs/admin/repositories.md, docs/guide/commands.md, docs/architecture where it shows this. A migration only if a constraint is needed: 00046 is taken by pull request 142.
7. Draft pull request at the first commit, one make check, then ready.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Criteria, with how each was seen:
- 1, 2, 4: TestRepositories and TestRepositoriesNeedTheirEntry run the commands against api's handlers and a real Postgres. A name that exists is refused, also in other capitals. With the audit entry blocked, nothing changes.
- 3: TestRepositoriesOnlyAdmin (viewer, operator, approver, the assistant of an administrator, the token of a run) and TestAssistantMay.
- 5: the owner's answers to questions 1 and 2; ADR-0004 has a section on where the level is stored.
- 6: TestStricterLevelInAnActiveRun, with the command and the real model-gateway in front of a made-up provider; TestPostgresLevelOfAQuestion for the question why a run failed. That query was changed: the question kept the level from when it was made.
- 7: docs/admin/repositories.md, read through; the SQL is gone.
The parts of make check passed on 309153b. Nothing was tried on the pilot, and no data level was set on a real installation.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
tada repositories, tada repositories add and tada repositories level replace the SQL. The database is the source of the data level (ADR-0004). No command corrects a wrong name or removes a repository. The pull request is https://github.com/mstarch-dk/tada/pull/143.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-25T21:31:46Z by @claude

> Is the database or platform-config the source of the data level? Recommended: the database, changed only by an administrator with a command, with name, reason and an entry in the audit log. A raise also needs a login of less than 1 hour ago; a stricter level does not.

Answered 2026-12-25T21:47:13Z by @claude

> The owner on 2026-12-25: yes, the database, and without the extra login for a raise. A session ends after 12 hours or 1 hour without use anyway, so the extra login adds little. Instead the command shows the level before and after, and which providers may see the code.

### Q2

Asked 2026-12-26T08:27:14Z by @claude

> Does an administrator have to name the repository in Forgejo too?

Answered 2026-12-26T08:27:15Z by @claude

> The owner on 2026-12-25: no, only the name on GitHub is required. It is then the name in Forgejo too, unless --forgejo names another.
<!-- SECTION:QUESTIONS:END -->
