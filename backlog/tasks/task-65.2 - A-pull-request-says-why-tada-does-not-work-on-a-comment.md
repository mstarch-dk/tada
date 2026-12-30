---
id: TASK-65.2
title: A pull request says why tada does not work on a comment
status: To Do
assignee: []
created_date: '2026-12-30T20:10:41Z'
labels:
  - pilot
milestone: m-2
dependencies: []
references:
  - internal/promotion/feedback.go
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
parent_task_id: TASK-65
priority: low
type: enhancement
ordinal: 181000
workflow_history:
  - at: '2026-12-30T20:10:43Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Found on the pilot on 2026-12-29, in 21.24 [Security review of the general pipeline]. The owner wrote a comment on pull request 6 of tada-rehearsal. tada stored it and then refused the run, because a real model in work was not allowed there and the data level was none. The refusal was right, but only the log of orchestrator-worker has it. On GitHub it looked as if tada had missed the comment, although the text of the pull request promises an answer within minutes.

tada already writes on a pull request when its rounds are used up and when it does not repair a conflict (say in internal/promotion/feedback.go). The same is missing for a run that may not begin. orchestrator-worker knows the reason, and only integrations can write on GitHub.

The pull request can be public, so the reply names the general reason and who can change it, and no setting, address or name of a server. Not here: people who may not write to the repository. tada ignores them on purpose (T22), and a reply would let a stranger make it post.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 When a comment that counts starts no run because the repository does not allow it, such as by its data level or the permission for a real model, tada says so on the pull request, with the general reason and who can change it
- [ ] #2 The reply says that the comment is kept, and work on it begins by itself when the reason is gone
- [ ] #3 There is one reply for each reason and pull request, also after a restart and many attempts; a test shows it
- [ ] #4 A comment by somebody without write access, or by a program, still gets no reply
- [ ] #5 The reply has no text of an agent or of the comment, and no internal setting or address
- [ ] #6 A run that only waits its turn, such as for a free place or the budget of the day, gives no reply that sounds like a refusal
- [ ] #7 The guide for users says what the reply means and what to do
<!-- AC:END -->
