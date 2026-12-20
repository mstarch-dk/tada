---
id: TASK-12.3
title: 'model-gateway: providers, keys, budgets and data level'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T08:18:00Z'
labels:
  - phase-1
  - gateway
  - security
milestone: m-1
dependencies:
  - TASK-12.2
references:
  - docs/adr/0003-run-agents-with-the-openhands-agent-server.md
  - >-
    docs/adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md
  - docs/threat-model.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 44000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The gateway is the only holder of provider keys and the only place where a budget can be enforced. ADR-0003 and ADR-0004 decide what it must do. ADR-0017 approves Mistral as well, whose format differs; that ADR and a tested translation are in the work of TASK-6. The baseline also showed that settings get lost without an error: OpenHands did not send the thinking level. Threats T07 and T09.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The same agent run works with Hetzner, Anthropic and Mistral by changing only the model
- [ ] #2 A request is refused when its run token, model, data level or budget does not allow it, before anything is sent to a provider
- [ ] #3 Tools that run at the provider, remote addresses in a request and keys sent by the caller are refused
- [ ] #4 A provider key appears in no answer, error or log, shown with a canary key
- [ ] #5 Each call is recorded with model, tokens, cost from tada's own price table, and the settings that were really sent
- [ ] #6 Rate limits and time-outs of a provider are retried within a limit, and a retry is never charged to the budget as an answer
- [ ] #7 Adding a provider changes no code outside its own adapter
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. internal/runtoken: run tokens as in ADR-0019 (RS256, audience per service, public keys in a file with room for two), verified by the gateway. TASK-10 issues them; here only tests and the local stack sign. The token also names the step, because model_calls belong to a step.
2. internal/modelgateway: one request format (Anthropic's Messages, typed). Unknown fields, provider tools, remote content, foreign keys and streaming are refused, never dropped.
3. Checks and reservation in one database transaction: run and step active, model in the token, route for the data level, key present, spent + worst case of this call within the limit. A refusal is recorded too.
4. One file per provider (Hetzner, Anthropic, Mistral) that registers itself: models, routes per data level, prices, translation. Key from <provider>.key in a directory, read per call so it can be rotated.
5. Sending: fixed address, no redirects, bounded retries. The call goes on when the caller hangs up, so that hanging up cannot avoid the cost. Answers and errors are rebuilt; the key is removed from everything stored.
6. Tests with stub providers and a canary key; the SQL and a whole flow on a throwaway Postgres (make gateway-test).
7. cmd/model-gateway, image, compose, chart, dev key pair, e2e, documents and diagrams.
8. Offline trial: OpenHands through the real binary to stand-ins for the three providers. Then ask the owner before paid calls for criterion 1.
9. Full checks, pull request.
<!-- SECTION:PLAN:END -->
