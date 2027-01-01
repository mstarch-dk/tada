---
id: TASK-63.8
title: 'Providers: environment and readiness report for sharpquill'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-29T19:46:32Z'
updated_date: '2027-01-01T19:08:34Z'
field_updated_at:
  status: '2027-01-01T19:08:34.954Z'
  assignee: '2026-12-31T14:03:02.983Z'
  content: '2027-01-01T17:07:02.243Z'
labels:
  - languages
  - environment
dependencies:
  - TASK-63.6
references:
  - docs/research/language-providers.md
  - docs/readiness/market-radar.md
parent_task_id: TASK-63
priority: medium
type: feature
ordinal: 173000
workflow_history:
  - at: '2026-12-29T19:46:35Z'
    status: To Do
  - at: '2026-12-31T14:03:02Z'
    from: To Do
    status: In Progress
  - at: '2027-01-01T17:07:02Z'
    checked: {ac: [1, 2, 3, 4]}
  - at: '2027-01-01T19:08:34Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The second real repository, and the first with several applications. CI of sharpquill checks more than build, lint and tests: a minimum of coverage, an audit of packages and four Docker images. A change that is green in tada can then be red on GitHub, and nobody is told beforehand. That is so for every product.

Its web applications share code in src/frontend/layers, whose tests run in both. Login, tokens and permissions are a large part of the code, and belong to R5. The rule for migrations covers the whole project src/backend/migrations.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 definitions/environments has sharpquill with backend, both web applications and Postgres, and what ADR-0006 refuses there is in definitions/refused-files
- [x] #2 The readiness report says ready, or names known failures that the owner accepts
- [x] #3 The report of a product names the required checks on GitHub that the environment does not cover, and the approver can see them
- [x] #4 Memory and time are known, and the limits let a second run work beside it, or the document says that it cannot
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Found before the plan: GitHub demands four checks on main of sharpquill (Test Backend, Frontend web, Frontend admin, Security scans), through an older branch protection. The Docker images are built by CI and are not required. gitleaks, with the rules of tada and without the exceptions of sharpquill, finds one entry in the history: a made-up key in a unit test (JwtSecretValidationTests.cs, line 14). The report calls a repository with such a finding "blocked", so this needs a decision of the owner.

Without a decision of the owner:
1. definitions/environments/sharpquill.yaml: .NET 10 and Node 26, libfontconfig1, Postgres 17 as in its CI, build, lint and tests of the backend and both web applications. The tests of the shared layer run in both.
2. definitions/refused-files/sharpquill.yaml: R1 for all of src/backend/migrations and db-init, R2, R4, and R5 for login, tokens, permissions and accounts, by path and by line. A test with paths of sharpquill.
3. One trial round under gVisor with the memory of each container, then set the limits, and calculate a second run beside it against the memory of the sandbox server, as TestTwoSandboxesFit does for market-radar.
4. The NuGet reader of the gate on the real files of sharpquill, with and without lock files, and its time with hundreds of projects.
5. What a pull request with lock files in sharpquill needs, tried in a local clone. Nothing is pushed there.

After the answers of the owner:
6. Criterion 3 for every product: the report asks GitHub for the required checks, and the environment says for each one what it does not cover. A check that the environment does not name counts as not covered. The approver sees it on the page, in tada review and in the pull request.
7. What the report does with a finding in the history that the owner has looked at.
8. The final report with several rounds, documents, make check, and the pull request ready.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Result: sharpquill is ready (docs/readiness/sharpquill.md): commit 811e798, three rounds, 1172 tests, none skipped, failing or flaky, and no known failures. The one accepted finding in the history is listed there.

Required checks: the report asks GitHub for them, and definitions/environments says what tada does not do for each. For sharpquill these are the minimums of coverage (Test Backend, Frontend web, Frontend admin) and the critical advisories (Security scans). They are shown on the change page, in tada review and on the pull request, and block nothing. The reports of tada and tada-rehearsal were made again and have nothing uncovered. The report of market-radar was not made again, because its tests are heavy: it lists the checks when it is next made, and its approver sees them already.

Memory and time: a sandbox peaked at 4,144 of its 5,504 MiB, Postgres used 212 MiB, and a round takes 6 to 9 minutes. Two runs need 14,226 of the 14,336 MiB of the sandbox server. That is calculated from the limits (TestTwoSandboxesFit), not tried with two runs at once. An agent at work in sharpquill is not measured either.

make check passed on 198845f. Its first run, on dcdd9c0, failed twice: a test still expected a finding of the secret scan as text (fixed), and the computer slept for 55 minutes during pilot-test (passed when repeated). main was merged after that; unit tests, lint, generate-check and web-test passed on the combination. kill-test was recommended and not run.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
sharpquill has an environment with backend, both web applications and Postgres, a list of what tada refuses there, and a report that says ready. For every product, the approver sees which required checks of GitHub tada does not do. The limits let two runs fit beside each other, by calculation.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-31T14:11:36Z by @claude

> How are the required checks of GitHub found and shown, for every product? Recommended: the report asks GitHub (branch protection and rulesets). The environment says for each required check what tada does not do, and one that it does not name counts as not covered. The report, the change page, tada review and the pull request show it. It warns and blocks nothing.

Answered 2026-12-31T14:11:39Z by @martin

> Yes (owner, 2026-12-31), as recommended.

### Q2

Asked 2026-12-31T14:11:42Z by @claude

> May the row Environment of ADR-0053 end with: "..., limits, and what the required checks of the git host do beyond the commands"?

Answered 2026-12-31T14:11:45Z by @martin

> Yes (owner, 2026-12-31), this text.

### Q3

Asked 2026-12-31T14:11:48Z by @claude

> May the owner mark a finding in the git history as harmless in the environment file of tada? Recommended: yes, for exactly the made-up key in JwtSecretValidationTests.cs, by rule, file, line and commit. The report still lists it, and every other finding blocks.

Answered 2026-12-31T14:11:51Z by @martin

> Yes (owner, 2026-12-31), for exactly this one finding.
<!-- SECTION:QUESTIONS:END -->
