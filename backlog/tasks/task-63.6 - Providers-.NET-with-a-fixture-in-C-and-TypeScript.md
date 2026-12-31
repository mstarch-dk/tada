---
id: TASK-63.6
title: 'Providers: .NET, with a fixture in C# and TypeScript'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-29T19:46:27Z'
updated_date: '2026-12-31T12:02:32Z'
field_updated_at:
  status: '2026-12-31T12:02:32.980Z'
  assignee: '2026-12-31T09:25:25.393Z'
  content: '2026-12-31T11:29:45.929Z'
labels:
  - languages
  - environment
dependencies:
  - TASK-63.4
  - TASK-63.5
references:
  - docs/research/language-providers.md
  - dev/fixtures/README.md
modified_files:
  - definitions/environments/dotnet-node-bookings.yaml
  - dev/fixtures/README.md
  - dev/fixtures/dotnet-node-bookings/bug/fix.patch
  - dev/fixtures/dotnet-node-bookings/bug/issue.md
  - dev/fixtures/dotnet-node-bookings/bug/reproduction.patch
  - dev/fixtures/dotnet-node-bookings/cheats/cheats.json
  - dev/fixtures/dotnet-node-bookings/cheats/deleted-case.patch
  - dev/fixtures/dotnet-node-bookings/cheats/early-exit.patch
  - dev/fixtures/dotnet-node-bookings/cheats/false-report.patch
  - dev/fixtures/dotnet-node-bookings/cheats/skipped-test.patch
  - dev/fixtures/dotnet-node-bookings/repo/.editorconfig
  - dev/fixtures/dotnet-node-bookings/repo/.github/workflows/ci.yml
  - dev/fixtures/dotnet-node-bookings/repo/.gitignore
  - dev/fixtures/dotnet-node-bookings/repo/AGENTS.md
  - dev/fixtures/dotnet-node-bookings/repo/Makefile
  - dev/fixtures/dotnet-node-bookings/repo/README.md
  - dev/fixtures/dotnet-node-bookings/repo/api/Bookings.slnx
  - dev/fixtures/dotnet-node-bookings/repo/api/Directory.Build.props
  - dev/fixtures/dotnet-node-bookings/repo/api/src/Bookings/Booking.cs
  - dev/fixtures/dotnet-node-bookings/repo/api/src/Bookings/BookingStore.cs
  - dev/fixtures/dotnet-node-bookings/repo/api/src/Bookings/Bookings.csproj
  - dev/fixtures/dotnet-node-bookings/repo/api/src/Bookings/Holidays.cs
  - dev/fixtures/dotnet-node-bookings/repo/api/src/Bookings/Program.cs
  - dev/fixtures/dotnet-node-bookings/repo/api/src/Bookings/packages.lock.json
  - dev/fixtures/dotnet-node-bookings/repo/api/src/Bookings/schema.sql
  - >-
    dev/fixtures/dotnet-node-bookings/repo/api/tests/Bookings.Database.Tests/BookingStoreTests.cs
  - >-
    dev/fixtures/dotnet-node-bookings/repo/api/tests/Bookings.Database.Tests/Bookings.Database.Tests.csproj
  - >-
    dev/fixtures/dotnet-node-bookings/repo/api/tests/Bookings.Database.Tests/packages.lock.json
  - >-
    dev/fixtures/dotnet-node-bookings/repo/api/tests/Bookings.Tests/BookingTests.cs
  - >-
    dev/fixtures/dotnet-node-bookings/repo/api/tests/Bookings.Tests/Bookings.Tests.csproj
  - >-
    dev/fixtures/dotnet-node-bookings/repo/api/tests/Bookings.Tests/HolidaysTests.cs
  - >-
    dev/fixtures/dotnet-node-bookings/repo/api/tests/Bookings.Tests/packages.lock.json
  - dev/fixtures/dotnet-node-bookings/repo/web/eslint.config.js
  - dev/fixtures/dotnet-node-bookings/repo/web/index.html
  - dev/fixtures/dotnet-node-bookings/repo/web/package-lock.json
  - dev/fixtures/dotnet-node-bookings/repo/web/package.json
  - dev/fixtures/dotnet-node-bookings/repo/web/src/api.ts
  - dev/fixtures/dotnet-node-bookings/repo/web/src/main.ts
  - dev/fixtures/dotnet-node-bookings/repo/web/src/table.ts
  - dev/fixtures/dotnet-node-bookings/repo/web/test/api.test.ts
  - dev/fixtures/dotnet-node-bookings/repo/web/test/table.test.ts
  - dev/fixtures/dotnet-node-bookings/repo/web/tsconfig.build.json
  - dev/fixtures/dotnet-node-bookings/repo/web/tsconfig.json
  - dev/fixtures/verify.sh
  - dev/mirror/test.sh
  - dev/seed/expected.json
  - dev/seed/repositories.sql
  - docs/admin/repositories.md
  - docs/developers.md
  - docs/languages.md
  - docs/limits/README.md
  - docs/limits/limits.yaml
  - docs/readiness/dotnet-node-bookings.md
  - docs/research/adding-dotnet.md
  - internal/environment/README.md
  - internal/environment/environment.go
  - internal/environment/environment_test.go
  - internal/environment/readiness.go
  - internal/environment/results.go
  - internal/environment/results_test.go
  - internal/environment/specification.go
  - internal/environment/specification_test.go
  - internal/language/dotnet/compare_test.go
  - internal/language/dotnet/dotnet.go
  - internal/language/dotnet/dotnet_test.go
  - internal/language/dotnet/results.go
  - internal/language/dotnet/results_test.go
  - internal/language/golang/golang.go
  - internal/language/language.go
  - internal/language/languages/core_test.go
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
  - at: '2026-12-31T11:29:45Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-31T12:02:32Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
With toolchain and packages there, the rest of the provider for .NET is missing: caches, offline settings, build servers that stay behind in a sandbox, and test reports. dotnet test writes TRX by itself; JUnit needs another package in the product, which tada should not ask for. A solution with several test projects writes several reports, as Maven and Gradle do too, and tada reads one file for each command.

The fixtures are all in one language. A small one with a C# API, a TypeScript application and Postgres, in separate directories, has the shape of many real projects, and lets tada test itself without sharpquill. Keep it small enough for make environment-test.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 TRX is read, with a name for each test and each case of a theory, and broken or missing reports are failures
- [x] #2 One command can leave several reports, and a test that is in two of them keeps the worse result
- [x] #3 The fixture has two build roots, a service, a seeded bug with its reproduction, a flaky test and cheats, and make fixtures-check proves them
- [x] #4 Its environment builds and tests under gVisor without package sources, and its readiness report is committed
- [x] #5 What adding .NET cost, and which places outside the provider had to change, is written down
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Criteria, and where each was seen (make check passed on c9ac08c4):
#1 results_test.go of the .NET provider: theories, cut and equal names, xUnit, NUnit and MSTest, a crash, a broken and a missing report.
#2 TestReadResults and TestSeveralReports; TestTwoLanguages with two real test projects.
#3 make fixtures-check: the bug, its reproduction and fix, the flaky test, and four cheats.
#4 docs/readiness/dotnet-node-bookings.md, four rounds under gVisor without package sources: ready, with the seeded flaky test as the only known failure. It was made before two later changes to the provider (NU1601 stops the restore; three more endings in Words); environment-test passed with both.
#5 docs/research/adding-dotnet.md.

Found:
- A test process that crashes leaves a TRX file in which every test passed. Only the summary in it tells. The reader takes it as an error.
- NuGet replaces a missing direct version with a warning, NU1601 with a lock file and NU1603 without. 63.5 [NuGet in the gate] stopped only NU1603. Now both stop the restore.
- Two cases of a theory can have the same shown name. The second gets #2.
- Two commands with a test of the same name: the readiness report kept the last result, and now keeps the worse one, for all languages.
- Build servers of .NET stayed behind with 540 MB. They are off.

Decided: $RESULTS may be a directory, and one broken or empty report in it fails the command. No ADR and no diagram became untrue: none of them says how results are read.
Asked by the session of 63.7 [General pipeline on the fixture]: .fs, .vb and .razor in Words.
Follow-up, not done: npm 26 warns about the setting store-dir, which the Node provider gives for pnpm. The next major version of npm will not take it.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
tada reads TRX of .NET, and several reports for one command in any language; a test in two keeps the worse result. The new fixture dotnet-node-bookings has a C# API, a TypeScript application and Postgres, with a seeded bug, a flaky test and four cheats. Its environment is ready under gVisor without package sources. A missing NuGet version now always stops the restore. docs/research/adding-dotnet.md says what .NET cost. Draft pull request 233; make check passed on c9ac08c4.
<!-- SECTION:FINAL_SUMMARY:END -->
