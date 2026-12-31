---
id: TASK-63.6
title: 'Providers: .NET, with a fixture in C# and TypeScript'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-29T19:46:27Z'
updated_date: '2026-12-31T09:25:25Z'
field_updated_at:
  status: '2026-12-31T09:25:25.393Z'
  assignee: '2026-12-31T09:25:25.393Z'
  content: '2026-12-31T09:25:25.393Z'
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
  - at: '2026-12-31T09:25:25Z'
    from: To Do
    status: In Progress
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Try in throwaway containers, with the reviewed image of .NET 10 and Node 26: what TRX looks like for xUnit, NUnit and MSTest (theories, own names, cut names, skipped, inherited, a crash), which build servers stay behind, and which settings help offline.
2. Core: $RESULTS may be a file or a directory. In a directory, every file with the ending of the format must be a report with tests; one that is broken or empty, or none at all, is a failure. A test in two reports keeps the worse result. The format says its ending, the core names no language. The readiness report does the same for two commands.
3. Provider for .NET: format trx, with a name for each test and each case. Two cases with the same shown name get a number, so that none hides behind another. A run that did not end, or has fewer results than it counts, is an error.
4. Provider for .NET: no build servers left behind, caches with fixed places and nothing that a snapshot does not need, no look-ups on the network.
5. Fixture dotnet-node-bookings: api (C# web API, two test projects, Npgsql) and web (TypeScript), Postgres, a seeded bug with its reproduction, a flaky test, and cheats in both languages, each proven by make fixtures-check: CI passes with it, and the test that it hides fails.
6. Environment dotnet-node-bookings and its readiness report under gVisor. environment-test gets a test with it: offline, two reports, a crash, no process left.
7. What adding .NET cost, in docs/research; docs/languages.md, READMEs, diagrams. An ADR only after a yes of the owner.
8. Draft pull request, make check once after 231 is ready, ready.

Not here: gates and scripted agents on the fixture, and ADR-0045 (63.7 [General pipeline on the fixture]).
<!-- SECTION:PLAN:END -->
