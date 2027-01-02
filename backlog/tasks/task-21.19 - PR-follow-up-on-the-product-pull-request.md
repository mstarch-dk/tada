---
id: TASK-21.19
title: PR follow-up on the product pull request
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:39Z'
updated_date: '2027-01-02T08:08:57Z'
field_updated_at:
  status: '2026-12-28T15:26:39.266Z'
  assignee: '2026-12-28T15:26:39.266Z'
  content: '2027-01-02T08:08:57.868Z'
labels:
  - phase-2
  - tools
  - pilot
milestone: m-2
dependencies:
  - TASK-21.5
  - TASK-12.20
  - TASK-30.2
references:
  - plans/01-platform-plan-v3.md
  - internal/promotion/README.md
  - docs/threat-model.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67190
workflow_history:
  - at: '2026-12-22T07:39:39Z'
    status: To Do
  - at: '2026-12-28T15:26:39Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T16:28:30Z'
    checked: {ac: [1, 2, 3, 4, 5, 6]}
  - at: '2026-12-28T17:56:01Z'
    checked: {ac: [8]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
When CI of the product fails or a reviewer comments on a pull request, a person has to start over today. ADR-0040 makes the pull request the place where a person decides, so a comment there is an instruction to tada to improve it, and closing is the rejection. Several pull requests are open at once (30.2). On the pilot nothing may connect to integrations, so it polls instead of using webhooks. Comments are untrusted text (T01).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 integrations notices a failed check or a comment of somebody with write access on each open pull request of tada, without an inbound connection
- [x] #2 Comments of others are ignored, and comment text reaches the agent only as data
- [x] #3 An agent step answers and its change passes the gates and the reviewer again; in manual a person approves the new tree, otherwise the pull request is updated, and a commit by a person on the branch is never lost
- [x] #4 A closed pull request ends the work on it, and is not opened again by tada
- [x] #5 After the last try the pull request becomes a draft that says what failed, or the item goes to a person (30.3)
- [x] #6 A repeated round does nothing twice, shown in make promotion-test
- [ ] #7 The threat model covers the comments, and after the owner's yes it runs on the pilot
- [x] #8 When an open pull request conflicts with main, tada tries once to repair it: the result passes the gates and the reviewer again and arrives as a merge commit without force and with every commit of a person; if the try fails, the pull request stays as it was and the item goes to a person
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
One pull request, a draft from the first commit. Nothing is built before the owner's yes to the whole plan.

A. How it works
- integrations only notices and stores. It polls each open pull request of tada: comments (conversation, lines, reviews with a text), the checks of the newest commit, and whether it still fits on main. It cannot start a run.
- The worker decides and starts a follow-up: a new run on the same item, from the head of the pull request, with its own tree, gates, review, cost limit and place among the runs. So stops, pauses, budgets and crashes work as for every run, and the first run stays as it ended.
- The definitions keep the control: bugfix and work get the step pr_followup after promote, with an agent, the gates and, in work, the reviewer. The follow-up run does the steps inside it. No workflow waits for GitHub (ADR-0032 point 6 stays).
- bugfix has no reviewer (ADR-0039), so there only the gates look again. work still refuses a real model until 21.24.

B. What starts a follow-up (criteria 1, 2 and 8)
- A comment of a person whose write access GitHub confirms at that moment. Bots, tada itself and others are ignored, and their text is not stored.
- A check that failed on the newest commit, once all checks have ended, and only if it does not fail on main too.
- A conflict with main itself. A conflict only with a change before it in the row starts nothing: that one may never be merged. Once it is merged, the conflict is one with main.
- tada waits until five minutes pass without a new comment and answers everything that is there in one round, also a conflict and a comment together. The first text that it reads counts; a later edit has no effect.
- The text is the input pr-feedback: marked as data, hidden characters removed, limited in size. The same holds for the output of checks.
- On a draft only a comment starts work, no failed check and no conflict, because a person finishes it. The text of a draft says today that tada changes nothing in it, and has to say this instead.
- A pause and the limits of runs hold. The ten open changes do not count a follow-up twice.

C. The new change (criterion 3)
- It is one commit on top of the head that tada saw, pushed without force. If a person pushed meanwhile, the push fails, nothing is lost, and the next round begins from their commit.
- The gates judge everything since main, also the commits of a person. A protected file that a person changed therefore sends the item to a person.
- manual: the new tree waits for an approval in tada. auto and plan: the pull request is updated if the permission still counts; otherwise it waits for an approval.
- The new promotion takes over the number of the pull request, and the old one gets the status replaced. Reverts, scoreboard and night overview then count one pull request once.
- While a follow-up works or waits, the row does not bring this pull request up to date with main, so that both do not push to it. The one exception is the follow-up itself when it repairs a conflict.
- tada writes one comment for each round: fixed words, and cleaned lines of the agent by the way of promotion.Notes.

D. The repair of a conflict (criterion 8)
- tada merges the main of now into the head of the pull request, on the branch of the run on Forgejo only. The agent finds the files with git's marks and gets their list, and the texts of both sides as data.
- The gates compare the result with that newer main, so work of others that the agent undid is in the difference and their tests run. A mark that is still there is a failed try. In work the reviewer looks again too.
- GitHub gets one merge commit: first parent the head that tada saw, second parent main. So it needs no force, every commit of a person stays in the history, and the conflict is gone. The half-finished state with marks never gets there.
- The comment of the round names the files that were in conflict, so that a person looks there first. An approval on GitHub ends with the push, as with every update.
- If main moves during the repair, the result still goes there. The next look brings it up to date, or finds a new conflict.
- Not tried, but given to a person at once: a protected file in conflict, a file that is not text, and a file that one side deleted. git leaves no mark in the last two and keeps one side without a word (tried with git 2.47).
- It counts as one of the five rounds. The same conflict is tried in one round (ADR-0040: once), with three tries of the agent. If it fails, nothing is pushed, the pull request stays open and as it was, a comment names the files, and the item goes to a person. tada tries again only after a commit or a comment of a person, not because main moved.

E. The end (criteria 4 and 5)
- Merged or closed: the follow-up stops and its work is dropped. tada opens nothing again.
- At most five follow-ups for a pull request, for comments, checks and conflicts together, each with three tries of the agent (starting values).
- After the last one, or if one fails: see question 2.

F. Tests (criterion 6) and documents
- make promotion-test: the same round twice, a stop after each step, a push of a person in between, a comment of a stranger, an edited comment, a closed pull request, the last round.
- make promotion-test for conflicts: the merge commit has both parents and the commit of a person, a push of a person during the repair, main that moves during it, a conflict only with a change before it in the row, a failed repair that is not tried again, and the files that go to a person. TestRowLeavesOut keeps its meaning for the row.
- make bugfix-test with the fake model: an answer to a comment, a hostile comment, a conflict that is solved, and one with a mark left. Answers of GitHub about checks are made up in unit tests, because the stand-in has only commit statuses.
- Threat model T01, T20, T22 and O23, guides for users and administrators, runbooks of the GitHub App and of changes side by side, promotion.md and pipeline.md, READMEs. Migration 00058.
- make check once, then ready for review.

G. Changes of ADRs, shown as text in the pull request before they count
- 0025: the read permissions of question 1. 0030 and 0032: how pr_followup runs.
- 0040: comments and the repair of a conflict are built, "Today a conflict waits for a person" goes, and the rule after the last round.
- 0010: a change in conflict with main is left out of the row and then repaired once.

H. An exception in a safety test
- TestNothingMerges forbids every address with /reviews. It has to allow exactly one that only reads, or a review with "request changes" is not seen. Approving and merging stay forbidden.

Left out
- A change that conflicts with main before it has a pull request goes to a person, as today. It is no follow-up of a pull request.
- Running a failed check again, which would need a right to write.

I. The pilot (criterion 7), proposed on 2027-01-02. The owner has not said yes to any step yet. Each step marked (yes) needs its own yes at that moment.

State, only read: the pilot runs adb0d85c since 2027-01-01, which has the follow-up, so no update is needed. make github-contract-test passed on 2027-01-01. Pull request 6 of tada-rehearsal is open, made by run 01a2c27a (work, mode manual, Mistral, with Claude as reviewer), and the owner's comment of 2026-12-29 waits there. 0 of its 5 rounds are used. The data level is none and a real model in work is refused, by the records of 2026-12-29; step 1 looks again.

Everything happens in tada-rehearsal. Highest cost: 2 euros for each round, so 6 euros for three, inside the 10 euros that all runs may cost in 24 hours. The two runs there on 2026-12-29 cost 0.10 and 0.09 euro, so below 1 euro is likely.

0. Nothing is changed: tada failures shows the class of run 01a2c694 of market-radar, which failed on 2026-12-30. This can meet criterion 5 of 21.22 [Failure classification].
1. Look: tada status, the level and the permission of tada-rehearsal, no active run, no alert that matters. Ask the sessions of 30 and 63.9 whether they use the pilot.
2. (yes, the owner at GitHub) Checks, Actions and Commit statuses to read-only for the app, and accept it for the installation: docs/runbooks/github-app.md. Opens access: tada, and whoever steals its key, can read checks and logs in every repository where the app is installed. From then on, a failed check on an open pull request of tada starts a run wherever real runs are allowed. Shown by: integrations check no longer says that it cannot answer failed checks.
3. (yes, merge by the owner) Pull request 7 of tada-rehearsal, so that make test prints no made-up secrets any more. Pull request 8 (CODEOWNERS) belongs to another session; merge it before step 4 or after step 8, not between.
4. (yes, the owner as admin) Level standard and real-model allow for tada-rehearsal. Opens access: Mistral and Anthropic see this public test code. The comment that waits starts round 1 by itself.
5. Round 1, a comment: "ensure that make lint and make build are run". The agent may answer without a change. Shown by: one run for the comment, one comment of tada, and no second run from it. If there is a change, the owner approves the new tree in tada before it reaches the pull request.
6. (yes) Round 2, a failed check and a commit of a person: a commit on the branch of pull request 6 takes the repair back, so CI fails. Shown by: a round starts by itself, the commit of the person stays in the history, the gates and the reviewer look again, and CI is green after the approval of the owner.
7. (yes, merge by the owner) Round 3, a conflict: a small pull request on main changes the same lines of internal/inventory/csv.go. Shown by: one merge commit with both parents, no force push, and a comment that names the file.
8. (yes, the owner as admin) Close the access at once after the last round, also if something failed: level none and real-model refuse. Then the owner merges or closes pull request 6, and tada records it.
9. Record the runs, their cost and the result here; correct the sentences "nobody has done this with the real app yet" in docs/runbooks/github-app.md and "tested only with a stand-in" in docs/guide/decide.md; tick criterion 7.

Stop, close the access and report if: a round does something that is not listed here, a run reaches its cost limit, anything is pushed without the approval of the owner, or a commit of a person is lost.

Not shown by this: several pull requests at once, a comment of a stranger (only the owner may write there; promotion-test covers it), and the end after five rounds.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: changed for several open pull requests, closing as rejection, and drafts (ADR-0040).

2026-12-28: the owner wants conflicts with main repaired here (question 4), so criterion 8 and part D of the plan are new. Still open: questions 1 to 3, and the owner's yes to the whole plan with the exception in TestNothingMerges.

2026-12-28: the owner said yes to the plan, with the exception in TestNothingMerges that only reads reviews. The yes came through the coordinating session. Not covered: how a conflict is repaired (part D, no code before their yes), the wording of the ADRs, the pilot and the settings at GitHub.

State on 2026-12-28, pull request 199 (draft):
- Built: parts A to C, E and H of the plan. Seen: make promotion-test (all 96 tests passed; the suite ended red only because a new unit test used an address that its guard does not know, repaired since), make bugfix-test RUN='^TestFollowUp|TestMaliciousComment', make migrations-test, make test, make lint.
- Criteria: 1 TestAnswer, TestChecksThatFail. 2 TestAnswerStops, TestFollowUp, TestMaliciousComment. 3 TestAnswerMeetsAPerson, TestAnswerNeedsApproval, TestFollowUp, TestFollowUpReviewed. 4 TestAnswerEnds, TestFollowUp. 5 TestAnswerFails: the item goes to a person. 6 TestAnswer stops at each step.
Left:
- Criterion 8, the repair of conflicts: the owner has not accepted its design (plan, part D). No code for it exists.
- Criterion 7: the threat model has the comments and the checks. The pilot waits for the owner's own yes, for the three new read permissions of the GitHub App (Checks, Actions, Commit statuses) and for a new signed version of the definitions.
- The texts for ADR-0025, 0030, 0032 and 0040 are proposals in the pull request.
- The full make check on the finished branch. make github-contract-test has not run with the changes: it needs the test repository at GitHub.

2026-12-28: the owner said yes to the repair of a conflict as in part D of the plan, in the same pull request, in this session: "Yes, build it". It is built: internal/promotion/clash.go decides what may be tried, internal/bugfix/followup.go (meetMain) merges main into the branch of the run, and internal/promotion/feedback.go puts one merge commit on the pull request.

State on 2026-12-28, evening: parts A to E and H are built, and criterion 8 is seen: TestConflict, TestConflictEnds, TestConflictGone, TestConflictForAPerson and TestRowLeavesOut (make promotion-test), TestConflict and TestFollowUpReviewed (make bugfix-test), TestMeet and TestMarked. make check on a0546c4f: every required suite passed except bugfix-test, where three older tests did not expect the new input pr-feedback. They are corrected, and the whole bugfix-test passed on a6b9138d, with main merged.
Left:
- Criterion 7: the pilot waits for the owner's own yes, for three rights to read of the GitHub App (Checks, Actions, Commit statuses) and for a new signed version of the definitions.
- The texts for ADR-0010, 0025, 0030, 0032 and 0040 are proposals in pull request 199.
- Skipped: kind-e2e, kill-test, make github-contract-test. No test stops the worker while it merges main at the start of a repair.
- Pull request 199 (migration 00058) has to be merged before 201 (00059), or gets the number 00060.

2026-12-30, from 21.24 [Security review of the general pipeline]: make github-contract-test last passed on 2026-12-26, before this task changed how tada reads checks at GitHub and 30.3 [Drafts and night overview] added drafts. Run it before the next update of the pilot. It needs the test repository tada-promotion-test and one approval of the owner there. No comment has started a run on the pilot yet: the only one was refused, see 65.2 [Pull request says why a comment waits].
<!-- SECTION:NOTES:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-28T15:26:40Z by @claude

> 1. May the GitHub App get the read permissions Checks and Actions? Without Checks, tada cannot see a failed check; without Actions, the agent gets only its name and not the log. Whoever steals the key could then read logs too. The owner would click it at GitHub before the pilot. Recommended: yes, both.

Answered 2026-12-28T15:41:21Z by @claude

> Yes, both, as recommended. The owner sets them at GitHub. The owner's words on 2026-12-28, in the coordinating session: "yes to the rest of the PR follow-up plan".

### Q2

Asked 2026-12-28T15:26:41Z by @claude

> 2. What happens after the last round? Recommended: the pull request stays open and says what failed, and the item goes to a person. Making it a draft needs GitHub's GraphQL interface, which can also merge and which a test forbids in tada's code.

Answered 2026-12-28T15:41:22Z by @claude

> As recommended: the pull request stays open and says what failed, and the item goes to a person. Same yes of the owner, 2026-12-28.

### Q3

Asked 2026-12-28T15:26:43Z by @claude

> 3. Does every comment of somebody with write access start work, or only one that names tada? Recommended: every one, as criterion 1 says. The price: two people who talk to each other there also start a round.

Answered 2026-12-28T15:41:23Z by @claude

> As recommended: every comment of somebody with write access. Same yes of the owner, 2026-12-28.

### Q4

Asked 2026-12-28T15:26:44Z by @claude

> 4. Does the repair of a conflict with main belong here? Several documents promise it for 21.19, but no criterion asks for it. Recommended: a task of its own afterwards.

Answered 2026-12-28T15:40:45Z by @claude

> Yes, in this task. The owner's words on 2026-12-28, in the coordinating session: "conflicts with main should be attempted".
<!-- SECTION:QUESTIONS:END -->
