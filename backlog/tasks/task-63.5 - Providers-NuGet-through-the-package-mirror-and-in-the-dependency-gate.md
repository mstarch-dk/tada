---
id: TASK-63.5
title: 'Providers: NuGet through the package mirror and in the dependency gate'
status: To Do
assignee: []
created_date: '2026-12-29T19:46:24Z'
updated_date: '2026-12-29T19:46:52Z'
field_updated_at:
  content: '2026-12-29T19:46:52.237Z'
labels:
  - languages
  - gates
  - security
dependencies:
  - TASK-63.2
  - TASK-63.3
references:
  - docs/research/language-providers.md
  - >-
    docs/adr/0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md
  - docs/adr/0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md
parent_task_id: TASK-63
priority: high
type: feature
ordinal: 170000
workflow_history:
  - at: '2026-12-29T19:46:27Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A sandbox has no internet, and the mirror knows Go, npm and PyPI. Without NuGet no .NET project installs. deps.dev has dates, licences and advisories for NuGet, tried on 2026-12-29 with two packages, so the gate needs no new source of facts.

The index of NuGet names addresses on another host, which the mirror has to replace, as it does for PyPI. The mirror must not serve NuGet before 63.2 is merged. In a .csproj, a version means "at least this one", and indirect packages are nowhere to be seen without a lock file.

An item that names nuget.org gets a warning today from internal/backlog/foresee.go, which becomes wrong.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The owner has accepted the changes of ADR-0021 and ADR-0044
- [ ] #2 dotnet restore and dotnet tool restore work through the mirror, and make mirror-test shows that no other host and nothing of the request goes on
- [ ] #3 Without the right to pull, a restore uses only what the snapshot has
- [ ] #4 dependencies reads project files, central versions, the list of local tools and packages.lock.json, and checks age, licence, source and vulnerabilities as for the other ecosystems
- [ ] #5 Seeded cheats are stopped: a made-up package, one with a refused licence, one from another source, and a version that no file fixes
<!-- AC:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-29T19:46:52Z by @claude

> Sharpquill has no NuGet lock files, so nobody sees which indirect packages a change brings. May the gate ask for packages.lock.json when a change touches packages? Recommended: yes, and sharpquill gets lock files in a pull request of its own that the owner merges. Otherwise only the direct packages are checked, and the result says so.
<!-- SECTION:QUESTIONS:END -->
