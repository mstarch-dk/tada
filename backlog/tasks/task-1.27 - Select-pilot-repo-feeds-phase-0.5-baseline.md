---
id: TASK-1.27
title: Select pilot repo (feeds phase 0.5 baseline)
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-19T20:40:00Z'
labels:
  - decision
  - pilot
milestone: m-0
dependencies:
  - TASK-1.21
  - TASK-1.23
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: high
type: task
ordinal: 28000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Phase 0.5 runs the pilot repo real backlog through an off-the-shelf agent to create the baseline tada must beat, and it needs no tada code. It is blocked only by choosing a repo, which requires the owner and should happen early.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 At least 3 candidate repos are scored on: tests runnable headlessly, CI present, languages, service dependencies, volume of recent issues (at least 20 closed bugs or small features usable as an eval task set), size and sensitivity (may code go to providers per the provider ADR)
- [x] #2 One repo is chosen and the owner confirms
- [x] #3 A readiness pre-check is recorded for it: builds, tests green, test duration, flaky rate, AGENTS.md present or drafted
- [x] #4 The decision is recorded as an ADR and phase 0.5 can start
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Clone the owner's repositories that have code and recent work into a scratch folder.
2. Measure per candidate: size, languages, CI, services needed, history of closed bugs and small features, secrets in the history, AGENTS.md.
3. Build and test each candidate headlessly; repeat the tests to see flaky ones.
4. Score them, recommend one, and ask the owner to choose.
5. Record the choice as an ADR with the readiness pre-check.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-18: the owner chose market-radar, with data level standard. ADR-0014 records it; the measurements are in docs/research/pilot-candidates.md, with a draft AGENTS.md beside it. 34 past changes were replayed as candidates for evaluation tasks; 18 are usable almost as they are.
Finding: the tests of market-radar failed on today's date. Fixed in https://github.com/mstarch-dk/market-radar/pull/58 (open).
AC 4: the ADR exists, but phase 0.5 cannot start yet. Open: merge pull request 58; tax rules for 2027; the owner confirms the remaining conditions of ADR-0004 and adds AGENTS.md; the list of open work; safety rules for the baseline (threat model O11); an API key with a spending limit.

2026-12-18: market-radar pull request 58 is merged, so condition 1 of ADR-0014 is met.

2026-12-18: the owner confirmed the data conditions of ADR-0004 (condition 3 of ADR-0014 is met) and decided that the tax rules of 2026 are assumed for 2027. That change and the fixes for tests that fail in 2027 are committed on branch tax-rules-2027 of market-radar, not merged yet. The four proposal tests that tried to reach the network failed only because of the faked clock.

2026-12-19: market-radar pull request 59 is merged, so condition 2 of ADR-0014 is met. The safety rules for the baseline are criteria 1 to 6 of TASK-6. Still open for criterion 4: AGENTS.md, the list of open work and an API key with a spending limit.

2026-12-19: the remaining conditions for phase 0.5 are met. AGENTS.md is in market-radar (pull request 60), the owner chose 16 tasks, and there is a key with a spending limit. The baseline has started and merged 13 tasks (TASK-6).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
market-radar is the pilot repository, with data level standard, chosen by the owner from three measured candidates and recorded in ADR-0014. Phase 0.5 could start and has run (TASK-6). Two conditions of ADR-0014 are needed only for phase 1 and are still open: the tests have not been run under gVisor, and GitHub does not require an approval for main of market-radar.
<!-- SECTION:FINAL_SUMMARY:END -->
