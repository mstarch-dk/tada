---
id: TASK-21.18
title: 'Live steering: pause, resume and takeover'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:38Z'
updated_date: '2026-12-27T19:20:37Z'
field_updated_at:
  status: '2026-12-27T19:20:37.881Z'
  assignee: '2026-12-27T08:41:47.887Z'
  labels: '2026-12-23T20:38:52.109Z'
  content: '2026-12-27T19:20:37.881Z'
labels:
  - phase-2
  - tools
  - ui
milestone: m-2
dependencies:
  - TASK-21.5
references:
  - plans/01-platform-plan-v3.md
  - internal/bugfix/README.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 67180
workflow_history:
  - at: '2026-12-22T07:39:39Z'
    status: To Do
  - at: '2026-12-27T08:41:47Z'
    from: To Do
    status: In Progress
  - at: '2026-12-27T09:55:09Z'
    checked: {ac: [1]}
  - at: '2026-12-27T19:16:55Z'
    checked: {ac: [2, 3, 4, 5]}
  - at: '2026-12-27T19:20:37Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A person can already send a message to the agent of a step and interrupt it, but only on the command line. Plan v3 section 7 also wants pause, resume and takeover, where a person continues on the branch of the run, with their own assistant on their own machine (ADR-0040). Taking over uses "take an item" of the shared backlog (29.2), so that tada and the person never work on it at the same time.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A person can pause and resume a run by a signal, and a paused run holds no sandbox
- [x] #2 Takeover stops the agent, makes the person the one who has the item, and gives them access to the branch of the run
- [x] #3 A person can continue on the branch on their own machine and hand it back, and the result passes the same gates and the reviewer
- [x] #4 Every intervention is recorded with person, time and step, and 21.25 counts such a change as changed by a person
- [x] #5 A message, an interruption, a pause, a resume and a takeover are possible on the page of a run too
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Agreed with the owner on 2026-12-27: two pull requests, one after the other.

PULL REQUEST 1: pause, resume, and steering on the page (criteria 1 and 5, and 4 for these)
1. A pause is a third kind of wait, next to a plan and a question. It uses what 30.4 [Modes] and 21.15 [Clarification loop] built: the run is `waiting`, without a sandbox, credentials or a place, and its workflow sleeps until the signal `wake`. New is only how it gets there.
2. Migration: `run_holds` has what a person asked of a run that works, until it is in effect. `run_waits` takes the kind `pause`, with who and why. `agent_runs.for_pause` tells a pause from an interrupt, which ends the run.
3. An agent that changes code stops at once, and its work goes to the branch of the run. Gates and a reviewer finish their step. The worker sends the signal `pause`, and the workflow looks before its next step whether the database has a pause. Old histories have no such signal, so they still replay.
4. A resume lets the run wait for a place like after an answer. A new agent goes on with the work so far, on the same main, and the try does not count twice.
5. `tada pause`, `tada resume run`. On the page of a run: message, interrupt, pause, resume, and a list of who stepped in, when and at which step, from the audit log. A paused run also stands on Waiting for me and in `tada status`.
6. Tests: the workflow with fake activities, the rules in the database, and one real run that is paused while its agent works and holds nothing.
7. Docs, diagrams, ADR-0040, threat model.

PULL REQUEST 2: takeover (criteria 2, 3, 4)
1. A fourth kind of wait. The item goes to the person with "take an item", and back to tada at the hand-back. A run that waits for a plan, an answer or after a pause can be taken over too.
2. The worker puts the change so far into object storage. `tada takeover` makes a branch from it in the person's own clone, and `tada hand-back` sends their change through api. No login for Forgejo.
3. The change of the person takes the way of an agent's patch: the same commit step, limits, protected files, gates and reviewer. A failure goes to the agent, and without a try left back to the person.
4. The scoreboard counts a merged change with a hand-back as changed by a person. Nobody approves what they took over, while somebody else can.

PULL REQUEST 2, in detail (2026-12-27)
1. Migration 00054: run_waits takes the kind takeover, run_holds says whether it is one, and takeovers has the change for the person and the one that comes back. Both are deleted with the run.
2. A run that works is taken over like it is paused: the agent stops at once, gates and a reviewer finish their step. A run that waits, or has no place again yet, is taken over at once. The item goes to the person in the same transaction and keeps its release.
3. The worker prepares the change, because api cannot reach Forgejo. 'tada takeover' makes a branch with one commit of tada from the same main in the person's own clone, and compares the tree. It never touches files that are checked out.
4. 'tada hand-back' sends the difference between that commit and the person's last one. The worker commits it like the patch of an agent and compares the tree. The round of the loop begins again without its agent, so the gates and the reviewer judge the change. That is not a try.
5. If no try is left, or the gates refuse the change for good, or it cannot be committed, the run goes back to the person with the reason.
6. Page: take over, who has the run, the commands, give it back to tada. Scoreboard: a merge counts as edited if a change of a person landed.
7. Tests: workflow, database, client against a real git repository, one real run end to end, the kill test, and a look at the page in a browser.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: takes over the steering on the pages from 21.21, which is archived.

Part 1 of 2, https://github.com/mstarch-dk/tada/pull/179: pause, resume, and steering on the page of a run. make check passed at f492989.

- Criterion 1: TestPauses pauses two real runs while their agents work, and finds no sandbox and no user that can log in. TestKillPause kills the worker meanwhile.
- Criterion 4 is met for message, interrupt, pause and resume (page, tada show, audit log). Takeover and the count in 21.25 [Scoreboard] follow in part 2.
- Criterion 5 is met but for the takeover.
- The commands are 'tada pause run' and 'tada resume run', next to 'tada resume repository'.
- A run that has no place yet can be paused too: it then gets none.
- Part 2 can use run_holds and run_waits with another kind, and Commit with the patch of a person. See internal/bugfix/README.md.

Part 2 of 2, https://github.com/mstarch-dk/tada/pull/180: takeover and hand-back.

- Criterion 2: TestTakeover takes over a real run while its agent works; the person has the item, and gets the change as a branch in their own clone. TestKillTakeover kills the worker meanwhile.
- Criterion 3: in TestTakeover the change goes back through the real gates and the reviewer, one with a protected file is refused, and an agent repairs what a gate found.
- Criterion 4: page, tada show and audit log have person, time and step. The database test of the scoreboard counts such a change as changed by a person.
- Criterion 5: tests of the pages, and a look in a browser at pause and takeover on 2026-12-27.
- Migration 00054 stands behind that of TASK-42 and gives the roles of the services their rights.
- make check did not pass as a whole, and the owner decided on 2026-12-27 to mark the pull request ready without it. dev-e2e failed twice in TestEval, because Docker had no free network addresses; its other tests passed. bugfix-test passed at 9095eee, before the roles of TASK-42, and was stopped on f2e48d3 before TestTakeover. So the takeover has not run from end to end with these roles; make migrations-test compares their rights with the queries.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
A person can pause a run, let it go on, or take it over: from its page, or with tada pause, tada resume run and tada takeover. A paused or taken run holds no sandbox. After a takeover the person has the item, gets the change so far as a branch in their own clone, and gives theirs back with tada hand-back. It passes the same gates and the reviewer as the change of an agent, and the scoreboard counts it as changed by a person. Pull requests 179 and 180. Open: TestTakeover has not run with the database roles of TASK-42 yet, so the consolidated test at the end of epic 21 has to include bugfix-test. dev-e2e failed in TestEval, because Docker had no free network addresses.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-27T08:45:21Z by @claude

> One pull request or several?

Answered 2026-12-27T08:45:24Z by @martin

> Two, one after the other: pause and resume with the steering on the page of a run, then takeover, handing back and the count.

### Q2

Asked 2026-12-27T08:45:25Z by @claude

> What does a takeover give a person access to?

Answered 2026-12-27T08:45:28Z by @martin

> The change only, through the tada command: `tada takeover` makes a branch with the work of the agent in the person's own clone of the product, and `tada hand-back` sends their change. No login for Forgejo and no new password. They see no more than the page of the run shows, and need their own right to read the product.

### Q3

Asked 2026-12-27T08:45:30Z by @claude

> Who repairs a change that a person handed back and that fails a gate or the reviewer?

Answered 2026-12-27T08:45:35Z by @martin

> The agent, with the tries that the run has left. If none is left, the run goes back to the person with the reason, instead of ending.

### Q4

Asked 2026-12-27T08:45:37Z by @claude

> What happens to a step that works when somebody pauses?

Answered 2026-12-27T08:45:41Z by @claude

> Default: an agent that changes code stops at once, and its work so far goes to the branch of the run. Gates and a reviewer finish their step first, and the run waits before the next one. Reason: their result is worth keeping, and starting them again would cost the same time and money twice.

### Q5

Asked 2026-12-27T08:45:43Z by @claude

> On which main does a paused run go on?

Answered 2026-12-27T08:45:47Z by @claude

> Default: on the one that it began with. Reason: a pause can come between the gates and the reviewer, and another main would make their results worthless. Newer changes on main are the matter of the promotion, as for a run that was never paused.

### Q6

Asked 2026-12-27T08:45:48Z by @claude

> Who may pause and resume, and does it count as steering?

Answered 2026-12-27T08:45:54Z by @claude

> Default: an operator, and never an assistant. A pause and a plain resume do not count as steering, because the agent learns nothing from them. A message at the resume does, like tada message.

### Q7

Asked 2026-12-27T08:45:55Z by @claude

> Can a run be paused that only makes a plan of work items?

Answered 2026-12-27T08:45:59Z by @claude

> Default: no. It has no branch that keeps half of its work, and takes minutes. Stop it and start it again.

### Q8

Asked 2026-12-27T13:45:54Z by @claude

> What happens to a change of a person that cannot be committed, such as one with a protected file?

Answered 2026-12-27T13:45:56Z by @claude

> Default: it goes back to the person at once, with the reason. Reason: no agent has seen that change, because it is not on the branch, so none could repair it.

### Q9

Asked 2026-12-27T13:45:58Z by @claude

> Who can end a takeover?

Answered 2026-12-27T13:46:00Z by @claude

> Default: only the person who has the run can hand it back. Any operator can give it to tada without a change ('tada resume run') or stop it. Reason: a person who is away must not block an item for good, and nobody else has their change.

### Q10

Asked 2026-12-27T13:46:02Z by @claude

> May the person take a newer main into their branch, or rebase it?

Answered 2026-12-27T13:46:04Z by @claude

> Default: no, tada refuses a merge and a rebase. Reason: the change would then contain work of others, and gates would judge it against the wrong main. The row of the promotion brings a change to a newer main.

### Q11

Asked 2026-12-27T13:46:05Z by @claude

> What can be taken over?

Answered 2026-12-27T13:46:07Z by @claude

> Default: a run that has begun and has not ended. A run without a step has no work: stop it and take the item. A run whose change waits for a decision has ended: reject the change and take the item.

### Q12

Asked 2026-12-27T13:46:09Z by @claude

> Is the plan of the agent still used after a hand-back?

Answered 2026-12-27T13:46:10Z by @claude

> Default: yes, as a claim that the gates check, as before. A test of main that the person changed and the plan does not name makes a gate fail, and the agent then explains it in its plan or takes it back. Reason: the gates stay the same for everybody.
<!-- SECTION:QUESTIONS:END -->
