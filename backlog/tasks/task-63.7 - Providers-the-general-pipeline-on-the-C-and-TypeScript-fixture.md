---
id: TASK-63.7
title: 'Providers: the general pipeline on the C# and TypeScript fixture'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-29T19:46:30Z'
updated_date: '2026-12-31T09:58:14Z'
field_updated_at:
  status: '2026-12-31T09:52:10.592Z'
  assignee: '2026-12-31T09:52:10.592Z'
  content: '2026-12-31T09:58:14.351Z'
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
  - at: '2026-12-31T09:52:10Z'
    from: To Do
    status: In Progress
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
This task has two halves. The first is criteria 1, 3 and 4. The second, criteria 2 and 5, needs the fixture of 63.6 [.NET with a fixture] and is not started before that is merged.

First half:
1. Get the owner's answers to Q1 and Q2, and the yes to the text of the ADRs. Nothing below begins before that.
2. Tell two cases apart in the comparison of tests that are one today (`unreadable`): a file in a language without a reader, and a file that a reader exists for but that is broken or too large. The second keeps failing, and so does changed test data.
3. test_integrity ends as `warned` for the first case, when nothing else is wrong. The code does it, as for the quarantine, so no definition can take it away. The agent is not sent back. With a finding in Go or Python in the same change, the gate fails as before.
4. The approver sees these files first: on the page, in `tada review` and in the pull request, with those named that existing_tests does not run because the environment does not list them as tests. Today neither the page nor the count of altered tests has unread files.
5. The change waits for an approval in the modes auto and plan too, also when the reviewer accepted the warning. In manual, it waits already. An unfinished change can still become a draft on GitHub, as today.
6. Tests: the made-up provider without abilities, and TypeScript. Cheats: a deleted test, an emptied test file, a renamed test, and a change in Go and TypeScript together. The existing tests, cheats and replay set for Go and Python stay as they are.
7. In the same pull request: the ADRs, internal/gates/README.md, internal/promotion/README.md, docs/languages.md, docs/guide/decide.md, the diagrams of the pipeline and promotion, and the threat model if it becomes untrue.

Second half, after 63.6: the four types of work with scripted agents in C# and TypeScript, and the five seeded cheats.

Proposed after the owner's remark on capabilities, and not accepted yet: the core has a fixed list of capabilities with levels. Each provider's levels are worked out from what it implements, so they cannot say more than it does. test_integrity asks for the level of a changed test file and not for a reader. The approver sees the level for the languages of the change. A view for each repository is a task of its own. ADR-0053 changes too.
<!-- SECTION:PLAN:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: @claude
created: 2026-12-31T09:57:14Z

---

The owner on 2026-12-31, before an answer to Q1 and Q2: a language provider should advertise its capabilities in a standardized way, one of them being levels of what tada can do with tests (running them, static analysis and finding changes, maybe others), so that this can be understood and also communicated, such as in the pages.

---

author: @claude
created: 2026-12-31T09:57:26Z

---

The owner on 2026-12-31: ADRs should not collect specifics about languages. They describe capabilities and levels; which language has what is in docs/languages.md or comes from the providers.

---
<!-- COMMENTS:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-29T19:46:54Z by @claude

> What happens to a changed test in a language that tada cannot read? Recommended: test_integrity only warns there, the approver sees the files first, and such a change always waits for a person. existing_tests stays as it is, so if the old tests do not build or fail with the new code, that still needs the reason of a person after the last try.

Answered 2026-12-31T09:58:11Z by @martin

> Yes (owner, 2026-12-31), as recommended, and stated by capability: where a provider cannot tell tests apart, test_integrity only warns, the approver sees the files first, and the change waits for a person in every mode. Only new lines still pass. existing_tests and unchanged_tests stay as they are. The changed texts of ADR-0034, 0040, 0045, 0046 and 0053 are accepted too.

### Q2

Asked 2026-12-31T09:52:12Z by @claude

> The gate tests also wants every test of main in the report. So a test that is deleted or renamed in a language that tada cannot read still fails there, uses up the tries, and no plan and no person can allow it in tada. Should that stay? Recommended: yes, because it is what stops a deleted test in every language. Criterion 3 then means that test_integrity itself costs no try.

Answered 2026-12-31T09:58:14Z by @martin

> Yes, it stays (owner, 2026-12-31). Criterion 3 means that test_integrity itself costs no try.
<!-- SECTION:QUESTIONS:END -->
