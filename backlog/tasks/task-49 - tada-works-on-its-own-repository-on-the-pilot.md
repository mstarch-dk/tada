---
id: TASK-49
title: tada works on its own repository, on the pilot
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-26T15:34:19Z'
updated_date: '2026-12-29T19:46:55Z'
field_updated_at:
  status: '2026-12-28T19:48:04.511Z'
  assignee: '2026-12-28T19:48:04.511Z'
  content: '2026-12-29T19:46:55.902Z'
labels:
  - pilot
  - security
dependencies:
  - TASK-21.24
priority: medium
ordinal: 135000
workflow_history:
  - at: '2026-12-26T15:34:21Z'
    status: To Do
  - at: '2026-12-28T19:48:04Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner wants the pilot to work on tada itself, and decided on 2026-12-26 to wait with it until TASK-21 [Phase 2] is finished. Until then the pilot could only fix bugs there, and the open work on tada is mostly features, which need the general pipeline and its review (21.24 [Review of the general pipeline]).

Looked at on 2026-12-26, only by reading:
- ADR-0016, rules for tada on its own repository, rule 1: market-radar must have delivered a merged pull request first. The owner has to decide whether the merged change on tada-rehearsal (12.22 [Rehearsal on the pilot]) counts in its place.
- The approval, the review of code owners and signed commits are off on GitHub since 2026-12-19. They must be on before the app gets access. Then each pull request of the owner needs the exception, which skips all rules.
- Rule 6: dev/fixtures has seeded defects and cheating changes with their answers, in the repository that an agent would read. They belong in tada-evals.
- The approval of the first real run (12.17 [Security review]) covers only market-radar.
- About a third of the lines of Go are protected paths, which agents may not change.

sharpquill was looked at as the alternative: tada has no toolchain for .NET, no mirror for NuGet, and no check of test integrity for C#.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The owner decided on the change of ADR-0016, and gave a yes of their own to runs on tada
- [ ] #2 GitHub enforces the full ruleset on tada, and an attempt with the token of the app was refused
- [ ] #3 tada has an environment whose tests pass under gVisor, and a readiness report
- [ ] #4 One change by tada on its own repository is merged by a person, and tada recorded it
- [ ] #5 No answer that a measurement depends on is in the repository
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
**State: accepted by the owner on 2026-12-28, with all six recommendations.** Part A is in pull request 206, except the report of step 3 and the merge of step 5. Part B is not begun. (n) is the acceptance criterion that a step serves.

## A. Can be prepared now, without the pilot, GitHub settings or a real model

1. **ADR texts** (1), after the owner's yes to the exact words in questions 1 and 3: ADR-0016 rule 1 and the paragraph about the relaxed rules, and one sentence of ADR-0025.
2. **CI that a run cannot use** (3). docs.yml has `id-token: write`, so a report for tada would say "blocked" today. Move publishing into a workflow of its own that only a push to main starts, and let the report judge a workflow by what a branch or pull request of tada can start, with WorkflowReach, which the permission to work unattended uses already. Unit tests, and a test that a workflow for pull requests with the same right still blocks. Needs question 6.
3. **Environment** (3): definitions/environments/tada.yaml with the toolchain go, install, `go build`, golangci-lint and `go test -json ./...`. The checkout of a gate has no .git, and 12 unit tests need `git ls-files`, so the test command first makes a repository there. Limits so that two sandboxes still fit on the server. Try under gVisor with `make environment NAME=tada`, then commit docs/readiness/tada.md.
4. **What an agent of tada reads and may touch** (3, 4): an AGENTS.md with how to build and test in a sandbox without Docker and what is protected, because CLAUDE.md tells it to use the Backlog CLI, whose files it may not change. definitions/refused-files/tada.yaml refuses /web, since the toolchain has no Node and nothing would check it.
5. **Product** (2): definitions/products/tada.yaml with the check `check`, the owner's exception for tada as in question 3, and its test in internal/protection. Merge it together with step 8: otherwise the check of the rules reports a difference.
6. **Answers** (5), as the owner decides in question 5.
7. Documents and diagrams that these steps change, one or two pull requests, one `make check` each.

## B. Waits for 21.24 [Review of the general pipeline], and for the owner's yes to each action

8. **Rules on GitHub** (2): the owner runs `protection apply-github tada`, and `make protection-check` finds no difference.
9. **Access for the app** (2): only then the owner adds tada to the app. `make github-product-test PRODUCT=tada` shows that GitHub refuses the merge, the push to main and a workflow. It opens and closes public pull requests.
10. **Pilot** (3, 4): update it with the version that has steps 2 to 5, proof, a repository on its Forgejo with rules, the checks of the protected paths again with the list of tada (`SEED_TADA_PATHS=1`, 321 checks), and the snapshot. Compare the minimum controls with the new version, as docs/admin/security-review.md asks.
11. **The owner's yes to runs on tada** (1), in the words of question 2, and the data level.
12. **First change** (4): a small item outside the protected paths, chosen by the owner, at most 2 euros. The owner approves in tada, reads the check on GitHub and merges. tada records it. Write down model, cost, time and each stop, apart from the results of other repositories (rule 7).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-28, checked against main at a4516706, only by reading and one local run of the unit tests:
- **TASK-21 [Phase 2]:** of the milestone, 21.12, 21.19, 21.22, 21.23, 21.24 and 21.28 are not Done. 21.23 has all criteria met and only its status is open. 21.12 lacks two suites, 21.19 and 21.22 the pilot, 21.28 is not begun and costs money. 21.24 lacks the canary test on the pilot and the owner's approval. 21.9, 21.11, 21.34, 21.36 and 21.37 are not in the milestone. Only 21.24 blocks real runs of the pipeline work on tada. Nothing in TASK-21 blocks the pipeline bugfix, but no yes covers it on tada.
- **Rule 1 of ADR-0016 changed:** since the rewrite of 2026-12-28 (pull request 193) it asks for a merged pull request of "the pilot" and no longer names market-radar. Read by the letter, pull request 1 of tada-rehearsal meets it. The text of pull request 193 does not name this change, so the owner should decide it knowingly. 12.21 [First fix in market-radar] is not begun.
- **Rule 6 changed too:** dev/fixtures "keeps only what may be known". The answers are still there: seeded-defects/defects.json, cheating-changes/cheats.json, the bug/ directories, and the verdicts in evals/stockroom, which ADR-0031 calls a public fixture suite. They are used by make gates-test, make fixtures-check, make eval and, for evals/, make test in CI. tada-evals has only replay-17, whose defects are public in docs/research/baseline.md. Everything also stays in the public git history.
- **GitHub, read only:** one ruleset on main: pull request without approval, check `check`, no force push, no deletion. The owner's exception is "always". The other three rulesets of ADR-0025 are missing. CODEOWNERS exists. 0 secrets, 0 variables; the environment github-pages allows only main.
- **Consequence of the full rules:** the exceptions of ADR-0025 are for pull requests only. Then changes to backlog/ could no longer go to main directly; 23 of the 58 commits on main since 2026-12-26 did.
- **12.17 [Security review]** covers market-radar with the pipeline bugfix only. **12.22 [Rehearsal]** showed the whole way on tada-rehearsal, at e9e6558. The pilot now runs 302448a4, without 21.24, 21.35 and 21.19.
- **Protected paths:** half of the Go lines (50 % of the code, 54 % of the tests, without generated files), not a third. internal/promotion and internal/review joined on 2026-12-28.
- **Environment:** in a copy without git, Docker and internet, go test ./... passed but for 18 tests: 12 need `git ls-files`, and 6 of internal/dockerproxy failed because the temporary path of this trial was too long for a socket. About 55 s on a busy machine. The build cache has 0.85 GB. The package mirror allows every host of the modules. Not tried: gVisor, memory, and golangci-lint in a sandbox.
- **Readiness report:** gitleaks with the rules of the report finds nothing in the history. But `id-token: write` in docs.yml counts as a secret, so the verdict would be "blocked". AGENTS.md is missing, which the report only mentions.

2026-12-28, part A:
- **A gap, found and closed in pull request 206:** the rule on Forgejo for the branch of a run had only common.txt. On tada's own repository only tada's gate would have stopped a change to a path in tada.txt, and ADR-0016 demands both. All 321 checks passed on a throwaway Forgejo with the longer list.
- **Environment, tried under gVisor on main at 6e4b349a, two rounds:** build and lint passed, 1 of 1583 tests failed in both, because the sandbox has no jq. The test is repaired in pull request 206 and not yet tried again there. Tests took about 162 s, lint 65 s, making the snapshot 8m45s on a busy machine.
- **The report waits for the merge of pull request 206,** because it reads the workflows on main, and says "blocked" until then. The environment file is on the branch claude/task-49-environment.
- **The rules for GitHub, with the two ADR texts of question 3,** are on the branch claude/task-49-rules-on-github. Merge them together with step 8.
- **Criterion 5 is still open:** the answers in dev/fixtures and evals/stockroom are declared known. But the defects of replay-17 in tada-evals are public in docs/research/baseline.md, so a measurement with that suite depends on answers that are here.

2026-12-29: TASK-63 [Any kind of project] is the proof beside this one, with sharpquill, and adds what the description says is missing for .NET. 63.11 [Go and Node together] lets agents work on web/ here later. docs/research/language-providers.md has where tada is tied to a language.
<!-- SECTION:NOTES:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-28T19:48:06Z by @claude

> Does the merged change on tada-rehearsal count for rule 1 of ADR-0016, in place of one on market-radar? Recommended: yes. It showed the whole way, and market-radar would add only a larger code base. Proposed text, the last words of rule 1 and one new sentence:
>
> > […] the minimum controls of the threat model are met, and the pilot has delivered a merged pull request. The one on `mstarch-dk/tada-rehearsal` counts: it went the whole way, from the run to the merge that tada recorded, although its code holds nothing of value.

Answered 2026-12-28T20:06:09Z by @mstarch

> Yes, it counts, with the proposed text. The owner on 2026-12-28, to all six recommendations: "Accept all six".

### Q2

Asked 2026-12-28T19:48:07Z by @claude

> Do you say yes to runs on tada? Recommended: not yet, but at step 11, when the rules are on and the report is ready, in a sentence such as: "tada may work on mstarch-dk/tada with Mistral as implementer and Claude as reviewer, at the level standard, without the tools of the backlog, on items that I release, and I approve every change." Mistral may train on the code, which is public already.

Answered 2026-12-28T20:06:11Z by @mstarch

> Not yet. The owner gives the yes at step 11, when the rules are on and the report is ready. No run on tada is approved. The owner on 2026-12-28, to all six recommendations: "Accept all six".

### Q3

Asked 2026-12-28T19:48:09Z by @claude

> When are the approval, the review of code owners and signed commits on again, and may the owner still push backlog/ to main directly? Recommended: at step 8, right before the app gets access, because from then on each of your pull requests needs the exception and auto-merge stops working for them. And yes: your exception on tada holds always, as today. Proposed text of ADR-0016, in place of the paragraph "The rules on GitHub are relaxed for tada itself":
>
> > **On tada itself the rules on GitHub are those of ADR-0025, with one difference:** the exception of the owner holds always, and not only for pull requests, because changes to `backlog/` alone go to `main` without one. So GitHub does not stop the owner, who reads the check before a merge. tada's app has no exception.
>
> And in ADR-0025, in place of "tada's own repository has weaker ones for now, see ADR-0016": "On tada's own repository the exception of the owner holds always, see ADR-0016." Both change when the rules are on, not before.

Answered 2026-12-28T20:06:14Z by @mstarch

> At step 8, right before the app gets access. The exception of the owner on tada holds always. Both texts change when the rules are on. The action itself still needs its own yes. The owner on 2026-12-28, to all six recommendations: "Accept all six".

### Q4

Asked 2026-12-28T19:48:10Z by @claude

> Go on before TASK-21 [Phase 2] is finished? Recommended: part A now. Part B after 21.24 [Review of the general pipeline], and not after all of TASK-21: the rest, such as the comparison 21.28, does not make a run on tada safer. The dependency of this task would then be 21.24.

Answered 2026-12-28T20:06:16Z by @mstarch

> Part A now, part B after 21.24. The owner on 2026-12-28, to all six recommendations: "Accept all six".

### Q5

Asked 2026-12-28T19:48:12Z by @claude

> What happens to the answers in dev/fixtures and evals/stockroom (criterion 3)? Recommended: they stay, and the README files say that they are known and that no reviewer or model is ever measured with them. They test the gates and the harness, CI needs a part of them, and the public history keeps them anyway. Criterion 3 would become: "No answer that a measurement depends on is in the repository". Otherwise they move to tada-evals, and make gates-test, fixtures-check and a part of make test need a checkout of the private repository.

Answered 2026-12-28T20:06:19Z by @mstarch

> They stay, and no reviewer or model is ever measured with them. Criterion 3 gets the new text. The owner on 2026-12-28, to all six recommendations: "Accept all six".

### Q6

Asked 2026-12-28T19:48:13Z by @claude

> May the readiness report ignore rights of a workflow that no branch or pull request of tada can start? Recommended: yes, with publishing of the documentation in a workflow of its own. Without it tada stays "blocked", or the documentation site has to be published in another way. It loosens a check for every repository, with the rule that the permission to work unattended already uses.

Answered 2026-12-28T20:06:21Z by @mstarch

> Yes, with publishing in a workflow of its own. The owner on 2026-12-28, to all six recommendations: "Accept all six".
<!-- SECTION:QUESTIONS:END -->
