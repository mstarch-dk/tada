---
id: TASK-63.1
title: 'Providers: trial of sharpquill in a sandbox, by hand'
status: To Do
assignee: []
created_date: '2026-12-29T19:46:17Z'
labels:
  - languages
  - environment
dependencies: []
references:
  - docs/research/language-providers.md
  - docs/research/gvisor.md
  - docs/research/pilot-candidates.md
parent_task_id: TASK-63
priority: high
type: spike
ordinal: 166000
workflow_history:
  - at: '2026-12-29T19:46:18Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
What tada needs for .NET is known only from reading. The trial of 2026-12-18 ran sharpquill in plain containers with the internet, and 8 image tests failed, probably because of a missing system library. The contract for providers (63.3) should rest on facts, and these can still change it: how much memory two sets of Node packages, NuGet and Postgres need when every file is in memory, and how NuGet behaves behind a mirror over HTTP and offline.

Everything here is thrown away: an image, a mirror configuration and commands by hand. No pilot, no real model, and no change in sharpquill. Its tests took about 80 seconds in the first trial, so they may run a few times.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Install, build, lint and all tests of the backend and of both web applications ran under gVisor with a read-only root and without the internet, and each failure has a reason
- [ ] #2 Time, peak memory and disk are written down, and whether two such sandboxes fit on the sandbox server at once
- [ ] #3 It is known how NuGet uses a mirror over HTTP, how it is told to stay offline, and which addresses it asks for
- [ ] #4 It is known how dotnet test writes TRX to a chosen place, also for several test projects, and how the names of its tests relate to the code
- [ ] #5 The system libraries that were missing are named
- [ ] #6 The results are in a document under docs/research, with what they change in the proposal
<!-- AC:END -->
