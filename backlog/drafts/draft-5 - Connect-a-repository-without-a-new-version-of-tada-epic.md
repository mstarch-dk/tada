---
id: DRAFT-5
title: Connect a repository without a new version of tada (epic)
status: Draft
assignee: []
created_date: '2026-12-28T19:35:12Z'
updated_date: '2026-12-29T19:47:08Z'
labels:
  - epic
  - beyond-pilot
dependencies: []
references:
  - docs/research/beyond-the-pilot.md
  - docs/admin/repositories.md
  - docs/user-stories.md
priority: high
type: feature
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A daily tool works on more than one product. Today docs/admin/repositories.md needs work by hand in several places. The environment and the rules of a product are files in tada, so each new repository needs a new version of it. A private repository does not work at all, because nothing can clone it. User story 1 has these gaps.

Start rule: The pilot has ended, as docs/research/beyond-the-pilot.md defines it.

Features to refine into sub-tasks:
- The files for environments and products come from outside the binary, but still count only when the owner signed them. Look at TASK-21.34 [Signed definitions] first, which does this for agents and prompts.
- An agent drafts the environment, and a person confirms it.
- One command goes through the steps, checks each one, and says what a person has to do on GitHub.
- Private repositories, with a credential that can only read and that no sandbox sees.
- A second real repository goes through all of it. This is the proof, and shows what in tada fits only market-radar.

The second repository is sharpquill, and TASK-63 [Any kind of project] brings what it needs, .NET above all (the owner, 2026-12-29). TASK-63 connects it by hand, in the way of today; here it goes through the new one. TASK-49 [tada on its own repository] stays a task of its own.

Not in this epic: new languages, which are in TASK-63, and more servers. On a free account, GitHub has the rules for branches only for public repositories, so a private one may need a paid plan.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A repository is connected without a new version of tada, and an unsigned environment is refused
- [ ] #2 A private repository goes from an item to a pull request, and a run cannot read the credential for the clone
- [ ] #3 A change by tada is merged in a second real repository, and what fitted only market-radar is corrected or has a task
<!-- AC:END -->
