---
id: TASK-12.3
title: 'model-gateway: providers, keys, budgets and data level'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T09:07:00Z'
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
- [x] #1 The same agent run works with Hetzner, Anthropic and Mistral by changing only the model
- [x] #2 A request is refused when its run token, model, data level or budget does not allow it, before anything is sent to a provider
- [x] #3 Tools that run at the provider, remote addresses in a request and keys sent by the caller are refused
- [x] #4 A provider key appears in no answer, error or log, shown with a canary key
- [x] #5 Each call is recorded with model, tokens, cost from tada's own price table, and the settings that were really sent
- [x] #6 Rate limits and time-outs of a provider are retried within a limit, and a retry is never charged to the budget as an answer
- [x] #7 Adding a provider changes no code outside its own adapter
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Evidence, all without a key or cost (2026-12-20). 2: TestRefusedToken, TestRefusedRun, TestPostgresFlow, and dev/e2e on compose and kind. 3: TestRefusedRequest, TestRefusedToken. 4: TestCanary, ten ways in which a provider can return the key. 5: TestProviders, TestSettings, TestPostgresFlow. 6: TestRetries. 7: the provider stub exists only in gateway_test.go and works through the whole gateway.
1 is open: OpenHands 1.73.1 finished the same scripted run through the real binary with all three adapters, changing only the model, but the providers were stand-ins. A run with the real ones costs money and needs the owner's approval.
Choices: the highest cost of a call is reserved before it is sent, so a call can be refused near the end of a budget; a call goes on when the agent hangs up; the run token also names the step (note in ADR-0019); the key of a call is read from a file each time; a setting that a provider does not have is refused. Images are refused for now.
Known limits: whether Mistral's EU endpoint has Mistral 5 Flash is not checked; the dollar rate is fixed in anthropic.go (ECB, 2026-12-18); a timed-out attempt may be charged by the provider but not here; run tokens are signed only by tests until TASK-10; there is no way to choose the thinking level per run except by the agent's request.

Criterion 1, with real providers, approved by the owner on 2026-12-20: OpenHands 1.73.1 fixed the seeded bug of go-stockroom through the gateway, one run per model, with the same instructions and only the model changed. The hidden test passes with the code of each patch on a clean copy, and fails without a fix.
- mistral-5-flash: 19 calls, EUR 0.0095
- claude-sonnet-5-5: 5 calls, EUR 0.0463
- zai-org/GLM-5.3: 14 calls, EUR 0.0303
No call failed, was refused or was retried. None of the three keys was in the log of the gateway or in the database. The costs are from tada's price table and were not compared with the bills of the providers. LiteLLM sent the field thinking in only some of Claude's calls; the settings in model_calls show it.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
model-gateway is the only way from a run to a model (PR 29). Before a call is sent, it checks run token, active run and step, model, data level and budget, and reserves the highest cost. It refuses provider-side tools, remote content, foreign keys and unknown fields, and records each call with tokens, cost and the settings as sent. Hetzner, Anthropic and Mistral are one file each. It runs in compose and in the chart.
Verified on 2026-12-20: make test generate-check lint helm-lint diagrams-check gateway-test secrets dev-e2e kind-e2e, and one real run per provider for EUR 0.086 in total.
Open: Mistral's EU endpoint was not tried; run tokens are issued from TASK-10 on.
<!-- SECTION:FINAL_SUMMARY:END -->
