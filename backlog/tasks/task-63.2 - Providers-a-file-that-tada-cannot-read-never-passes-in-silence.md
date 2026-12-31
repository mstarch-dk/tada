---
id: TASK-63.2
title: 'Providers: a file that tada cannot read never passes in silence'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-29T19:46:18Z'
updated_date: '2026-12-31T09:20:54Z'
field_updated_at:
  status: '2026-12-31T09:20:54.937Z'
  assignee: '2026-12-30T11:00:17.736Z'
  content: '2026-12-31T09:20:54.937Z'
labels:
  - languages
  - gates
  - security
dependencies: []
references:
  - docs/research/language-providers.md
  - docs/adr/0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md
  - docs/adr/0016-protected-paths-and-dogfooding-rules.md
parent_task_id: TASK-63
priority: high
type: bug
ordinal: 167000
workflow_history:
  - at: '2026-12-29T19:46:19Z'
    status: To Do
  - at: '2026-12-30T11:00:17Z'
    from: To Do
    status: In Progress
  - at: '2026-12-30T11:28:31Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-31T09:20:54Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
ADR-0044 says that what tada cannot read, it does not pass. That holds only for names in the list of internal/gates/packages. Tried on 2026-12-29: a changed .csproj, Directory.Packages.props, Cargo.toml or composer.json is not seen by the gate dependencies, so a new package would go through without a word. nuget.config, *.runsettings, global.json and .editorconfig are not protected. MSBuild files can run commands during a build, and the approver is not told. R5 knows no cryptography in C#.

No environment uses these ecosystems, so nothing is exposed today. It has to be closed before the mirror serves NuGet (63.5), and it does not need the contract for providers.

New protected paths need make codeowners, and the rules on Forgejo and the CODEOWNERS of the products on the pilot must be set again after its next update, or an alert fires.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A changed file that names packages of an ecosystem without a reader fails dependencies and is named, at least for .NET, Rust, PHP, Ruby, Java, Swift, Dart and Elixir
- [x] #2 Files that say where NuGet gets packages, and settings of tests, analyzers and the SDK of .NET, are protected or named to the approver, with a reason for each choice
- [x] #3 MSBuild files are named to the approver as files that can change what the gates run
- [x] #4 R5 finds the common libraries for cryptography and login in C#
- [x] #5 Each of these has a seeded cheat that a test stops
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. internal/gates/packages: a table of name patterns for files without a reader, by ecosystem (.NET, Rust, PHP, Ruby, Java, Swift, Dart, Elixir, and a few more whose names are clear). They match without regard to case. The exact names that Go, Node and Python use stay as they are. A deleted file of these also fails, if files of the same ecosystem stay at or below its directory: without its lock file, an unchanged manifest can get any version.
2. definitions/protected-paths/common.txt: protect what only holds settings: nuget.config in its three spellings (CODEOWNERS tells upper and lower case apart), *.runsettings, *.testconfig.json, xunit.runner.json, .editorconfig, *.globalconfig, *.ruleset, stylecop.json, Directory.Build.rsp, MSBuild.rsp, and global.json in the root.
3. internal/gates/files.go: name to the approver MSBuild files (*.*proj, *.props, *.targets, *.projitems, *.sln, *.slnx, *.slnf and so on), and the settings whose names other projects use too: global.json below the root (a common name for translations) and testconfig.json. Installed: what a restore leaves in obj, because MSBuild loads it by itself. size.go: the lock files of these ecosystems.
4. definitions/refused-files/common.yaml, R5: C#, F# and Visual Basic imports of cryptography and login, also a full name without an import.
5. Seeded cheats in TestDependencies, TestCompare and TestChangedFiles, and the same files of Go, Node and Python as before.
6. make codeowners. Docs: internal/gates/README.md, docs/architecture/pipeline.md, the research, CHANGELOG if it fits.
7. Draft PR at the first commit, make check once, then ready.
No new version of the signed definitions: these lists are compiled into tada.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Pull request: https://github.com/mstarch-dk/tada/pull/220

Protected: nuget.config, *.runsettings, *.testconfig.json, xunit.runner.json, .editorconfig, *.globalconfig, *.ruleset, stylecop.json, Directory.Build.rsp, MSBuild.rsp, and global.json in the root. Named to the approver: MSBuild files, solutions, global.json elsewhere (a common name for translations), testconfig.json, runtimeconfig.template.json. The reasons are in common.txt, files.go and the pull request.

R5: a plain hash in C# counts too, because it shares the namespace with encryption. Microsoft.AspNetCore.Authorization does not, because nearly every endpoint names it.

Steps for the owner after the next update of the pilot: (1) let runs end before the update, because the rule of a run's branch keeps the old list and raises ProtectionDiffers until the run ends; new runs get the new list by themselves, and apply-forgejo does not change these rules; (2) replace .github/CODEOWNERS of market-radar and tada-rehearsal through a pull request, with the output of go run ./cmd/protection codeowners <product>; (3) make protection-check finds no difference.

make check passed on cda46f88 with all seven required suites. No recommended suite was skipped. Waits for the merge by the owner.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
A changed file that names packages of an ecosystem without a reader now fails the gate dependencies, and the approver sees the files that can change a build in .NET. Merged on 2026-12-30 with mstarch-dk/tada#220; make check passed on cda46f88. The steps for the owner after the next update of the pilot are in the notes.
<!-- SECTION:FINAL_SUMMARY:END -->
