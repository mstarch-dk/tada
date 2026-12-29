---
id: TASK-63
title: >-
  tada works on any kind of project: language providers, proven with sharpquill
  (epic)
status: To Do
assignee: []
created_date: '2026-12-29T19:45:27Z'
labels:
  - epic
  - languages
dependencies: []
references:
  - docs/research/language-providers.md
  - >-
    docs/adr/0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md
  - docs/adr/0022-environment-snapshots-are-images-with-one-unopened-archive.md
  - docs/adr/0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md
  - >-
    docs/adr/0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md
  - https://github.com/mstarch-dk/sharpquill
priority: high
type: feature
ordinal: 165000
workflow_history:
  - at: '2026-12-29T19:45:27Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The general pipeline of TASK-21 [General pipeline] should work on any project. What tada knows about Go, Python and Node is spread over about ten places, and for other languages some gates are green without having looked. The owner wants a proof with a project that is different: sharpquill, with C#, two Nuxt applications and Postgres. TASK-49 [tada on its own repository] is the other proof. Sharpquill is an example: each task is for any project of its kind.

docs/research/language-providers.md has the findings with their places in the code, and the proposal: a core that names no language, a provider for each ecosystem, and the environment file of each repository.

Decided by the owner on 2026-12-29:
- Providers are Go code in tada, compiled in.
- The proof is two changes by tada that are merged in sharpquill, one in C# and one in the Nuxt applications.
- The gate test_integrity is not copied to more languages. The draft epic "Cross-language test integrity" describes that for later.

Start rule: the sub-tasks up to the environment of sharpquill need no pilot and no real model, and may start now. Connecting sharpquill and the changes there need a yes of the owner for each action. TASK-12.21 [First real bug fix] does not wait for this epic: the largest gap of tada is use.

For whoever works on these tasks:
- An ADR changes only after the owner has accepted the text, in the same pull request as the code.
- The refactoring of the providers touches most of internal/gates and internal/environment. Merge these tasks one at a time.

Not in this epic: finding out the language of a repository, plugins from outside, private registries, new types of work, and environments that come from outside the binary, which is DRAFT-5 [Connect a repository].
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The core of tada names no language, and a test shows it
- [ ] #2 A repository with C# and TypeScript goes through the general pipeline with scripted agents, for all four types of work, and seeded cheats are stopped
- [ ] #3 Two changes by tada are merged in sharpquill, one in C# and one in the Nuxt applications
- [ ] #4 What fitted only Go, Python or market-radar is corrected or has a task
- [ ] #5 One consolidated test on main after the last sub-task that changes code has passed
<!-- AC:END -->
