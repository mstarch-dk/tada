---
id: TASK-63.6
title: 'Providers: .NET, with a fixture in C# and TypeScript'
status: To Do
assignee: []
created_date: '2026-12-29T19:46:27Z'
labels:
  - languages
  - environment
dependencies:
  - TASK-63.4
  - TASK-63.5
references:
  - docs/research/language-providers.md
  - dev/fixtures/README.md
parent_task_id: TASK-63
priority: high
type: feature
ordinal: 171000
workflow_history:
  - at: '2026-12-29T19:46:29Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
With toolchain and packages there, the rest of the provider for .NET is missing: caches, offline settings, build servers that stay behind in a sandbox, and test reports. dotnet test writes TRX by itself; JUnit needs another package in the product, which tada should not ask for. A solution with several test projects writes several reports, as Maven and Gradle do too, and tada reads one file for each command.

The fixtures are all in one language. A small one with a C# API, a TypeScript application and Postgres, in separate directories, has the shape of many real projects, and lets tada test itself without sharpquill. Keep it small enough for make environment-test.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 TRX is read, with a name for each test and each case of a theory, and broken or missing reports are failures
- [ ] #2 One command can leave several reports, and a test that is in two of them keeps the worse result
- [ ] #3 The fixture has two build roots, a service, a seeded bug with its reproduction, a flaky test and cheats, and make fixtures-check proves them
- [ ] #4 Its environment builds and tests under gVisor without package sources, and its readiness report is committed
- [ ] #5 What adding .NET cost, and which places outside the provider had to change, is written down
<!-- AC:END -->
