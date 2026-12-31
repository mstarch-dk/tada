---
id: TASK-63.8
title: 'Providers: environment and readiness report for sharpquill'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-29T19:46:32Z'
updated_date: '2026-12-31T14:11:51Z'
field_updated_at:
  status: '2026-12-31T14:03:02.983Z'
  assignee: '2026-12-31T14:03:02.983Z'
  content: '2026-12-31T14:11:51.740Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The second real repository, and the first with several applications. CI of sharpquill checks more than build, lint and tests: a minimum of coverage, an audit of packages and four Docker images. A change that is green in tada can then be red on GitHub, and nobody is told beforehand. That is so for every product.

Its web applications share code in src/frontend/layers, whose tests run in both. Login, tokens and permissions are a large part of the code, and belong to R5. The rule for migrations covers the whole project src/backend/migrations.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 definitions/environments has sharpquill with backend, both web applications and Postgres, and what ADR-0006 refuses there is in definitions/refused-files
- [ ] #2 The readiness report says ready, or names known failures that the owner accepts
- [ ] #3 The report of a product names the required checks on GitHub that the environment does not cover, and the approver can see them
- [ ] #4 Memory and time are known, and the limits let a second run work beside it, or the document says that it cannot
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
