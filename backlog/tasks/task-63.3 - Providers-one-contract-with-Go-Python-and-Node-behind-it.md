---
id: TASK-63.3
title: 'Providers: one contract, with Go, Python and Node behind it'
status: To Do
assignee: []
created_date: '2026-12-29T19:46:19Z'
labels:
  - languages
  - gates
  - environment
dependencies:
  - TASK-63.1
  - TASK-63.2
references:
  - docs/research/language-providers.md
  - >-
    docs/adr/0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md
parent_task_id: TASK-63
priority: high
type: feature
ordinal: 168000
workflow_history:
  - at: '2026-12-29T19:46:21Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
What tada knows about a language is in fixed lists and in ifs for Go or Python, in internal/environment, internal/gates, internal/backlog and definitions. Adding one means finding all these places, and one that is forgotten is a gap. The owner decided on 2026-12-29 that a provider is Go code, compiled in.

Things to respect:
- A provider does not build or lint by itself. The commands stay in the environment file, because they differ between repositories in the same language.
- The lists of risky files of all providers count in every repository, so that nothing depends on a guess of the language.
- An ability can be missing, such as reading tests, and then the result of the gate says so.
- Two readers of tests exist, for Go and Python. They move behind the contract as they are, and get no new features.
- dev/seed/lib.sh and CODEOWNERS read definitions/protected-paths/common.txt, so that list may have to stay a file.

This moves code and changes no result. Split it if one pull request gets too large to review.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The owner has accepted an ADR about the core, the providers and the environment of a repository
- [ ] #2 Go, Python and Node each have a provider, and every gate gives the same results as before on the fixtures, the cheats and the replay set
- [ ] #3 A test fails if the core names a language, a package manager or one of their files
- [ ] #4 A provider without an ability leads to a visible not checked or to a failure, shown by a test with a made-up provider
- [ ] #5 Providers are protected paths
- [ ] #6 A page for developers says how to add a language, and the architecture diagrams are right
<!-- AC:END -->
