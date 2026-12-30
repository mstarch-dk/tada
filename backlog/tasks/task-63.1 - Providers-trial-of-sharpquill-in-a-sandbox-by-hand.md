---
id: TASK-63.1
title: 'Providers: trial of sharpquill in a sandbox, by hand'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-29T19:46:17Z'
updated_date: '2026-12-30T11:37:53Z'
field_updated_at:
  status: '2026-12-30T11:37:53.690Z'
  assignee: '2026-12-30T10:58:18.388Z'
  content: '2026-12-30T11:37:53.691Z'
labels:
  - languages
  - environment
dependencies: []
references:
  - docs/research/language-providers.md
  - docs/research/gvisor.md
  - docs/research/pilot-candidates.md
modified_files:
  - docs/research/sharpquill-trial.md
  - docs/research/language-providers.md
  - docs/developers.md
parent_task_id: TASK-63
priority: high
type: spike
ordinal: 166000
workflow_history:
  - at: '2026-12-29T19:46:18Z'
    status: To Do
  - at: '2026-12-30T10:58:18Z'
    from: To Do
    status: In Progress
  - at: '2026-12-30T11:37:53Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5, 6]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
What tada needs for .NET is known only from reading. The trial of 2026-12-18 ran sharpquill in plain containers with the internet, and 8 image tests failed, probably because of a missing system library. The contract for providers (63.3) should rest on facts, and these can still change it: how much memory two sets of Node packages, NuGet and Postgres need when every file is in memory, and how NuGet behaves behind a mirror over HTTP and offline.

Everything here is thrown away: an image, a mirror configuration and commands by hand. No pilot, no real model, and no change in sharpquill. Its tests took about 80 seconds in the first trial, so they may run a few times.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Install, build, lint and all tests of the backend and of both web applications ran under gVisor with a read-only root and without the internet, and each failure has a reason
- [x] #2 Time, peak memory and disk are written down, and whether two such sandboxes fit on the sandbox server at once
- [x] #3 It is known how NuGet uses a mirror over HTTP, how it is told to stay offline, and which addresses it asks for
- [x] #4 It is known how dotnet test writes TRX to a chosen place, also for several test projects, and how the names of its tests relate to the code
- [x] #5 The system libraries that were missing are named
- [x] #6 The results are in a document under docs/research, with what they change in the proposal
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Throwaway image in the scratchpad: Debian with .NET SDK 10, Node 26, git, tini and user 10001, first WITHOUT extra system libraries, so that what is missing shows itself.
2. Throwaway nginx mirror on a network of its own, for npm and NuGet over HTTP, with a log of every address that is asked for.
3. Start the sandbox with the arguments of internal/sandbox/docker (runsc, read-only root, tmpfs for /workspace and /tmp, no capabilities, no DNS, internal and isolated network), and Postgres beside it in the same way.
4. Install through the mirror, then offline in a sandbox without a mirror: build, lint and all tests of the backend and of both web applications. Measure time, peak memory of the cgroup, and the size of files.
5. NuGet: HTTP, offline, addresses. TRX: chosen place, several projects (a throwaway second test project), names against the code.
6. Add system libraries one at a time until the image tests pass.
7. Compare with the size of the sandbox server from the runbook, and calculate two sandboxes.
8. Write docs/research/sharpquill-trial.md, link it, open a pull request. Remove what was made.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The trial is in docs/research/sharpquill-trial.md, linked from docs/developers.md and from the study of language providers.

- All 777 backend tests and the 242 and 336 of the web applications pass under gVisor, with a read-only root and offline. Builds, eslint and type checks pass. dotnet format fails on white space and encoding in sharpquill itself; its CI does not run it.
- Peak memory with files: 5.6 GiB plain, 3.7 GiB with settings for .NET. Two sandboxes with an agent do not fit on the 16 GB server with plain limits, are at the edge with the settings, and fit by calculation when the NuGet packages are in a read-only folder.
- NuGet needs a configuration file to use HTTP, and an empty folder as its source to stay offline. NUGET_CERT_REVOCATION_MODE=offline makes a restore under gVisor take 22 instead of 213 s.
- dotnet test writes one TRX file for each project; a fixed name is overwritten in silence.
- Missing libraries: ICU for .NET, fontconfig for SkiaSharp.

Verified by hand, in throwaway containers that are removed. Not verified: a real server, an agent at work, two sandboxes at once, a complete run with read-only packages. Another session loaded the machine during most of the measurements.
<!-- SECTION:FINAL_SUMMARY:END -->
