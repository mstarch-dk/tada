---
id: TASK-21.3
title: 'Definition language v1: schemas and validator'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:30Z'
updated_date: '2026-12-22T09:36:58Z'
field_updated_at:
  status: '2026-12-22T09:36:58.670Z'
  assignee: '2026-12-22T09:04:30.671Z'
  content: '2026-12-22T09:36:58.670Z'
labels:
  - phase-2
  - definitions
milestone: m-2
dependencies: []
references:
  - plans/01-platform-plan-v3.md
  - docs/threat-model.md
  - docs/adr/0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md
modified_files:
  - internal/definition
  - definitions
  - docs/adr/0030-a-small-definition-language-of-four-kinds-and-seven-steps.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67030
workflow_history:
  - at: '2026-12-22T07:39:30Z'
    status: To Do
  - at: '2026-12-22T09:04:30Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T09:28:32Z'
    checked: {ac: [1, 2, 3, 4, 5, 6]}
  - at: '2026-12-22T09:36:58Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The bug-fix flow of phase 1 is fixed code in internal/bugfix. Plan v3 section 4 wants agents, pipelines, gates and prompts as versioned YAML, so that they can be changed, compared and evaluated without changing the interpreter. The language stays small (principle 12): the step kinds agent, loop_until, gate, human_approval, await_input, promote and pr_followup, and nothing more until a real pipeline needs it. The threat model asks for a check of the lethal trifecta when a definition is loaded, with five rules. Most of phase 2 builds on this task, so it should start first; it needs only T0.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 JSON Schemas exist for agent, pipeline, gate and prompt template definitions, with the seven step kinds of plan v3
- [x] #2 An agent definition declares executor, model policy, tools, sandbox profile, budget and independence from other roles
- [x] #3 The validator applies rules 1 to 5 of the lethal trifecta in docs/threat-model.md and derives the three parts again from tools, egress and repositories
- [x] #4 The phase 1 bug-fix flow is written as the first pipeline definition and passes the validator
- [x] #5 An error names file, line and rule, shown with a set of broken definitions in make test
- [x] #6 An ADR records the language and what is left out
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. JSON Schemas in definitions/schemas for agent, pipeline, gate and prompt, with the seven step kinds.
2. internal/definition: loads the files, checks the schema, then references, order, approval, independence and trifecta rules 1 to 5. Every error names file, line and rule.
3. The phase 1 bug-fix flow in definitions/, with tests that compare gates, tries and prompt with the fixed code.
4. A set of broken definitions in the unit tests.
5. ADR-0030 (0029 is taken by the branch of TASK-18).
6. make check, pull request.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Schemas in definitions/schemas, validator in internal/definition, the phase 1 flow in definitions/pipelines/bugfix.yaml, broken definitions in TestBroken, ADR-0030. New dependency santhosh-tekuri/jsonschema v6.0.3. TASK-21.5: baseline, commit, delivery to staging and repeats after a lost sandbox are not steps; ADR-0030 lists what stays code. TASK-21.7: a gate names a check in code, and its CEL rule is a new field. TASK-21.17: a tool must be in the catalog with what it reads and lets out, or it is refused.

make check on 3fad10b: quick checks and protection-test pass. scan fails on GHSA-6gx8-r37x-4vw8 in pgsty/minio, which this branch does not touch. dev-e2e skipped: no service imports internal/definition.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Merged as https://github.com/mstarch-dk/tada/pull/68. JSON Schemas for agent, pipeline, gate and prompt with the seven step kinds; a validator in internal/definition with the five trifecta rules; the phase 1 bug-fix flow as the first pipeline; 45 broken definitions in make test; ADR-0030. make check passed except scan, on GHSA-6gx8-r37x-4vw8 in the MinIO image, which is not accepted and needs its own change.
<!-- SECTION:FINAL_SUMMARY:END -->
