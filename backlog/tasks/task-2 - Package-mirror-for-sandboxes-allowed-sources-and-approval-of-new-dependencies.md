---
id: TASK-2
title: 'Package mirror for sandboxes: allowed sources and approval of new dependencies'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-18T13:21:00Z'
updated_date: '2026-12-20T09:07:00Z'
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
ordinal: 31000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Sandboxes need packages, but a mirror that fetches whatever is asked is a way out for private data (a Go proxy contacts the domain in the module path) and a way in for malicious packages. Needed in phase 1, before the first run on a real repository. Open item O2 of the threat model; threats T10, T15 and T23.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 It is recorded which registries the mirror serves for each supported ecosystem, and how an agent can get a dependency that is not in a lockfile on main
- [x] #2 A request for a Go module on an unknown host is refused, and a test shows that the host is not contacted, not even through DNS
- [x] #3 A run can install the locked dependencies of every fixture repository through the mirror
- [x] #4 A run cannot change what the mirror or cache serves to a later run, shown by a test
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Owner's decision on 2026-12-20: agents may pull new packages from the public registries on demand; gates and approval come later; whether a run may do so depends on the role of the person who starts it.

1. One service, package-mirror: a stock nginx that fetches on demand from fixed registries (proxy.golang.org, sum.golang.org, registry.npmjs.org, pypi.org, files.pythonhosted.org) and keeps the files of fixed versions. Configuration only, no code of our own.
2. Go modules only from a list of known hosts, checked before anything is sent on, because proxy.golang.org itself contacts the host in the module path.
3. The caller cannot influence what is stored: GET and HEAD only, fixed headers upstream, no query, only immutable files are cached.
4. A run may use the mirror or not. The forwarder of its network (TASK-12.5) leads there only when the role allows it. A run without it has the locked dependencies from its environment (TASK-12.8).
5. Add it to compose; test with containers on an isolated network and a DNS server that logs: unknown Go host, fixtures, new package per ecosystem, attempts to change the cache.
6. ADR, threat model (O2, T10, T15, T23), diagrams, dev docs.

7. Each pulled package gives one structured event in the mirror's log. The owner's idea of an MCP tool pull_package, with an event and vetting built in, is recorded in the ADR as the next step: tools reach a sandbox through mcp-gateway, which is phase 2.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Evidence, 2026-12-20:
- Criterion 1: ADR-0021, accepted by the owner's answer on the same day: pull on demand now, gates later, the right depends on the role of the person who starts the run.
- Criteria 2 to 4: make mirror-test, with runc and once with SANDBOX_RUNTIME=runsc. With the list of Go hosts switched off on purpose, the test fails.
- By hand, through the mirror from a network without internet: all locked dependencies of market-radar, with uv sync --locked and pnpm install --frozen-lockfile.
- The choice of admin as the first role with the right was made by the implementer, not by the owner.

2026-12-20: the owner confirmed that the right to pull packages starts with admin only.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
package-mirror, a stock nginx with a configuration file, gives sandboxes packages for Go, npm and Python on demand from five fixed registry addresses. Go modules on unknown hosts are refused before anything is sent on. Nothing of a request except the package name and version goes on, so a run cannot change what a later run gets. Each pulled package is an event in the log.

Verified: make mirror-test (runc and gVisor), make test generate-check lint helm-lint, make diagrams-check, make dev-e2e, make kind-e2e.

Risks accepted: no approval during a run until the dependency gate exists, and the registries see the names that are asked for. uv support uses a preview feature.

Not built here: the right per role needs the forwarder (TASK-12.5) and the roles. The owner's idea of an MCP tool pull_package with vetting is in ADR-0021 as the next step. The mirror is not in the Helm charts, because kind has no sandboxes yet (TASK-12.6).
<!-- SECTION:FINAL_SUMMARY:END -->
