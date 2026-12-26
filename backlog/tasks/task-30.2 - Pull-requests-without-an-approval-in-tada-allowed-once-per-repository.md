---
id: TASK-30.2
title: Pull requests without an approval in tada, allowed once per repository
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T21:07:51Z'
updated_date: '2026-12-26T18:00:58Z'
field_updated_at:
  status: '2026-12-26T18:00:58.469Z'
  assignee: '2026-12-25T10:52:25.370Z'
  content: '2026-12-26T18:00:58.469Z'
labels:
  - promotion
  - security
dependencies:
  - TASK-30.1
  - TASK-21.26
  - TASK-21.12
references:
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
  - docs/threat-model.md
parent_task_id: TASK-30
priority: high
type: feature
ordinal: 87000
workflow_history:
  - at: '2026-12-22T21:07:52Z'
    status: To Do
  - at: '2026-12-25T10:52:25Z'
    from: To Do
    status: In Progress
  - at: '2026-12-26T17:31:31Z'
    checked: {ac: [1, 2, 4, 5, 6]}
  - at: '2026-12-26T18:00:58Z'
    from: In Progress
    status: Done
    checked: {ac: [3]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The approval in tada also protects against agent code in CI (T11) and against carrying something out through a public pull request (T26). ADR-0040 replaces it by conditions of the repository, which the owner confirms once. Without this permission every item is manual.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Only the owner allows auto and plan for a repository, and tada refuses while one of the three conditions of ADR-0040 is not met
- [x] #2 Several pull requests per repository are open at once, at most ten, and then no new item begins
- [x] #3 tada never merges, approves or switches on auto-merge, shown in a test and against the rules on a test repository
- [x] #4 For a public repository, agents get only items that are marked as public
- [x] #5 The repository of tada stays manual
- [x] #6 Threat model, validator and promotion diagram are updated
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
**Proposed on 2026-12-25. The owner decides on Q1 to Q3 before code changes.**

### What the code of today says about the notes of 30.1

| Note of 30.1 | Today (57c0616) |
| --- | --- |
| One promotion for each repository, through staging/main | Still so: the index one_promotion_at_a_time, `active` and `next` in keeper.go, `Load` and promotes_the_approved_tree |
| Runs start at the tip of staging/main | Still so, and in more places since 21.15: `Start`, `Baseline`, `Resume`/`follow` (wait.go), `contextFiles`, and `approval`, which judges again when staging moved |
| The gates run only inside a run | Still so. `guard` refuses a run that has ended, and each result belongs to a step of a run |
| *New since* | 21.27 [Checks by type] added gates that only warn. 21.32 [Approving in spite of gates] and 21.16 [Acceptance traceability] now change `Load`, api.go and the approval, and 21.32 has migration 00040 |
| *Missing* | Nothing marks an item as public. No service knows whether a repository is public or what its CI reaches: the readiness report is a file, and `protection check` writes only metrics |

### Four pull requests, in this order

Each one leaves tada working. Nothing opens without an approval before the last one.

1. **The permission.** Little overlap with 21.32 and 21.16, so it can begin now.
   - The owner (role admin, login of the last hour, as for the models of ADR-0043) allows or ends unattended work for a repository, on the command line, with a reason and an entry in the audit log. An assistant or a service cannot.
   - `integrations` checks the three conditions with the rights that its app has already, before the permission and again in its rounds: the workflows that a branch of tada can start name no secret and get no right to write; the rules on `main` are there; and for a public repository only public items reach agents. If one no longer holds, or GitHub does not answer, the repository counts as manual, and `tada status` says why.
   - What the app cannot see, the owner confirms by name: who has an exception from the rules, and the default rights of the CI token. `protection check` goes on watching the first.
   - An item can be marked as public, only by a person. A later change by an assistant or an agent ends the mark, like the release. The view agent_items applies it, so parents, blockers, links and search follow the same rule.
   - tada's own repository is refused in code, whatever the settings say.
2. **Changes side by side.** After 21.32 has landed.
   - `main` on Forgejo is a plain copy of the product's main and only moves forward; runs start there. The branch and tree of a run are its delivery. staging/main, its replay and repair-staging.md go away.
   - The keeper follows every open promotion. The index becomes one active promotion for each run. An approval belongs to the tree of the change alone.
   - At most ten open pull requests for each repository. Runs under way count, so that the number is never exceeded; then no new item begins.
   - Going over: what waits in staging/main is merged or rejected first. The new version refuses to start its new way for a repository where something still waits, and says what.
3. **The prepared row.** As in dev/sidebyside/row.go.
   - A workflow of its own runs the gates for each foreseen main, after a run ends and when main moved. The results are found by tree and environment.
   - After a merge, only the next pull request is brought up to date, with a signed merge commit and without force, so a commit of a person is never lost. The branch `candidate` is published on Forgejo.
   - A change that conflicts or fails only together with others stays open as it is, with the reason in tada. The text on the pull request and the repair are 30.3 [Drafts and notes].
   - While pull requests are open, tada looks more often than once a minute.
4. **Without an approval.**
   - A promotion names either an approval or the permission, and a constraint in the database demands one of them. `Load` still asks for every gate and a real model.
   - Until 30.4 [Modes], a person chooses for each run whether it goes without an approval; the default stays manual.
   - A test shows that no call of tada merges, approves or switches on auto-merge. `make github-contract-test` shows it against the rules of the test repository. That one needs the owner.
   - T11, T26 and rule 3 of the lethal trifecta, the validator, and promotion.md.

### Criteria

| Criterion | Shown by |
| --- | --- |
| 1, 4, 5 | Pull request 1, with tests for each condition; 1 is complete with 4 |
| 2 | 2, and again with 3 |
| 3 | 4 |
| 6 | Each for its part, complete with 4 |

`make check` once for each pull request. Each updates its docs, runbooks and diagrams, and ADR-0010 and 0040 get dated notes.

### Part 2 in detail, checked against the code of 66c8068 on 2026-12-25

| Point | How |
| --- | --- |
| main on Forgejo | `integrations` copies the product's main there in each round, with an ordinary push. If the product's history was rewritten, the push is refused, nothing new opens there, and the log says so. `internal/stagingsync` goes away |
| A run | Starts at main on Forgejo. Its last commit and tree are the delivery (runs.staging_commit and staging_tree keep their names). `Deliver` publishes nothing and never sends the gates again. The loop for a staging that moved stays in the workflow only so that recorded histories replay |
| A pull request | One commit with exactly the approved tree on the main that the run began from. So its difference on GitHub is what the person approved, also when main has moved since |
| main moves | A change that waits and still fits stays as it is, with its results and its approval. One that conflicts, or that main has already, goes to a person, as today. **An open pull request stays open.** GitHub refuses the merge until the branch is up to date. Until part 3, a person does that with the button on GitHub |
| Ten | Places of a repository: runs that work, changes that wait for a decision, and open pull requests. So an approval always leads to a pull request, and ten is never exceeded. A run that waits for an answer has no place. Runs with a made-up model or agent, and those that only plan, never become a pull request and do not count. The keeper checks the number again before it opens one. `tada status` says when a repository is full |
| Going over | A repository has a time since when its changes stand alone, empty for each one from before migration 00043. `integrations` sets it when nothing real waits in staging/main any more. Until then no run begins there, no change can be approved or promoted, and `tada status` names the items to merge or reject. Pull requests that are open are followed |
| Runs from before | One that waits for an answer goes on from the new main. One that works while the version changes goes to a person, because its base is not on main. So: pause, let runs end, then update |

The index is one active promotion for each run. Migration 00043; step B of 21.23 [General pipeline] has not taken it yet.

### Part 3 in detail, checked against the code of 9345b6c on 2026-12-26

| Point | How |
| --- | --- |
| Who does what | `integrations` makes the row in each round and publishes it. `orchestrator-worker` has the sandboxes, so it runs the gates. They meet in the database: `row_places` says what the row looks like now, `row_checks` what the gates found. Migration 00047, if it is still free |
| The order | First the open pull requests, the oldest first. Then the changes that wait for a decision and that a person can approve as they are: no problem in `Load`, and no failed gate or finding that nobody has accepted. Made-up runs are never in it |
| What is judged | Each change on the foreseen `main` before it: Base is that `main`, Commit is that `main` with the change. So each round judges one change, and the state after it is known |
| Which gates | Those that applied to the change in its own run, with its type, its criteria and the plan of its agent. So a refactoring needs no failing test here either. What its approver accepted (`in_spite_of`) does not count again. The reviewer does not work again: its opinion, like the approval, is about the change and not about its neighbours |
| When a result counts | A tree that passed counts in any order of the row, and so does the tree that the run itself delivered. A refusal counts for this change on this base. The gates try twice before they refuse, because a test can be unstable. A new snapshot of the environment is tested anew |
| Where results are | As steps `row-baseline` and `row-gates` of the run of the change, with their evidence. So they are kept and deleted with the run, and its page shows them. A run that has ended gets no other steps |
| How many at once | One change at a time for the whole installation. The sandbox of a row waits for memory like every other. A pause holds the row back |
| After a merge | Only the first pull request of the row is updated, and only when its tree has passed: a merge commit with the head of the branch and the `main` of now as parents, signed by GitHub, without force. If somebody pushed meanwhile, GitHub refuses it, and the next round makes the row again with their commit |
| The approval | It stays, because it is about the change. The update adds nothing but what the product's `main` has already. An update never has a change of the row in it, so nothing that nobody approved gets to GitHub |
| Left out | A change that conflicts, or whose gates refuse it, stays as it is. `tada status` says why, and with which changes before it |
| `candidate` | The last state of the row, as a branch on Forgejo, with an ordinary push. The worker finds all states of the row through it: a branch for each state (ADR-0010) could not be deleted again, because the rule for all branches forbids it. When the branches of deleted runs go (ADR-0029), it goes too, because it has their commits, and the next round makes it again |
| Looking more often | Every 10 s while a pull request is open, and slower with more of them, so that this never takes more than 1800 of the 5000 calls that GitHub allows in an hour |
| dev/sidebyside | Goes away with its test: the row is in `internal/promotion` now, and its cases are in `make promotion-test` |

Not decided by a test here: whether the owner can approve after an update with "Require approval of the most recent push". GitHub asks for an approval of somebody else than the last pusher, and that is then tada's app and no longer the owner, so it should get easier than with the button. `make github-contract-test` gets this case; the owner has to run it.

### Part 4 in detail, checked against the code of e768e0a on 2026-12-26

| Point | How |
| --- | --- |
| The choice | `tada start --without-approval` and `tada run --without-approval`, stored as `runs.without_approval`. The default is no, and a released item that tada starts by itself always needs an approval until 30.4 [Modes]. The start is refused, with the reasons, while the permission or one of its conditions is missing, and for a run that only plans or uses a made-up model |
| The permission as a row | `unattended_permissions` keeps its history: an id, and `ended_at` instead of a deletion. So a promotion can name the permission that let it go, also after the owner ended it. Migration 00049 |
| The constraint | `promotions` has either `approval_id` or `permission_id`, never both and never none. Without an approval, further keys demand that the run was started that way, that the tree is the one it delivered, and that the permission is of this repository |
| Who decides | `Load`, as for an approval: every gate, the review and a real model. In addition: the permission counts now, the run began after it, and in a public repository the item still has its mark. Nothing may be open that a person would have to accept: a failed gate, a finding of the reviewer that blocks, or a file whose content tada cannot show |
| When something is missing | The change waits for an approval, as in manual. `tada review` and the page of the run say why. Nothing is withdrawn |
| The last moment | The same is asked again right before the pull request opens. If the permission is gone, tada removes the branch, takes the promotion back, and the change waits for a person. An open pull request stays open when the permission ends: a person decides about it on GitHub |
| The text on GitHub | It says that nobody has looked at the change in tada, and lists criteria that no test shows. The notes come with 30.3 [Drafts and notes] |
| The closing note of the agent | Stays hidden from other agents, because no person has read it |
| The row | Sorted by the number of the pull request. A change without an approval gets its pull request in the round in which it is seen, so it stands in front of those that wait for a person |
| Rejecting | An approver can still reject in tada, and tada closes the pull request. An approval is refused once the pull request is open |
| tada never merges | Three proofs. A unit test reads the code for the ways in which GitHub merges, approves or switches on auto-merge. `make promotion-test` records every call to the product in the whole suite and allows only a short list. `make github-contract-test` tries all three as the app |
| Rule 3 of the trifecta | The validator learns which tools read only what the permission limits. A pipeline with a tool that reads other private data cannot start without an approval. The step `human_approval` stays in the pipelines: it delivers the change, and the run says whether a person is awaited |
| tada itself | Stays refused in `Unattended.Conditions`, with a test that writes the permission into the database |
| dev/sidebyside | Deleted, with its target and its rule. Its measurements move to a dated note in ADR-0010 |
| The pilot | The runbook gets the way over: the rule for tags (TASK-46), the update, then the permission. Without the permission nothing changes |

All of this stays within the approved plan. One point is stricter than ADR-0040: a file that tada cannot show waits for a person, because nothing else looks into it.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: 21.12 [Dependency and licence gate] has to exist first, by decision of the owner: in auto its checks decide about a new package.

2026-12-25, part 1 of 4 (https://github.com/mstarch-dk/tada/pull/134): the permission, its conditions and the public items are built. Nothing opens without an approval yet. Decided on the way: the mark public needs the role approver, because the approval is what kept private text from GitHub until now. The rule for public items follows the permission and not its conditions, so that a run cannot read everything while a condition is lost. For part 4: a run without an approval must have begun after the permission, and its item must still be public when the pull request opens. Migration 00041 leaves 00040 to 21.32 [Approving in spite of gates]: if this one is merged first, 21.32 needs a higher number.

Part 2 of 4, changes side by side, 2026-12-25 ([PR 138](https://github.com/mstarch-dk/tada/pull/138)):

- Built: main on Forgejo is a plain copy of the product's main, and each run begins there. The end of the branch of a run is its change. The keeper follows every open promotion, and the index allows one active promotion for each run. The pull request is one commit with the approved tree, on the main where the run began.
- internal/stagingsync, make staging-test and docs/runbooks/repair-staging.md are gone. The new runbook changes-side-by-side.md has the way over and what to do when the product's history was rewritten.
- An approval belongs to the tree of the change and stays when main moves. A waiting change that no longer fits goes to a person. An open pull request stays open.
- At most ten changes of a repository are open (runcontrol.MaxOpenChanges). Runs that work and changes that wait for a decision count, so the number is never exceeded. Runs that wait for an answer, made-up runs and plans do not count.
- Going over: repositories.side_by_side_at stays empty until nothing real waits in staging/main. Until then no run begins and nothing new is promoted; tada status says HELD with the items.
- Criterion 2, the part of this step: TestSideBySide, TestProductMoves, TestTenAtMost, TestGoingOver and TestCopyOfMain in make promotion-test, TestOpenChanges in make runcontrol-test, TestTwoRunsAtOnce in make bugfix-test.
- Left for part 3: tada's gates do not test a change together with a newer main. Until then a person presses Update branch on GitHub, and only GitHub's CI sees both.
- Not tried on GitHub: with "Require approval of the most recent push", whoever presses Update branch may not be able to approve alone. Recommendation: update the pilot only together with part 3. Nothing was changed on the pilot.

2026-12-25, part 2: the migration is 00044, because step B of 21.23 [General pipeline] has 00043 (the owner decided that 137 is merged first). Two branches with the same number do harm on the local stack: the database had 00043 of the other branch, goose skipped this one without a word, and no run began. The first make check (on 8eb2c70) failed for that in dev-e2e, where the database log shows it; kind-e2e failed in the same way.

2026-12-25, part 2, checks: make check passed on c37d82a, after 137 was merged in; both end-to-end suites pass with migration 00044. kill-test found a fault of the tests themselves, on main since 21.8 [Gate that keeps the tests]: the made-up gates wrote another result when their step had ended already. The real gates return what is stored. Fixed here; the two Judge cases passed again, and the other cases had passed on 33a6e35.

Part 3 of 4, the prepared row, is built: pull request 145, 2026-12-26. Every change still needs the approval in tada.

What was seen working, and how (commit dfd5183, all on stand-ins):
- Criterion 2, again with the row: TestRow in make promotion-test. Five approved changes of one repository were open at once and merged one after another as squashes. Nobody pressed "Update branch", no gate worked again after the first merge, and only the next pull request got a merge commit each time. The answers of the gates were made up there. TestTenAtMost and TestSideBySide still pass.
- A change that conflicts, or that is refused only together with others, stays open as it was, with the reason in tada status, and the others go on: TestRowLeavesOut. Nothing of an unapproved change was on the product.
- A person's push at the last moment stays and is tested before the update: TestRowMeetsAPerson. Pause, crash before the update and a rejection at that moment: TestRowStops. A main that is broken itself: TestRowBroken.
- The signed way without force: TestRowSigned, with a front that plays the two calls of GitHub.
- The worker tests a state after the run has ended, with the real gates in sandboxes: TestRowRealGates in make bugfix-test. Passed trees are not tested again, a refusal counts after two tries, a pause holds it, a worker that dies goes on: TestRow, TestRowRefuses, TestRowAfterCrash.
- Old histories replay, and row-passes.json is new. The branch candidate goes with the branches of deleted runs: TestDeleteBranches.

Decided on the way:
- dev/sidebyside stays until part 4 is done. The plan above wanted to delete it now, but it has measurements and comparisons that are nowhere else.
- An update of the row does not touch the approval in tada, because it adds only what main has.
- The row uses the pipeline of the change as it is today, and not the one from the time of the run.

Only GitHub can show, and the owner has to run it: make github-contract-test with WAIT_FOR_APPROVAL=1 (docs/runbooks/github-app.md, step 4), before the pilot is updated. It shows that the app may update an open pull request, and that one approval is enough after the app has pushed last. main of the test repository needs two commits.

Left for part 4: open pull requests without an approval where the owner allowed it, with the conditions from part 1; the row then has such changes in the order of their pull requests; delete dev/sidebyside; the way over in the runbook for the pilot. The text on a pull request that is left out, and its repair, belong to TASK-30.3.

Tests: make check on dfd5183. All required suites passed: scoreboard, backlog, migrations, dev-e2e, kind-e2e, promotion, definitions, credentials, bugfix and gates. kind-e2e failed first, because the registry container had been stopped by a restart of the machine; it passed after make kind-up. main was merged afterwards without a conflict. Not run: kill-test, which is only recommended; TestRowAfterCrash covers one crash in the new workflow.

Part 4 of 4, without an approval, is built: https://github.com/mstarch-dk/tada/pull/161, 2026-12-26. All on stand-ins; nothing ran at GitHub.

How each criterion was shown:
- 1: TestUnattended in make runcontrol-test (only the owner, and only with the conditions), TestStartWithoutApproval in make backlog-test (no run starts this way while something is missing), TestNeedsPerson and TestPermissionEnds in make promotion-test (asked again until the pull request opens). The modes auto and plan themselves come with 30.4 [Modes]; until then a person chooses for each run with --without-approval.
- 2: TestTenAtMost, TestRow and TestWithoutApproval in make promotion-test, TestOpenChanges in make runcontrol-test.
- 3, NOT ticked: the part in tada is shown by TestNothingMerges (no code of tada has such an address) and by the recorder of make promotion-test (98 writing calls, only tada's own branches and pull requests). The part at GitHub needs the owner: make github-contract-test, which now also tries to approve and to switch on auto-merge as the app.
- 4: TestOnlyPublicItems and TestPublicMark in make backlog-test, TestReleasedOnlyPublic, and TestNeedsPerson for an item that lost its mark.
- 5: TestUnattended and TestNeedsPerson, with a permission written into the database.
- 6: docs/threat-model.md (T11, T20, T26, trifecta), the catalog of the validator (ReadsElsewhere, TestReadsElsewhere), docs/architecture/promotion.md and two posters.

Decided on the way:
- What a person would have to accept makes the change wait for an approval: a gate that failed, a review that blocks or is missing, a file that tada cannot show. ADR-0040 wants to list it on the pull request instead, which is 30.3 [Drafts and notes].
- A change that goes without an approval cannot be approved in tada, only rejected, so each promotion has one ground.
- If the permission ends before the pull request is open, the branch goes away and the change waits for an approval. An open pull request stays.
- The closing note of such a change stays out of sight of later agents.
- Items that tada starts by itself keep the approval until 30.4.
- dev/sidebyside is deleted, and its measurements are in ADR-0010.

Tests: every required suite passed. runcontrol, scoreboard, migrations, both kind suites on 1ab3342; web, mcp, backlog, dev-e2e, promotion, bugfix on 17acd06. Afterwards only merges of main without code of this part. Not run: kill-test, only recommended. mcp-test failed twice on a busy machine, and on main too: with the race detector, TestSizeOfArguments needs most of the 8 seconds that the gateway has.

Criterion 3 at GitHub, 2026-12-26: make github-contract-test ran with the yes of the owner, and TestGitHubContract FAILED, because no approval arrived in the 10 minutes it waits. Before that GitHub refused the app: to merge without an approval, to approve its own pull request, and to switch on auto-merge. The last one only because auto-merge is off in the whole test repository, so it says nothing about a repository that allows it. Not reached: merge with an approval, push to main, a workflow, a rule. The criterion stays open until the test has passed with the approval.

Criterion 3 at GitHub, 2026-12-26, second try: TestGitHubContract PASSED on tada-promotion-test with the approval of the owner. GitHub refused the app: to merge before and after the approval (the second time only because updates of main are restricted), to approve its own pull request, to push to main, to add a workflow and to make a rule. Two runs before it failed: no approval came in time, and the owner merged the test pull request by hand.
The criterion stays open for auto-merge alone. GitHub refused that only because it is off in the whole test repository, and in market-radar it is on (tada-rehearsal: off). So it is not shown that GitHub refuses the app there. tada has no code that asks for it (TestNothingMerges). Recommendation: the owner switches auto-merge off on market-radar, which makes it like the repository that was tested.

Criterion 3 met on 2026-12-26: with the yes of the owner, auto-merge was switched off on market-radar, and GitHub confirms it. Every product now has the setting that the test repository had when TestGitHubContract passed. Not shown, and not needed for these: what GitHub does in a repository that allows auto-merge. Nothing in tada checks this setting, so it has to be off by hand on each new product.
<!-- SECTION:NOTES:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-25T10:52:25Z by @claude

> Is 30.2 delivered as four pull requests: the permission, changes side by side, the prepared row, without an approval? Recommended: yes, and the first one begins now, because it hardly touches what 21.32 and 21.16 are changing.

Answered 2026-12-25T11:32:01Z by @owner

> Yes, as recommended: four pull requests, the permission first. Decided by the owner on 2026-12-25.

### Q2

Asked 2026-12-25T10:52:26Z by @claude

> From when do agents get only public items of a public repository? Recommended: from the moment the owner allows unattended work there. In manual a person still sees everything before it goes to GitHub. The stricter way is always, and then every item of market-radar has to be marked before its next run.

Answered 2026-12-25T11:32:01Z by @owner

> As recommended: once the owner allows unattended work there. Decided by the owner on 2026-12-25.

### Q3

Asked 2026-12-25T10:52:26Z by @claude

> How does tada check the conditions? Recommended: integrations checks again and again what its app can see already (workflows, rules on main), and the owner confirms once the two things that it cannot see (exceptions from the rules, default rights of the CI token). The other way is to give the app the right to read the administration of the repository.

Answered 2026-12-25T11:32:02Z by @owner

> As recommended: the owner confirms the two once, and the app gets no more rights. Decided by the owner on 2026-12-25.
<!-- SECTION:QUESTIONS:END -->
