---
id: TASK-63.2
title: 'Providers: a file that tada cannot read never passes in silence'
status: To Do
assignee: []
created_date: '2026-12-29T19:46:18Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
ADR-0044 says that what tada cannot read, it does not pass. That holds only for names in the list of internal/gates/packages. Tried on 2026-12-29: a changed .csproj, Directory.Packages.props, Cargo.toml or composer.json is not seen by the gate dependencies, so a new package would go through without a word. nuget.config, *.runsettings, global.json and .editorconfig are not protected. MSBuild files can run commands during a build, and the approver is not told. R5 knows no cryptography in C#.

No environment uses these ecosystems, so nothing is exposed today. It has to be closed before the mirror serves NuGet (63.5), and it does not need the contract for providers.

New protected paths need make codeowners, and the rules on Forgejo and the CODEOWNERS of the products on the pilot must be set again after its next update, or an alert fires.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A changed file that names packages of an ecosystem without a reader fails dependencies and is named, at least for .NET, Rust, PHP, Ruby, Java, Swift, Dart and Elixir
- [ ] #2 Files that say where NuGet gets packages, and settings of tests, analyzers and the SDK of .NET, are protected or named to the approver, with a reason for each choice
- [ ] #3 MSBuild files are named to the approver as files that can change what the gates run
- [ ] #4 R5 finds the common libraries for cryptography and login in C#
- [ ] #5 Each of these has a seeded cheat that a test stops
<!-- AC:END -->
