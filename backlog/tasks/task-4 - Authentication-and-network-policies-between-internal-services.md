---
id: TASK-4
title: Authentication and network policies between internal services
status: Done
assignee:
  - '@claude'
created_date: '2026-12-18T13:21:00Z'
updated_date: '2026-12-20T12:57:00Z'
labels:
  - security
milestone: m-1
dependencies:
  - TASK-1.15
references:
  - docs/threat-model.md
  - plans/01-platform-plan-v3.md
priority: high
type: feature
ordinal: 33000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Temporal has no authentication in our set-up, so whoever reaches it can start workflows and send approval signals. The kind cluster has no network policies of tada itself, so every pod reaches every other. Sandboxes with hostile code will join this network in phase 1. Open item O4 of the threat model; threat T24.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Network policies in the Helm charts deny ingress and egress by default and allow only documented connections
- [x] #2 A test in kind shows that a pod in the place of a sandbox cannot reach Temporal, Postgres, object storage or the Kubernetes API
- [x] #3 Only the services that need Temporal can use it, shown by a test that is refused for another service
- [x] #4 Each service has its own credentials for object storage and Forgejo, with only the rights it needs
- [x] #5 What compose does not enforce is listed in docs/dev-parity.md
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Temporal: require a client certificate (mTLS) on every port, in compose and the charts. deploy/temporal-certs.sh makes the CA and one certificate per service that needs Temporal (api, orchestrator-worker, temporal-ui, temporal-namespace); the pilot on Docker uses the same. internal/temporalclient makes the services refuse to start without one.
2. Network policies: one list of connections in tada-deps/values.yaml. A template makes from it a policy per service, for both directions, on top of a default deny. A unit test compares the list with the table in the docs.
3. Test in kind (make kind-policies): a pod in the place of a sandbox, and one pod per service, try every port and the Kubernetes API; a pod that the network lets through is refused by Temporal without a certificate.
4. Object storage: one MinIO user per service, with rights on its own bucket only. Forgejo: scopes reduced to what the worker uses; shown by tests that are refused.
5. Document it: threat model, services, deployment, environments, dev-parity, setup, a runbook for the certificates.
6. After TASK-12.7 is merged: merge main, allow its connections, run the final checks, open the pull request.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built and tried in a namespace of its own in kind (tada-task4, removed again): make kind-e2e with kind-policies passes; with two extra policies that open Postgres, kind-policies fails as it should. A renewed certificate is used by Temporal within a minute without a restart, and the UI answers 405 to a signal. Waits for the pull request of TASK-12.7 before the final checks.

From TASK-9, to add by whoever merges second: api -> postgres:5432; where AUTH=oidc also api -> dex:5556 and dex -> outside:443 (later dex -> postgres:5432). People reach api:8080 and dex:5556 through the VPN, which needs an ingress rule. kind has no Dex. Nothing from a sandbox and no other service may reach api or dex.

Also from TASK-9: api uses client.NewLazyClient there, so that it starts while Temporal is down. Whoever merges second gives internal/temporalclient a lazy variant for api. New for api in the chart: the Secret dex-client and DATABASE_URL (role tada, from postgres-credentials).

TASK-9 has pull request https://github.com/mstarch-dk/tada/pull/37. If it merges first: add api -> postgres:5432 in network.connections, the table and ALLOWED, and the lazy client. TestLogin (dev/e2e/login_test.go) starts api without Temporal and without a certificate: give the test the certificate of api in TEMPORAL_TLS, and keep the rule that a service does not start without one.

Final checks on commit 6a58b9f, with TASK-9 and TASK-12.7 merged in: make dev-e2e passes; make kind-e2e passes in the namespace tada-task4, upgraded from the charts of main and removed afterwards. The connections, the lazy client and the certificate for TestLogin that TASK-9 asked for are in. An ingress rule for api and dex, and a chart for Dex, do not exist yet. dev/auth/github-login.sh was changed but not run.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Temporal requires a client certificate on every port, in compose, kind and on the pilot; only api, orchestrator-worker, the Temporal UI and the namespace job have one. The charts deny all traffic in both directions except one list of connections, which a unit test compares with docs/architecture/services.md. orchestrator-worker and model-gateway have their own object storage users with only the rights they need, and the staging token of tada-bot has fewer scopes. make kind-policies shows that a pod in the place of a sandbox reaches none of 23 ports; TestTemporalNeedsACertificate, TestObjectStorageRights and TestForgejoRights show the refusals. docs/dev-parity.md lists what compose does not enforce. Open: every certificate gives all rights in Temporal (TASK-12.12), api, orchestrator-worker and model-gateway share one superuser role in Postgres (TASK-5), and traffic to Postgres, object storage and Forgejo is not encrypted.
<!-- SECTION:FINAL_SUMMARY:END -->
