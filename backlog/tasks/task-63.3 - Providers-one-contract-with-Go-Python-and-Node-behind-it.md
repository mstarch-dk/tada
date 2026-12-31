---
id: TASK-63.3
title: 'Providers: one contract, with Go, Python and Node behind it'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-29T19:46:19Z'
updated_date: '2026-12-31T09:20:56Z'
field_updated_at:
  status: '2026-12-31T09:20:56.795Z'
  assignee: '2026-12-30T11:57:10.759Z'
  content: '2026-12-31T09:20:56.795Z'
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
  - at: '2026-12-30T11:57:10Z'
    from: To Do
    status: In Progress
  - at: '2026-12-30T14:32:58Z'
    checked: {ac: [1]}
  - at: '2026-12-30T20:43:35Z'
    checked: {ac: [2, 3, 4, 5, 6]}
  - at: '2026-12-31T09:20:56Z'
    from: In Progress
    status: Done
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
- [x] #1 The owner has accepted an ADR about the core, the providers and the environment of a repository
- [x] #2 Go, Python and Node each have a provider, and every gate gives the same results as before on the fixtures, the cheats and the replay set
- [x] #3 A test fails if the core names a language, a package manager or one of their files
- [x] #4 A provider without an ability leads to a visible not checked or to a failure, shown by a test with a made-up provider
- [x] #5 Providers are protected paths
- [x] #6 A page for developers says how to add a language, and the architecture diagrams are right
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Waits for the owner's yes to ADR-0053 before any code or ADR changes.

Design: the package internal/language holds the contract, a struct with data and optional abilities, and a Set of providers that the core gets handed. golang, node and python below it have a package each. .NET, Swift, Rust and the other ecosystems of TASK-63.2 become providers with lists only, together in one package; TASK-63.6 gives .NET its own. The set has a fixed order, and all lists of all providers count in every repository.

Stays a file: definitions/protected-paths/common.txt. protection compares the rules on Forgejo and CODEOWNERS of each product with it, text by text, so another order would raise an alert on the pilot. A provider names its protected files, and a test compares them with the file. The mirror settings stay in deploy/package-mirror/client.env.

Before the first change: write down the results of all gates that read files, on the fixtures, the cheats, the replay set and the history of the repositories, with the code of d5b5af52. Compare after each step; the texts must be the same too.

Pull request 1:
1. ADR-0053, the contract, internal/language as a protected path, make codeowners.
2. internal/environment: caches, offline settings, formats of reports.
3. internal/gates: steering, installed and lock files, cryptography, package readers, the texts about packages, names of tests in reports. internal/backlog/foresee.go: registries.
4. Test that the core names no language, with integrity as the one exception that is left. Made-up provider without abilities.
5. Page for developers on how to add a language, and the diagrams.

Pull request 2, on top of 1: the two readers of tests move out of internal/gates/integrity as they are, and the exception goes.

Each: make check once, then ready. Not here: toolchains (63.4), NuGet (63.5), .NET (63.6).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
The owner accepted ADR-0053 and the split into two pull requests on 2026-12-30. Before the first change, a throwaway test recorded the full result of each gate that only reads files (changed_files, dependencies, changed_lines, only_tests, test_integrity, criteria, the tier, and what a plan may take away), with the code of d5b5af52: 60 commits each of tada and market-radar, the fixtures with all cheats and defects, the replay set, and 204 names of files with four contents each. Two runs gave the same bytes, so each later difference comes from a change of the code.

Second part: the readers of tests of Go and Python are in their providers, so the test for the core has no exception for the gates left. The recorded results of the gates are the same as before in both parts, except that the error for a broken pnpm-lock.yaml repeats the name of an internal type. On 2026-12-30 the owner accepted that ADR-0053 no longer names the readers as not built.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
What tada knows about a language is in one provider for each ecosystem, below internal/language, and a test fails if the core names one. The gates decide as before. Merged on 2026-12-30 with mstarch-dk/tada#223 and mstarch-dk/tada#229.
<!-- SECTION:FINAL_SUMMARY:END -->
