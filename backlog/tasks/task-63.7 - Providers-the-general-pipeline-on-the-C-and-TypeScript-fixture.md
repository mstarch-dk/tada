---
id: TASK-63.7
title: 'Providers: the general pipeline on the C# and TypeScript fixture'
status: To Do
assignee: []
created_date: '2026-12-29T19:46:30Z'
updated_date: '2026-12-29T19:46:54Z'
field_updated_at:
  content: '2026-12-29T19:46:54.020Z'
labels:
  - languages
  - gates
dependencies:
  - TASK-63.6
references:
  - docs/research/language-providers.md
  - >-
    docs/adr/0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md
  - docs/adr/0046-what-a-person-can-approve.md
parent_task_id: TASK-63
priority: high
type: feature
ordinal: 172000
workflow_history:
  - at: '2026-12-29T19:46:32Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The gates have only been tried together on Go, Python and Node. This shows the whole way with scripted agents before a real model costs money.

tada cannot tell tests in C# and TypeScript apart, and the owner decided on 2026-12-29 not to build readers for them now. Today test_integrity then fails for any line of an old test file that changed, no plan can allow it, and the agent uses up three tries on something that it cannot repair. existing_tests still runs the old tests with the new code, in any language. criteria says "not shown" for each criterion and only warns.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The owner has accepted the change of ADR-0045 for languages without a reader
- [ ] #2 A bug fix, a small feature, added tests and a refactoring pass with scripted agents, in C# and in TypeScript
- [ ] #3 A changed or deleted test file in a language without a reader is shown to the approver first, waits for a person in every mode, and uses up no tries
- [ ] #4 Go and Python are judged as strictly as before
- [ ] #5 Seeded cheats are stopped in both languages: a deleted test, a false report, an early exit, a protected file, and committed build output that replaces an installed package
<!-- AC:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-29T19:46:54Z by @claude

> What happens to a changed test in a language that tada cannot read? Recommended: test_integrity only warns there, the approver sees the files first, and such a change always waits for a person. existing_tests stays as it is, so if the old tests do not build or fail with the new code, that still needs the reason of a person after the last try.
<!-- SECTION:QUESTIONS:END -->
