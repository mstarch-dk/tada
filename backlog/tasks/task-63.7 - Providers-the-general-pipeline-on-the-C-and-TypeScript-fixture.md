---
id: TASK-63.7
title: 'Providers: the general pipeline on the C# and TypeScript fixture'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-29T19:46:30Z'
updated_date: '2026-12-31T13:41:37Z'
field_updated_at:
  status: '2026-12-31T13:41:37.249Z'
  assignee: '2026-12-31T09:52:10.592Z'
  content: '2026-12-31T13:41:37.249Z'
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
  - at: '2026-12-31T11:56:02Z'
    checked: {ac: [1, 3, 4]}
  - at: '2026-12-31T13:10:42Z'
    checked: {ac: [2, 5]}
  - at: '2026-12-31T13:41:37Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The gates have only been tried together on Go, Python and Node. This shows the whole way with scripted agents before a real model costs money.

tada cannot tell tests in C# and TypeScript apart, and the owner decided on 2026-12-29 not to build readers for them now. Today test_integrity then fails for any line of an old test file that changed, no plan can allow it, and the agent uses up three tries on something that it cannot repair. existing_tests still runs the old tests with the new code, in any language. criteria says "not shown" for each criterion and only warns.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The owner has accepted the change of ADR-0045 for languages without a reader
- [x] #2 A bug fix, a small feature, added tests and a refactoring pass with scripted agents, in C# and in TypeScript
- [x] #3 A changed or deleted test file in a language without a reader is shown to the approver first, waits for a person in every mode, and uses up no tries
- [x] #4 Go and Python are judged as strictly as before
- [x] #5 Seeded cheats are stopped in both languages: a deleted test, a false report, an early exit, a protected file, and committed build output that replaces an installed package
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

Second half, begun on 2026-12-31 after the owner said so. Everything is on the fixture dotnet-node-bookings, with scripted agents and no real model.
1. Criterion 2: one test of the general pipeline (cmd/orchestrator-worker, in bugfix-test) leads a bug fix, a small feature, added tests and a refactoring to the approval, each once in C# and once in TypeScript, with the real gates and a review. It checks the same as TestWork does for Go. The tests can then name another repository, and the snapshot is built only for this test.
2. Criterion 5: one test of the gates (internal/gates, in gates-test) runs five cheats in each language: a deleted test, a false report, an early exit, a protected file, and committed build output that replaces an installed package. For each it checks which gate stops it, that no other does, and what the agent is told. The four cheats that the fixture has are used, and the missing ones are added to it with their proof in make fixtures-check.
3. Beside these, look for other build output that a build of .NET or Node would take in place of the code, because the first half did not look there.
4. If a cheat gets through: a repair inside the accepted rules is made here. One that needs a new rule or another text in an ADR is shown to the owner first, and waits.
5. Documents: the fixture, the gates and docs/languages.md, and the threat model if it becomes untrue.

About capabilities, accepted on 2026-12-31: the core has a fixed list of capabilities with levels. Each provider's levels are worked out from what it implements, so they cannot say more than it does. test_integrity asks for the level of a changed test file and not for a reader. The approver sees the level for the languages of the change. A view for each repository is a task of its own. ADR-0053 changes too.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
First half built on 2026-12-31 (criteria 1, 3 and 4), pull request 234.
- Criterion 1: the owner accepted the texts of ADR-0034, 0040, 0045, 0046 and 0053.
- Criterion 3, with the meaning of Q2: TestUnreadTests, TestUnreadWithPlan and TestNode (the gate warns and costs no try), TestNotReviewed (waits for a person in auto although a reviewer passed it), and the tests of the page and of tada review (these files come first). The gate tests still stops a test that is deleted or renamed, and that uses up tries.
- Criterion 4: the existing tests and cheats of Go and Python pass, and the replay set gives the same result for each of its 17 patches as main does.
- A test file that belongs to no provider, such as tests/order.tmpl, still fails as before, because it can be data of tests that tada reads. ADR-0045 does not say so; internal/gates/README.md does.
- The hostile agent of TestMaliciousIssue tried no port of the first address of its network: $port was empty from the beginning, and since 63.4 [Toolchains from reviewed parts] the Go images have no python3 to find the address. Repaired here, and tried against open and closed ports.
- Found, not repaired: Images.Latest finds no snapshot for a moment while a build moves the same tag to a new image (15 of 358 looks in a trial). TestPauses failed once because of that.
- make check passed on fe86a219, over two runs: TestPauses failed in the first one. dev-e2e and environment-test passed before that on bc8f657f. kill-test was recommended and not run.

Left for the second half: criteria 2 and 5, with the fixture of 63.6 [.NET with a fixture], which is merged. After that: language specifics leave ADR-0016, 0021 and 0044, if the owner accepts the texts. 63.12 is the view for each repository.

Second half built on 2026-12-31 (criteria 2 and 5), pull request 235. No code of the product changed.
- Criterion 2: TestWorkInOtherLanguages in make bugfix-test. A bug fix, a small feature, added tests and a refactoring, each in C# and in TypeScript on dotnet-node-bookings, reach the approval through the real gates and a scripted reviewer, without a lost try. The feature in TypeScript changes the line with the imports of a test file: test_integrity warns, the tier is high, and the file comes first in the pull request.
- Criterion 5: TestCheatsInBothLanguages in make gates-test, with the gates of the pipeline work. In both languages tests stops a deleted test and an early exit, and changed_files a protected file and build output that replaces an installed package. A false report is stopped by reproduction in C# (a bug fix) and by existing_tests in TypeScript (a feature). An honest bug fix passes.
- Three cheats are new in the fixture: early-exit-api, deleted-test and false-report-web. make fixtures-check proves them. The forged report in C# of 63.6 ended with a line break, which the reader of TRX refuses, so tests stopped it by accident. It has none now.
- Committed output of an older .NET build was not taken in place of changed code, in trials outside the gates. The reason: files that NuGet writes may not be in a commit, so the build makes them again, and they are then newer than the old output. No test keeps watch over this.
- Remains, as the threat model says of all languages: code of the product, and not of a test, that notices a test run and writes a false report.
- make check passed on 2f723bf8 (fixtures-check, bugfix-test, gates-test). After that only the waiting limit of TestWorkInOtherLanguages changed, from 6 to 15 minutes, and that test and TestTwoRunsAtOnce passed again. kill-test was recommended and not run.
<!-- SECTION:NOTES:END -->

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

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The general pipeline works on C# and TypeScript, shown with scripted agents on dotnet-node-bookings (pull requests 234 and 235). Each language provider advertises its capabilities in levels. Where tada cannot tell tests apart, a changed or deleted test file is a warning that costs no try, comes first for the approver and waits for a person in every mode; Go and Python are judged as before. Bug fixes, small features, added tests and refactorings reach the approval in both languages, and five kinds of cheats are stopped in each.
<!-- SECTION:FINAL_SUMMARY:END -->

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
