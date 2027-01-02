---
id: TASK-63.9
title: 'Providers: connect sharpquill to the pilot'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-29T19:46:35Z'
updated_date: '2027-01-02T09:54:34Z'
field_updated_at:
  status: '2027-01-01T19:14:57.657Z'
  assignee: '2027-01-01T19:14:57.657Z'
  content: '2027-01-02T09:54:34.001Z'
labels:
  - languages
  - pilot
dependencies:
  - TASK-63.7
  - TASK-63.8
  - TASK-21.24
  - TASK-21.38
references:
  - docs/research/language-providers.md
  - docs/admin/repositories.md
  - docs/admin/security-review.md
parent_task_id: TASK-63
priority: medium
type: task
ordinal: 174000
workflow_history:
  - at: '2026-12-29T19:46:37Z'
    status: To Do
  - at: '2027-01-01T19:14:57Z'
    from: To Do
    status: In Progress
  - at: '2027-01-02T08:59:55Z'
    checked: {ac: [1]}
  - at: '2027-01-02T09:30:20Z'
    checked: {ac: [2]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
docs/admin/repositories.md has the steps. On 2026-12-29, main of sharpquill had an older branch protection with four required checks (Test Backend, Frontend web, Frontend admin, Security scans), and no ruleset, which is what tada sets and compares. Each action here opens access or changes a server or a public repository, so each needs its own yes of the owner: the rules on GitHub, the access of the app, the data level, a real model in the general pipeline, and the update of the servers. No earlier yes covers sharpquill.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 GitHub enforces the rules on sharpquill, and an attempt of the app to merge, to push to main and to change a workflow was refused
- [x] #2 The pilot runs a version with the .NET provider, its proof passed, and the snapshot of sharpquill is there
- [ ] #3 The owner has given a yes of their own to runs on sharpquill, with models, data level and review policy
- [ ] #4 docs/admin/repositories.md is right for a project with several languages
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
**State: proposed on 2027-01-01. The owner has not said yes to any step yet.** Each numbered step needs its own yes at that moment. "Session" is the assistant on the owner's machine. (n) is the acceptance criterion that a step serves.

**Needs no yes, in this repository:** definitions/products/sharpquill.yaml with the four checks, docs/admin/repositories.md for a project with several languages (4), and the comparison of the 11 minimum controls with the version that the pilot gets.

## A. GitHub

1. **CODEOWNERS and one repair of the CI in sharpquill** (1). One pull request with .github/CODEOWNERS, made from the list, and a ci.yml that always reports "Frontend web" and "Frontend admin" (question 2). Changes a public repository, and the merge publishes its four images again, like every merge there. Session pushes the branch, owner merges. Undo: revert.
2. **The four rulesets on sharpquill** (1): `protection apply-github sharpquill`, after step 1. From then on nobody but the owner changes main or a tag, and the owner only through a pull request, with the exception. Today the owner can push to main directly. Session with the owner's login, or the owner. Undo: delete the rulesets.
3. **Remove the old branch protection** (1), after step 2 and a check without a difference (question 1). Session keeps a copy of its settings first. Undo: set it again from the copy.
4. **Access** (1), after step 2, so that the rules are there first. Owner, at GitHub: (a) add sharpquill to the repositories of the GitHub App. **Opens access:** tada can write branches and pull requests there. (b) Add it to the fine-grained token of the check on the pilot, which only reads. Undo: remove it in both places.
5. **Show the refusals** (1), after step 4a: `PRODUCT=sharpquill make github-product-test`. Opens and closes one public pull request without a changed file, and starts no CI. GitHub must refuse the merge, the push to main and the workflow. Session.

## B. The servers

6. **Owner merges the pull request of this task in tada,** at least the product file, so that the pilot gets it. After step 2, or ProtectionDiffers fires.
7. **CODEOWNERS of market-radar and tada-rehearsal** again: the list has new names for .NET, and `protection check` finds both different today. Two small public pull requests, right before step 8. Session pushes, owner merges. Undo: revert.
8. **Update both servers** from 99239525 to main (2), by docs/runbooks/update-pilot.md: no active run, fresh backup, deploy, proof. Three migrations (64 to 66), no new secret found in the changes. Services stop for about a minute, and no run can start until the proof has passed, 10 to 30 minutes. Before it, session looks whether version 3 of the definitions fits the new version. Session. Undo: the backup, with commit 99239525. **The trial night of TASK-30 needs the same update, so do it once for both.**
9. **Rules on the pilot's Forgejo** for market-radar and tada-rehearsal with the new names (`apply-forgejo`), after step 8. Session. Undo: none needed, the rules only get stricter.
10. **Version 4 of the definitions,** after step 8: two prompts changed. Session prepares the pull request in platform-config, owner merges and signs. Without it, runs follow version 3. Undo: sign the old content as version 5.

## C. sharpquill on the pilot

11. **An empty repository on the pilot's Forgejo** with the same name, tada-bot may write, and its rules, after steps 4 and 8. Session. Undo: delete it.
12. **Register it:** `tada repositories add mstarch-dk/sharpquill`, after step 11. Owner, as tada-owner. The data level is none, so no model sees code. tada copies main. Undo: there is no command to remove it; the level none and no app access close it.
13. **The snapshot** (2), after steps 1 and 8 and the proof: session builds it on this machine under gVisor, and `pilot ship` brings it to the sandbox server. Some GB; 133 GB are free there. Undo: remove the image.
14. **The data level** (3), after steps 5, 8 and 12, and after the comparison of the controls: `tada repositories level ... standard`. **Opens access:** Mistral and Anthropic may see the code, and Mistral may train on it, which cannot be taken back. Owner. Undo for new calls: `none`.
15. **A real model in the pipeline work** (3), after step 14: `tada repositories real-model ... allow`. **From then on a run can cost money,** at most 2 euros each and 10 euros in 24 hours. Owner. Undo: `refuse`.
16. **Settings** (3): review policy and the prefix of the items, `tada item settings`. Owner. Undo: the same command.

This task starts no run. The first two are 63.10 [Two merged changes in sharpquill].

## Order

1 > 2 > 3, 4 > 5. 2 > 6 > 7 > 8 > 9, 10. 4 and 8 > 11 > 12. 1 and 8 > 13. 5, 8 and 12 > 14 > 15 > 16. Part A can be done without B.

## What speaks against connecting it now

- **Nothing blocks part A.** For the runs later: the memory of an agent in sharpquill is not measured, and two at once fit only by calculation. So start one at a time.
- **tada sees only which test file changed, in C# and in TypeScript.** So a person has to look more often than on market-radar.
- **Microsoft.Bcl.Cryptography 10.0.2 has a known weakness of high severity.** It is there today with or without tada. The CI stops only critical ones. It should get a change of its own.
- **The minimums of coverage** (94 % of the lines in the backend) are not checked by tada, so a change can pass there and fail on GitHub.
- **The same servers are wanted for the trial night of TASK-30.** Two runs at once are the limit for all repositories.
- **kill-test and kind-e2e** were not run for the newest code. The pilot does not use kind. kill-test shows that a run survives the loss of a service.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2027-01-01, the state before any change, only read:

- **GitHub, sharpquill:** as on 2026-12-29. Public, main at 811e798, no open pull request, no ruleset, no CODEOWNERS. The old branch protection demands a pull request without an approval and the four checks of GitHub Actions, and forbids force pushes and deletion. It does not hold for administrators. No secrets, variables, environments, deploy keys or webhooks; the token of Actions only reads by default; only the owner can write.
- **Old protection and rulesets:** GitHub applies both beside each other. The rulesets of tada contain all that the old one demands, with the same four checks. tada compares only rulesets. market-radar and tada-rehearsal have no old protection.
- **A fault in the CI of sharpquill:** "Frontend web" and "Frontend admin" are one job with a matrix. If a change touches neither, the job is skipped and reports under its raw name, so both required checks never arrive and GitHub waits for ever. If it touches one, the other never arrives. Seen for the same pattern on main: "Docker build ${{ matrix.image }}", skipped. Concluded, not tried, for the two Frontend checks. Pull request 1 touched both applications. "Test Backend" has no matrix, and its skip counted. So a change only in C# could be merged only past the checks.
- **Pilot:** both servers run 99239525 since 2026-12-29, without the .NET provider. The proof of that day is there, no sandbox was active, 133 GB are free on the sandbox server. Snapshots: market-radar and tada-rehearsal. Both can still be opened by the new version, by reading the code.
- **The rules there:** `protection check` with the list of main finds CODEOWNERS of market-radar and tada-rehearsal different, because of the names for .NET.
- **The GitHub App** still lacks the three rights to read checks, so tada does not answer a failed check. Not needed for this task.

Correction to question 3: at the level eu, GLM at Hetzner is approved too and is of another family than Mistral, so it could review. The owner has paused GLM, and whether the pilot has a key for it was not looked up. The recommendation stays: standard, with Claude.

2027-01-01, step 1 with the yes of the owner: https://github.com/mstarch-dk/sharpquill/pull/2 adds CODEOWNERS and the job frontend-untouched, which reports "Frontend web" or "Frontend admin" for an app that a change does not touch. The script that chooses the apps was tried for all 16 combinations. The job itself does not run in that pull request, because a change to a workflow runs everything: the first change to one part shows it. The merge is for the owner. definitions/products/sharpquill.yaml is on the branch of this task. Seen at the push: GitHub counts 96 known weaknesses in the dependencies of sharpquill, 54 of them high. They were there before, and tada changes nothing about them.

2027-01-01, step 1 is done: the owner merged pull request 2 of sharpquill at 20:18:35Z (commit 9d126286). All four required checks and the four image builds had passed on it. CODEOWNERS on main is the one from the list. GitHub showed the skipped job as "Frontend ${{ matrix.app }}", which confirms the fault. protection check now finds only the four rulesets missing on sharpquill: step 2.

Criterion 4 is prepared on the branch of this task: docs/admin/repositories.md has projects with several parts, the list of refused files, checks that never report, checks that refuse the app, an older branch protection, and the token of the check. The steps were not yet followed to the end with sharpquill, so the criterion stays open. The two checks of the workflows are also what 12.24 [CI rule that refuses commits] asks for; compare its criteria when this is merged.

2027-01-01, step 2 with the yes of the owner ("Yes, step 2"): the four rulesets are active on sharpquill, and protection check finds no difference there. The exceptions are only those of administrators, for pull requests, and always for tags. The four required checks are in the rulesets, and passed on main (9d126286). The old branch protection still stands beside them; a copy of its settings is in the private directory of the pilot, for step 3. The rulesets demand all that it does.

2027-01-02: the pilot runs adb0d85c since 2027-01-01, updated for the trial night of TASK-30 and not by this task; its proof passed at 20:36:56Z (48 checks). So two of the three parts of criterion 2 are there: the version with the .NET provider, and the proof. The snapshot of sharpquill is missing. Changes to the plan:
- Steps 11 to 13 no longer wait for an update of the servers.
- Step 8 becomes a second, smaller update, recommended before step 14. It brings the product file, so that the pilot watches the rules of sharpquill, 63.12 [View of capabilities] and 21.36 [No git login for planner and reworker], with migrations 66 and 67.
- Before it, run the suites that #241 required and that no run on this machine covers: scoreboard-test, gates-test and environment-test.
- Step 7 can be done now: ProtectionDiffers fires for CODEOWNERS of market-radar and tada-rehearsal.
- Version 3 of the definitions still fits; version 4 is open.

make check passed on 7e6c262c.

2027-01-02, step 3 with the yes of the owner ("Yes, step 3"): the old branch protection of sharpquill is removed, after its copy was compared with GitHub and found equal. The rulesets hold on main, with the four required checks, and protection check finds no difference on any of the three products. So step 7 is done too, and not by this task: CODEOWNERS of market-radar and tada-rehearsal is that of the list again. Next: step 4, by the owner.

2027-01-02, step 4: the owner says that sharpquill is added to the GitHub App and to the token of the check. What the app may do there was read at GitHub with the key of the app. Whether the token sees sharpquill shows only when the pilot has the product file.

Read there: the app is installed on sharpquill with contents and pull requests (write) and metadata (read), as on the other products, and not on tada. It cannot write workflows or settings.

2027-01-02, step 5 with the yes of the owner ("Yes, step 5"): make github-product-test PRODUCT=sharpquill passed in 18 s. GitHub refused the app the merge of pull request 3 (405: approval, 4 of 4 checks, "Cannot update this protected ref"), moving main (422), a push to main, and a push that adds a workflow (no workflows permission). Criterion 1 is met: the rulesets are active, protection check finds no difference, and the three attempts were refused.

2027-01-02, step 11 with the yes of the owner ("Yes, step 11"), not done yet: Forgejo refused to create the repository, status 403, because the token of tada-run-admin has no write:organization. Nothing was created. It needs a token for this one action, as pilot platform-config makes one for itself and deletes it at the end. That is a stronger token than the one in use, so the owner is asked first. docs/admin/repositories.md does not say how the empty repository is made; add it when it has worked.

2027-01-02, step 11 is done, with the yes of the owner to a temporary token ("Yes, temporary token"): the repository mstarch-dk/sharpquill on the Forgejo of the pilot is private and empty, tada-bot may write, and its rules are the same as on market-radar and tada-rehearsal. The check on the server finds no difference on either host. The token had write:organization and write:repository, lived for seconds, is deleted and was refused with 401. docs/admin/repositories.md now has the command. It was tried in this form only against stand-ins; the command that ran on the pilot did the same steps. Next: step 12, by the owner.

2027-01-02, step 12 by the owner: sharpquill is registered on the pilot since 09:05:41Z, with the data level none and no real model in work. main on its Forgejo is 9d126286, the same commit as on GitHub. integrations reaches all three repositories. Next: step 13.

2027-01-02, step 13 with the yes of the owner ("Yes, step 13"): the snapshot tada-environment:sharpquill-9d126286cb6b was built under gVisor in 2m41s and sent in 11 minutes. On the sandbox server, its layers and its description are the same as here, and it is the latest of sharpquill. Its ID differs (20c933e8 there, ff92aa10 here). Criterion 2 is met: the pilot runs adb0d85c with the .NET provider, its proof passed on 2027-01-01 at 20:36:56Z, and the snapshot is there.

A gap in the plan: the image of Postgres that the environment names is not on the sandbox server, and a run cannot fetch it. So no run on sharpquill could start yet. Recommended: fetch this one image by its checksum during the update of step 8, while the server is open, and run the proof after it. The general repair is 63.13 [Images of services].

2027-01-02, hand-over. The session that did steps 1 to 5 and 11 to 13 is archived by the owner.

- **Done:** steps 1 to 7 and 11 to 13. The pull request of step 6 is #246. Criteria 1 and 2 are met.
- **Tests before the next update of the pilot:** gates-test, environment-test and scoreboard-test, which #241 required, passed on 6d15674b (main up to #246). Not covered by it: #247 [Contract for product hosts] came later and lacks suites of its own; `make check-plan` names them. kill-test was not run for many merges; the owner decides.
- **Next, step 8, needs a yes:** the second update of both servers, from adb0d85c to main, with migrations 66 and 67 or later ones. It brings the product file. While the sandbox server is open, fetch the image of Postgres that definitions/environments/sharpquill.yaml names, by its checksum, and run the proof afterwards. Without this image no run on sharpquill can start. Look first whether another session updates the servers.
- **After it:** look whether the check of the rules sees the exceptions on sharpquill, which shows that its token was extended. Compare the 11 minimum controls with the new version. Version 4 of the definitions (step 10) is open.
- **Then the yes of the owner for each:** 14 the data level, 15 a real model, 16 the review policy and the prefix. Questions 3 to 6 are not answered. Nothing so far allows a run on sharpquill, and its data level is none.
- **Criterion 4:** docs/admin/repositories.md is on main. Still missing is that the image of a service has to be brought to the sandbox server: 63.13 [Images of services].
- **Copy of the old branch protection of sharpquill:** in the private directory of the pilot, for going back.

2027-01-02, step 8 prepared, only by reading. No yes yet. No other session updates the servers or plans to: TASK-30 did its update on 2027-01-01, and 21.19 says that it needs none.

**Step 8 with #248 merged (recommended).** The sandbox server stays closed.
1. Look: no active run, no other update, fresh backup.
2. `pilot deploy` from main. Two migrations (66 and 67, which only add tables) and no new secret so far. `setup` is not needed: nothing in deploy/ but `pilot ship` itself changed. Services stop for about a minute, and no sandbox starts until the proof has passed.
3. `pilot proof`, 5 to 13 minutes until now.
4. `pilot ship` of the image of Postgres alone, by its checksum. The snapshot is there.
5. `orchestrator-worker environments` must say ok for each line; the check of the rules must see sharpquill; alerts; the line in the private updates.txt.

Before it, on the commit that is deployed: the suites that #248 requires, pilot-test among them if `make check-plan` names it, and the migrations again.

**Step 8 without #248.** The same, but the sandbox server has to be opened with Terraform (`sandbox_maintenance`), then `docker pull` of the image by its checksum there, then closed, and the proof last. `pilot ship` of today does not work for it: 63.13 [Images of services] found that docker save loses the checksum. Two more changes of a firewall, and nothing looks whether an image is missing.

**Undo of both:** the backup, with commit adb0d85c.

**Suites.** `make check-plan` on dd1df2d0: nothing required is open for #241 to #247. `make github-contract-test` ran with the code of #247, by the owner. Still open from older merges: sandbox-test (#176), kind-gvisor-test (#176, #181, #182), kind-e2e (#232). For sandbox-test, only tests changed in internal/sandbox since its last run on 1213f9a6. kill-test is recommended and last ran on a10faced, 2026-12-29. None was run now, because 63.13 has its make check running.

**The 11 minimum controls, 99239525 compared with dd1df2d0,** by the code of each. No verdict gets worse.
- 1, 2, 3, 4, 7: the code of the control did not change. #248 changes control 1 a little: the worker may look at one image by its checksum, and fetching stays refused. Look at it again when it is merged.
- 5: stricter. Planner and reworker get a login that can only read (#242).
- 8: the code for GitHub moved behind a contract (#247). The comparison of the approved tree is the same, and both tests passed with it.
- 9: an assistant may now ask for a review, if a setting allows it, and hand in its own review as advice. It still cannot approve, release, start or stop.
- 10: two new lists of protected names; the rules on GitHub and Forgejo have them.
- 4 also has a new place with texts, the review that an assistant hands in. Its migration says that known forms of secrets are removed; no search for made-up secrets was run for it here.
- 11: a decision of a person also ends a review that is working. The budget did not change.
- 6: about the settings of each product at GitHub, not about this code. Not read again now.
The table in docs/admin/security-review.md still says 99239525. It gets this after the update, in a pull request.

**Version 4 of the definitions (step 10).** The prompts of the implementer and the worker: read the linked items first and do not trust an earlier note unchecked, and write nothing secret in the closing note, because the pull request shows it. The third file differs in a comment. Agents, gates and guides are the same. Version 3 is in force, and what judges whether it fits did not change since adb0d85c, so step 8 does not wait for version 4.

2027-01-02, the yes of the owner to step 8, in the form with #248: "Yes, after 248", to the question "May I update both pilot servers (step 8) once you have merged pull request 248?". #248 was still a draft then, so nothing was begun. The yes covers the steps written above for that form, and no opening of the sandbox server.
<!-- SECTION:NOTES:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2027-01-01T19:15:00Z by @claude

> Do the rulesets of tada replace the old branch protection of sharpquill, or stand beside it? Recommended: replace it, after the rulesets are on and compared. They contain all of it, with the same four checks, and two places can drift apart without anybody noticing.

Answered 2027-01-02T08:12:32Z by @mstarch

> Replace it. The owner on 2027-01-02: "Yes, step 3".

### Q2

Asked 2027-01-01T19:15:03Z by @claude

> May the CI of sharpquill be repaired in the pull request with CODEOWNERS, so that "Frontend web" and "Frontend admin" always report? Recommended: yes. Otherwise a change only in C# can be merged only past the required checks.

Answered 2027-01-01T19:19:28Z by @mstarch

> Yes. The owner on 2027-01-01, to step 1 of the plan, which contains it: "Yes, step 1".

### Q3

Asked 2027-01-01T19:15:07Z by @claude

> Which data level? Recommended: standard. The code is public already, and 63.10 needs a reviewer for at least one change, which is Claude; eu has no Claude. With eu, only Mistral would see it, and no reviewer could work with the models of today.

### Q4

Asked 2027-01-01T19:15:12Z by @claude

> May a real model work in the general pipeline on sharpquill? Recommended: yes, but as the last step, with Mistral as implementer and Claude as reviewer, without the tools of the backlog, only items that you release, one run at a time, and your approval for every change.

### Q5

Asked 2027-01-01T19:15:15Z by @claude

> Which review policy? Recommended: never as the default, as on market-radar, and always for the first two items, chosen for each of them.

### Q6

Asked 2027-01-01T19:15:19Z by @claude

> When are the servers updated? Recommended: once, for this task and for the trial night of TASK-30, after the product file is merged. May this session do it, or that of TASK-30?
<!-- SECTION:QUESTIONS:END -->
