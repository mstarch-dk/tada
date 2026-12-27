---
id: TASK-30.4
title: Modes auto, plan and manual, and the page Waiting for me
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T21:07:52Z'
updated_date: '2026-12-27T07:55:17Z'
field_updated_at:
  status: '2026-12-27T07:55:17.347Z'
  assignee: '2026-12-26T19:11:27.891Z'
  content: '2026-12-26T23:00:08.772Z'
labels:
  - pipeline
  - ui
dependencies:
  - TASK-29.6
  - TASK-21.15
  - TASK-21.20
  - TASK-30.2
references:
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
modified_files:
  - Makefile
  - cmd/orchestrator-worker/flow_test.go
  - cmd/tada/change.go
  - cmd/tada/item.go
  - cmd/tada/main.go
  - cmd/tada/output_test.go
  - cmd/tada/run.go
  - cmd/tada/run_test.go
  - cmd/tada/show.go
  - cmd/tada/unattended.go
  - db/migrations/00050_modes.sql
  - db/queries/backlog.sql
  - db/queries/promotion.sql
  - db/queries/release.sql
  - db/queries/run_waits.sql
  - db/queries/runs.sql
  - definitions/pipelines/bugfix.yaml
  - definitions/pipelines/work.yaml
  - dev/affected/rules.go
  - dev/fakes/agent/obeys-the-backlog.json
  - dev/fakes/agent/obeys-the-request.json
  - dev/schema/migrations_test.go
  - docs/admin/unattended.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
  - docs/architecture/pipeline.md
  - docs/architecture/promotion.md
  - docs/architecture/schema.md
  - docs/guide/backlog.md
  - docs/guide/commands.md
  - docs/guide/runs.md
  - docs/runbooks/update-pilot.md
  - docs/threat-model.md
  - docs/user-stories.md
  - internal/auth/assistants_test.go
  - internal/auth/check.go
  - internal/backlog/README.md
  - internal/backlog/api.go
  - internal/backlog/backlog.go
  - internal/backlog/database_test.go
  - internal/backlog/edit.go
  - internal/backlog/mode.go
  - internal/backlog/mode_database_test.go
  - internal/backlog/release.go
  - internal/backlog/release_api.go
  - internal/backlog/release_database_test.go
  - internal/backlog/whole.go
  - internal/backlogimport/write.go
  - internal/bugfix/README.md
  - internal/bugfix/activities.go
  - internal/bugfix/api.go
  - internal/bugfix/models_database_test.go
  - internal/bugfix/released.go
  - internal/bugfix/wait.go
  - internal/bugfix/wait_test.go
  - internal/bugfix/workflow.go
  - internal/promotion/README.md
  - internal/promotion/api.go
  - internal/promotion/change.go
  - internal/promotion/criteria.go
  - internal/promotion/criteria_test.go
  - internal/promotion/without_forgejo_test.go
  - internal/runcontrol/runcontrol.go
  - internal/runcontrol/unattended.go
  - internal/runcontrol/unattended_database_test.go
  - proto/tada/v1/backlog.proto
  - proto/tada/v1/change.proto
  - proto/tada/v1/release.proto
  - proto/tada/v1/run.proto
  - web/README.md
  - web/src/decision.tsx
  - web/src/item.tsx
  - web/src/mode.tsx
  - web/src/release.test.tsx
  - web/src/release.tsx
  - web/src/run.tsx
  - cmd/tada/agent-instructions.md
  - cmd/tada/mcp.go
  - cmd/tada/mcp_database_test.go
  - cmd/tada/mcp_pages.go
  - cmd/tada/mcp_prompts.go
  - cmd/tada/mcp_test.go
  - db/queries/overview.sql
  - docs/assistants.md
  - docs/capabilities/README.md
  - internal/auth/assistants.go
  - internal/auth/auth_test.go
  - internal/auth/roles.go
  - internal/backlog/api_test.go
  - internal/backlog/wait.go
  - internal/bugfix/wait_database_test.go
  - internal/overview/README.md
  - internal/overview/database_test.go
  - internal/overview/overview.go
  - proto/tada/v1/overview.proto
  - web/src/App.test.tsx
  - web/src/App.tsx
  - web/src/answer.tsx
  - web/src/backlog.test.tsx
  - web/src/requests.tsx
  - web/src/waiting.test.tsx
  - web/src/waiting.tsx
parent_task_id: TASK-30
priority: high
type: feature
ordinal: 89000
workflow_history:
  - at: '2026-12-22T21:07:53Z'
    status: To Do
  - at: '2026-12-26T19:11:27Z'
    from: To Do
    status: In Progress
  - at: '2026-12-26T22:01:23Z'
    checked: {ac: [1, 2, 3, 6]}
  - at: '2026-12-26T23:00:08Z'
    checked: {ac: [4, 5, 7, 8, 9]}
  - at: '2026-12-27T07:55:17Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The operator decides per item how much tada involves them. The mode says where the one pipeline waits, and never which checks apply. The interaction happens on the item until there is a pull request, and on the pull request afterwards.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The release sets the mode for one item, many or an epic, with a default per repository
- [x] #2 In plan and manual the run waits after the plan without a sandbox or a place among the runs, and goes on with the plan and the answers
- [x] #3 The mode can change during a run and counts from the next waiting point; only a person changes it towards fewer stops
- [x] #4 One page lists plans, questions and changes that wait; a person answers, corrects, says go and changes the mode there
- [x] #5 An assistant can read the thread of an item and write an answer, and cannot say go
- [x] #6 The same change passes the same gates in all three modes, shown in a test
- [x] #7 The page shows quick decisions (requests, questions, plans, changes) apart from items for a person
- [x] #8 For a request, the page says in the words of tada what a yes does, and shows the text of an agent as such
- [x] #9 A question of a run is answered on this page, with the plan and the item next to it
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Agreed with the owner on 2026-12-26: two pull requests, one after the other.

PULL REQUEST 1: the modes (criteria 1, 2, 3, 6)
1. Migration: runs.mode (auto, plan, manual) replaces runs.waits, and runs.without_approval follows from it, so that the key of promotions stays. An older run with an approval becomes manual, so none gets fewer stops. backlogs.default_mode, auto at first.
2. auto waits nowhere, plan after the plan, manual also at each question and for the approval in tada. The code that waits exists (21.15 [Clarification loop]) and only reads the mode.
3. The release takes a mode for each item, or the default of the repository. tada start takes --mode in place of --wait and --without-approval.
4. All modes work in every repository. Without the permission of the owner, or if something needs a person, the change of an auto or plan run waits for the approval at the end.
5. One call changes the mode of items, also of those whose run works. Only a person with the right to release changes it towards fewer stops; an assistant and the command line only towards more. auto lets a run go on that waits for a yes to its plan. A finished change that waits for its approval keeps its mode.
6. Pages: mode at the release, on the item and on the run. Command line: item mode, start --mode, default in the settings of the backlog.
7. Test for criterion 6: the same change through the real worker in all three modes, with the same gates and outcomes on the same tree.
8. Docs, diagrams, notes in ADR-0040, threat model.

PULL REQUEST 2: the page Waiting for me (criteria 4, 5, 7, 8, 9)
1. One call in OverviewService for all repositories: runs that wait with plan and questions, open requests, changes without a decision, and apart from them the items for a person.
2. The page: answer, correct, go, change the mode, also for several plans at once after one question. For a request, tada says what a yes does, and marks the text of an agent.
3. The same form on the page of the run. MCP: read the thread and write an answer.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: the answers to questions of a run came from 21.21 [UI for intake], which is archived.

2026-12-25, from 21.16 [Acceptance traceability]: give the mode of a run to the approval in Change.mode (internal/promotion/criteria.go), which says manual for every change today. toConfirm and the text on the pull request follow it already for auto and plan.

2026-12-26, pull request 1, the modes. Evidence:
- Criterion 1: TestReleaseMode and TestRelease (make backlog-test): the mode for one item, for all of a release and for the items of an epic, and the default of the repository.
- Criterion 2: TestWaits (make bugfix-test): the run waits without a sandbox and without a place, and goes on with its plan and the answers.
- Criterion 3: TestChangeMode (make backlog-test) and TestWaitsDuringTheWork (make bugfix-test): a change counts from the next waiting point, and an assistant, tada item mode and an agent are refused fewer stops.
- Criterion 6: TestSameGatesInEachMode (make bugfix-test): the same change in the three modes, and with a change from plan to auto on the way, has the same gate results and the same tree.

TASK-44 broke TestMaliciousBacklog and TestMaliciousRework on main: an answer of a tool has no line break at its end any more, and the script of the hostile agent counted lines. What tada stored and refused was right. The same two tests fail on main at 1213f9a, and the script counts answers now.

make check passed on cea73b0: all suites that the change needs. Not run: kind-e2e and kill-test, which are recommended (reasons in pull request 172).

2026-12-27, pull request 2, the page Waiting for me. Evidence:
- Criteria 4, 7, 8 and 9: waiting.test.tsx (make web-test) for the page, TestWaitingList (make overview-test) for what is on it. Seen in a browser on the local stack with fake agents: a question with the item and the plan next to it was answered, and a plan got its Go. Both runs went on.
- Criterion 5: TestWaiting and the tests of tada mcp (make backlog-test): an assistant lists what waits, reads the run and passes on an answer, the run goes on, and the history names the assistant and its person. A yes to a plan is refused for it.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Whoever releases an item sets where tada stops for a person: auto, plan or manual, with a default for each repository, and can change it while the run works. The gates are the same in all three modes. The page Waiting for me has all questions, plans, requests and changes that wait in all repositories, and apart from them the items for a person. A person answers and says go there, and an assistant can pass on the answer to a question. Pull requests 172 and 175.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-26T19:48:30Z by @claude

> One pull request or several?

Answered 2026-12-26T19:48:31Z by @martin

> Two, one after the other: the modes, then the page.

### Q2

Asked 2026-12-26T19:48:32Z by @claude

> What do auto and plan do in a repository without the permission to work without an approval?

Answered 2026-12-26T19:48:33Z by @martin

> They work everywhere. Without the permission, the change waits for the approval in tada at the end. The default is auto in every repository. This differs from ADR-0040, which gets a note.

### Q3

Asked 2026-12-26T19:48:34Z by @claude

> For pull request 2: may an answer that an assistant relays let the run go on? The owner wants a way through MCP or the API for an assistant of an operator to relay an answer, next to the page (2026-12-26). Criterion 5 lets it write the answer and not say go. Open: whether a relayed answer to a question lets the run go on without a click of the person, and whether tada answer stays.

Answered 2026-12-26T21:21:32Z by @martin

> Yes for an answer to a question: the run goes on at once, without a click of the person. A yes to a plan and to a change stays only for the person. Settled with it: tada answer stays on the command line, because a server can be without pages, and it refuses a yes to a plan with the token of an assistant.

### Q4

Asked 2026-12-26T19:48:35Z by @claude

> Can a mode change replace an approval that a finished change waits for?

Answered 2026-12-26T19:48:36Z by @claude

> No. The mode counts from the next waiting point, and this one is reached. A person approves or rejects.

### Q5

Asked 2026-12-26T19:48:37Z by @claude

> What happens to a run that waits for an answer to a question when its mode becomes auto?

Answered 2026-12-26T19:48:38Z by @claude

> It still waits for the answer: a mode cannot answer. After that it waits nowhere.
<!-- SECTION:QUESTIONS:END -->
