---
id: TASK-12.16
title: Protected paths on the pilot's Forgejo and GitHub
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-26T15:23:10Z'
field_updated_at:
  content: '2026-12-26T15:23:10.749Z'
labels:
  - phase-1
  - security
milestone: m-1
dependencies:
  - TASK-12.15
  - TASK-12.12
references:
  - docs/adr/0016-protected-paths-and-dogfooding-rules.md
  - docs/adr/0014-market-radar-is-the-pilot-repository.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 57000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
ADR-0016 is built for the local Forgejos only. GitHub does not yet require an approval for main of market-radar, which is condition 5 of ADR-0014. Rules also drift: someone lifts one for a moment and forgets it. Changing the rules of market-radar needs the owner.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 make dev-protected-paths, or the same test, passes against the Forgejo of the pilot
- [x] #2 The ruleset of ADR-0016 is active on main of market-radar, with CODEOWNERS made from the list
- [x] #3 With the credential of tada, a merge without approval and a change to .github/workflows are refused by GitHub
- [ ] #4 A regular check compares both hosts with the list and tells the owner about a difference, shown by changing a rule on purpose
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. definitions/products/market-radar.yaml says what differs per product: repository, owner, required checks. The rulesets of ADR-0016 and ADR-0025 and CODEOWNERS are made from it and from the list
2. internal/protection and cmd/protection: check compares both hosts with the list and names each difference; apply-forgejo and apply-github set the rules; codeowners prints the file. No service gets new rights
3. Three rulesets on market-radar: the existing one (pull request, five checks, no force push, no exceptions) stays, so the checks also bind the owner. The two new ones have the owner as exception, for pull requests only
4. Tests: unit tests with answers of GitHub, and make protection-test against throwaway Forgejos, where a rule is changed on purpose
5. The regular check on the platform server: a timer writes a metric for each difference, and an alert mails it. Needs the files of TASK-12.15. It reads GitHub without a credential; GitHub hides exceptions from such a reader, so the time of the last change of each ruleset raises an alert too
6. make dev-protected-paths against the Forgejo of the pilot, in a temporary organisation that is removed afterwards
7. By the owner, or after the owner's yes: the pull request with CODEOWNERS on market-radar, the rulesets, the app on market-radar, and then the attempts of criterion 3 with the app's token
8. ADR notes, threat model, runbook, diagram
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-21: steps 1, 2 and 4 of the plan are built, and the script of step 6. No criterion is met yet.

- protection check on the real market-radar, read-only: the existing ruleset is right; the two new rulesets and CODEOWNERS are missing.
- dev/seed/protected-paths-elsewhere.sh passed all 221 checks on a throwaway Forgejo and left nothing behind. It has not run on the pilot.
- All checks that make check selects passed at ed81e2a, started as separate make targets in two lanes and not through make check itself.
- With the new rulesets, auto-merge stops working for the owner's own pull requests on market-radar; they are merged by hand with the exception. The five checks still bind the owner.

Open: the owner's yes for market-radar; the app there and the attempts of criterion 3; the timer and the alert, after TASK-12.15 is merged; the run on the pilot's Forgejo, when TASK-12.15 is done with the server; a repository on the pilot's Forgejo needs protection apply-forgejo, because only the local seed makes the rules.

2026-12-21: the owner approved CODEOWNERS and the two rulesets for market-radar. https://github.com/mstarch-dk/market-radar/pull/78 adds CODEOWNERS; GitHub finds no errors in it. After its merge: GITHUB_TOKEN=$(gh auth token) go run ./cmd/protection apply-github market-radar, then make protection-check.

2026-12-21, later: criterion 2 is met. The three rulesets are active on main of market-radar, and CODEOWNERS is there (pull request 78, commit 128a69c). make protection-check finds no difference, and GitHub no error in CODEOWNERS.

The owner decided that the owner can override the checks too, so the ruleset main now has the owner's exception, for pull requests only. This replaces the sentence above that the five checks still bind the owner, and step 3 of the plan. Reason: GitHub had no macOS runner for a required check, and nobody could merge. Pull request 78 was completed that way, with all three rulesets active, no approval and a pending check. tada's app has no exception.

2026-12-21, criterion 1: dev/seed/protected-paths-elsewhere.sh ran against the Forgejo of the pilot (626cbb2 on the server, the script at 218d1fb): 221 of 221 checks in 37 s, also the moved file, so diff.renames works there. Users, organisations and repositories were the same before and after. SEED_EXEC was a small program that runs the command with pilot ssh platform in tada-forgejo-1; the alert work should add it to deploy/pilot/pilot as a command, because the test must be repeated after an update of Forgejo.

The timer and the alert (criterion 4) come after step 7 of TASK-12.15 is merged: both change deploy/pilot and need a deployment and a proof, which can then be one for both.

Hand-over, 2026-12-21: criterion 3 is shown too, in the commit 'TASK-12.16: GitHub refuses the app of tada on market-radar' on the local branch claude/task-12-16-app-and-alert in the repository of the owner's machine. It is not pushed and has no pull request; it ticks the criterion and has make github-product-test. Next, on that branch, after step 7 of TASK-12.15 is merged: a timer on the platform server that runs protection check with -metrics, alerts for a difference, for a changed ruleset and for a check that did not run, a pilot command for dev/seed/protected-paths-elsewhere.sh, and the rehearsal. Then one pull request, a deployment and proof with the owner's yes, and a rule changed on purpose until the mail arrives (criterion 4).

2026-12-21, criterion 3: the owner installed the app on market-radar; it has contents and pull requests (write) and metadata (read), nothing else, and is not on tada. make github-product-test passed there. GitHub refused the merge of pull request 80 without an approval (status 405: approval, 5 checks, Cannot update this protected ref), moving main (422), a push to main, and a push that adds a workflow (no workflows permission). main did not move, no CI ran, both pull requests of the app (79, 80) are closed and its branches are gone. The first run stopped after the refused merge, because the test expected another wording.

2026-12-22, criterion 4 built, not yet on the servers: the timer tada-protection on the platform server runs `protection check -forgejo-all -metrics -` every 15 minutes, in a compose job with a network to forgejo and one to GitHub. Alerts ProtectionDiffers (one per difference), RulesetChanged (a ruleset changed in the last 24 hours) and ProtectionUnknown (no check for an hour). Two tokens that can only read, in secrets.sops.yaml under protection/: forgejo_token of tada-run-admin (read:admin, read:repository; `pilot forgejo-tokens` makes it) and github_token, a fine-grained token of the owner with Administration and Contents read-only, because only an administrator sees the exceptions. A token that cannot see them is a difference. Runbooks: protected-paths.md, change-pilot-secrets.md#the-tokens-of-the-check. Every repository on Forgejo counts, also one made by hand. make pilot-test covers it with a stand-in for GitHub in outside.py. The pilot command for dev/seed/protected-paths-elsewhere.sh is left out: not needed for a criterion.

2026-12-24: the timer tada-protection runs on the platform server, with both tokens. ProtectionUnknown, which fired since 2026-12-22, is gone. On GitHub it finds no difference. On Forgejo it finds three, all in tada-bot/restore-test, which was made by hand for the restore tests: no rule for branches, none for tags, and tada-bot owns it. ProtectionDiffers fires for them. Criterion 4 stays open: a rule still has to be changed on purpose, and the owner has to confirm the mail.

2026-12-26: the owner agreed to delete tada-bot/restore-test once the repository of the rehearsal is in place, in their words: "delete restore-test once the rehearsal repository is in place". Not done yet: TASK-12.22 [Rehearsal on the pilot].

2026-12-26: tada-bot/restore-test is deleted (TASK-12.22 [Rehearsal on the pilot]), after a look at its content and a backup that has tada-rehearsal. The check finds no difference on either host, and ProtectionDiffers has ended. RulesetChanged fires for a day because of the new rules of tada-rehearsal. Criterion 4 stays open: nobody changed a rule on purpose to see the mail arrive.
<!-- SECTION:NOTES:END -->
