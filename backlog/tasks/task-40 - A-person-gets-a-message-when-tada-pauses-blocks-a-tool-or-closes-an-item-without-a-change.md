---
id: TASK-40
title: >-
  A person gets a message when tada pauses, blocks a tool or closes an item
  without a change
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-26T11:02:28Z'
updated_date: '2026-12-27T10:44:06Z'
field_updated_at:
  status: '2026-12-27T08:44:36.954Z'
  assignee: '2026-12-27T08:44:36.954Z'
  content: '2026-12-27T10:44:06.479Z'
labels:
  - security
  - observability
dependencies: []
references:
  - docs/threat-model.md
modified_files:
  - cmd/orchestrator-worker/control.go
  - cmd/tada/mcp.go
  - db/queries/overview.sql
  - db/queries/run_controls.sql
  - db/queries/tools.sql
  - deploy/pilot/README.md
  - deploy/pilot/platform/attention.sh
  - deploy/pilot/platform/config/alerts-test.yaml
  - deploy/pilot/platform/config/alerts.yaml
  - deploy/pilot/platform/setup.sh
  - deploy/pilot/test/run.sh
  - docs/admin/alerts.md
  - docs/architecture/deployment.md
  - docs/architecture/pipeline.md
  - docs/architecture/services.md
  - docs/guide/runs.md
  - docs/runbooks/stop-runs.md
  - docs/runbooks/update-pilot.md
  - docs/threat-model.md
  - internal/auth/assistants_test.go
  - internal/auth/auth_test.go
  - internal/auth/check.go
  - internal/auth/roles.go
  - internal/backlog/settle_test.go
  - internal/gen/db/overview.sql.go
  - internal/gen/db/run_controls.sql.go
  - internal/gen/db/tools.sql.go
  - internal/gen/proto/tada/v1/overview.pb.go
  - internal/gen/proto/tada/v1/tadav1connect/overview.connect.go
  - internal/mcpgateway/mcp_test.go
  - internal/overview/README.md
  - internal/overview/database_test.go
  - internal/overview/overview.go
  - internal/runcontrol/attention.go
  - internal/runcontrol/database_test.go
  - internal/runcontrol/runcontrol.go
  - proto/tada/v1/overview.proto
  - web/src/gen/tada/v1/overview_pb.ts
  - web/src/waiting.test.tsx
  - web/src/waiting.tsx
priority: medium
type: feature
ordinal: 126000
workflow_history:
  - at: '2026-12-26T11:02:28Z'
    status: To Do
  - at: '2026-12-27T08:44:36Z'
    from: To Do
    status: In Progress
  - at: '2026-12-27T10:44:06Z'
    checked: {ac: [2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Threats T05, T19 and T29. Three things that need a person today only leave an entry: a pause after failures or an unusual cost, a tool that is blocked because its description changed, and an item that tada declined because the agent said that nothing has to be done. Whoever does not look at tada status or the audit log learns it late or never. The pilot already mails alerts about its servers. TASK-30.3 [Drafts and the overview of a night] lists what happened in a night, but sends nothing.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 On the pilot, a mail tells of a pause with its reason and how to end it, and of a tool that was blocked
- [x] #2 An item that was declined because of nothing to do is shown to the person who released it or started its run
- [x] #3 No text of an agent or a stranger is in a mail
- [x] #4 Each of the three has a test, and docs/admin/alerts.md describes the new alerts
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. A pause that tada makes itself stores its kind (failures or cost) in its entry of the audit log, next to the text.
2. orchestrator-worker attention prints metrics for Prometheus: paused repositories with the kind, and how many approved tools of each MCP server are blocked because the server changed them. Never a reason, a name of a tool or another text of an agent or a stranger. A timer on the platform server runs it every 2 minutes, like tada-audit and tada-github.
3. Alerts RepositoryPaused, ToolBlocked and AttentionUnknown, with fixed sentences, sent by the Alertmanager that is there. Tests of the rules, and a step of the rehearsal in containers.
4. ListWaiting also returns the items of the caller that an agent ended with nothing to do. The page Waiting for me shows them, with a button Agreed. The click is an entry of the audit log. An item that somebody opens again leaves the list. No migration.
5. Tests: runcontrol-test, overview-test, web, promtool, pilot-test. Docs: alerts.md, threat model, stop-runs, guide, architecture.
6. The roll-out on the pilot is a separate step of the owner.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Pull request: https://github.com/mstarch-dk/tada/pull/178

Evidence. Criterion 2: TestClosedItems (overview-test), TestSettle (backlog-test) and waiting.test.tsx (web-test). Criterion 3: TestAttention (runcontrol-test), the rule tests of promtool, and the rehearsal in containers, which puts text of others into the reason of a pause and the name of a tool and does not find it in what Alertmanager gets. Criterion 4: these tests, TestPinning (mcp-test), and docs/admin/alerts.md.

make check: the first run on bb3d9ee passed all required suites except pilot-test. There a made-up repository of the new rehearsal step broke the later step for GitHub. After a fix of the test script, the full pilot-test passed on 5df3365. kill-test was only recommended and did not run.

Criterion 1 is open: only the pilot can show it. The roll-out needs the yes of the owner (docs/runbooks/update-pilot.md). The pilot has no MCP servers yet, so a mail about a blocked tool cannot come there before it has some.
<!-- SECTION:NOTES:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-27T08:44:38Z by @claude

> How does an item that was closed without a change leave the page Waiting for me?

Answered 2026-12-27T08:44:39Z by @martin

> With the button Agreed of the person who released it or started its run, or when somebody opens the item again. Nothing disappears by time.

### Q2

Asked 2026-12-27T08:44:41Z by @claude

> Which pauses send a mail?

Answered 2026-12-27T08:44:42Z by @martin

> Only those that tada makes itself, after failures or an unusual cost. Whoever pauses something knows it already.

### Q3

Asked 2026-12-27T08:44:43Z by @claude

> What does a mail say, if it may have no text of an agent or a stranger?

Answered 2026-12-27T08:44:45Z by @claude

> Fixed sentences with the repository, the kind of the pause, and the name of the MCP server and the number of its tools. The stored reason of a pause can quote the end of a run, and the operator of an MCP server chooses the names of its tools, which can look like a web address. So both stay in tada status and tada tools, and the mail names these commands.

### Q4

Asked 2026-12-27T08:44:46Z by @claude

> Does a tool that its server withdrew count as blocked?

Answered 2026-12-27T08:44:48Z by @claude

> Yes. A tool with a new name, or with a definition that cannot be read, looks withdrawn, and runs lose it in the same way. An approval of the new definition or tada tools block ends the alert. A tool that a person blocked raises none.

### Q5

Asked 2026-12-27T08:44:49Z by @claude

> Can an assistant agree for its person?

Answered 2026-12-27T08:44:51Z by @claude

> No. It sees the list, and only the person can click. Else a misled assistant could hide what an agent closed.
<!-- SECTION:QUESTIONS:END -->
