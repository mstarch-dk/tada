# Plan v2: Agentic SDLC Platform ("tada")

Supersedes `01-platform-plan.md` (kept for history). Changes are driven by `02-landscape-review.md`. A "Changed in v2" marker flags each difference from v1.

## Context
A self-hosted platform that manages, orchestrates, reviews, monitors, improves and adapts autonomous AI agents that design, build, test, improve and bug-fix software. It runs on Kubernetes on Hetzner, uses Postgres, has a UI and telemetry, integrates with the frontier model providers and GitHub, and promotes work through layered git repositories (in-progress → vetted product).

The market is crowded (see review). Single capabilities (sandboxed agents, issue→PR, wrapped CLIs, Temporal) are commodity. **tada's differentiators are:** the two-tier git model with promotion, typed gates with evidence, versioned declarative definitions, and an eval-driven improvement loop. v2 builds those first and treats the commodity runtime as something to adopt or wrap, not rebuild.

**Decisions:** Go control plane, React/TS UI, Temporal, Postgres (CloudNativePG), self-hosted Forgejo for the in-progress layer, GitHub for product, pluggable executors, Hetzner + Talos + Argo CD.

## Guiding principles (Changed in v2)
1. **Build the differentiator first** (gates, promotion, evals); adopt commodity parts.
2. **Environment quality beats model cleverness.** Invest in per-repo environments early.
3. **The sandbox boundary is the permission model.** Quarantine and egress control replace per-action confirmation.
4. **Measure outcomes** (merged, not reverted, little human rework), not activity.
5. **Security from day one.** The platform holds keys and credentials and reads untrusted text.
6. **Keep the definition language small** until real pipelines demand more.
7. **The inner loop runs on a laptop.** Every service and the full issue→PR flow must be runnable and testable locally (Docker Compose, optionally kind) without Hetzner, real cloud accounts or real model spend. See §13.

---

## 1. Architecture

```
UI (React/TS, Connect-RPC) ── OIDC (Keycloak)
        │
api (Go) ── Postgres (CNPG, pgvector)
        │ start/signal
Temporal ─ orchestrator-worker (PipelineInterpreter, gates, promotion, PR-babysitter)
        │
sandbox pods (gVisor) ── agent-runner ── executor: cli (default) | native (later)
        │                       │
   Forgejo (staging) ──promote──▶ GitHub (product)      model-gateway (all provider keys, budgets, metering)
Telemetry: OTel → VictoriaMetrics / Loki / Tempo → Grafana
```

Services (one Go monorepo, one binary per `cmd/`): `api`, `orchestrator-worker`, `agent-runner`, `model-gateway`, `integrations`, `tada` CLI. A new `env-builder` job (see §6) builds and snapshots repo environments.

## 2. Data model (Postgres)
As v1 (orgs, projects, repositories with `layer ∈ {scratch, staging, product}`, work_items, immutable versioned definitions, pipeline/step/agent runs, llm_calls, tool_calls, artifacts, reviews, gate_evaluations, approvals, promotions, eval tables, budgets, append-only `events`). Tooling: goose/atlas, sqlc, pgvector. Blobs in Hetzner Object Storage.

**Added in v2:**
- `repo_environments` (spec, snapshot id, built_at, status, deps hash)
- `run_messages` (human↔agent steering messages) and `run_interventions` (pause, redirect, takeover)
- `pr_feedback_events` (CI failure, review comment, conflict) with handling outcome
- `merge_queue_entries`
- `outcome_metrics` (per run: merged, reverted within N days, human edits to the agent's PR, reviewer minutes, time to merge)
- `repo_context_files` (cached `AGENTS.md` / CLAUDE.md content and hash)

## 3. Definition layer (Changed in v2: smaller start)
YAML in a `platform-config` git repo, JSON-Schema validated, synced into Postgres as immutable versions; UI edits become PRs.

**AgentDefinition:** role, I/O schemas, `executor`, `model_policy`, prompt template ref, tool allowlist (including MCP servers from the registry), sandbox profile, budget.

**Executor default is `claude-code` (wrapped CLI)**, then `codex` and `gemini-cli`. The `native` loop is deferred to after phase 4 behind the same interface.

**PipelineDefinition v1 step kinds (only these four to start):** `agent`, `loop_until`, `gate`, `human_approval`. Plus `promote` and `pr_followup` (new, §5). **Deferred until a real pipeline needs them:** `parallel`/`fan_out`, `sub_pipeline`, plugin step types.

Starter agents: `planner`, `implementer`, `test-writer`, `reviewer` (code/security), `bug-triager`, `bug-fixer`, `retrospective`. Starter pipelines: `bugfix` first (the simplest end-to-end with an objective success test), then `feature`.

**Repo context (new):** every run reads the repo's `AGENTS.md`/CLAUDE.md and injects it. A central **MCP tool registry** (versioned, per-tool auth) lets definitions reference tools by name with per-agent allowlists.

## 4. Git layering & promotion (unchanged core, plus queue)
1. Scratch: per-run branches in Forgejo.
2. Staging: Forgejo mirror of each product repo; agent branches merge into `staging/main` after reviews and CI.
3. Product: GitHub. `promote` opens a PR through the GitHub App with run summary, findings and gate evidence; human approval by default.

**Added in v2 – merge queue and conflicts:** a per-repo queue serialises staging merges, re-runs gates on the rebased tip, and routes conflicts back to the agent (bounded retries) or to a human. A `GitProvider` interface keeps Forgejo/GitHub pluggable.

## 5. Gates, review and PR follow-up
- Gate checks and CEL policies as v1: tests, coverage delta, lint/static analysis, secrets scan, dependency/container scan, diff size, licence, structured reviewer verdicts, rubric scores, human approvals. Evidence stored per evaluation.
- **Risk tiers (new):** each change gets a tier (docs/test-only, low, medium, high) from path and diff rules. The tier sets required reviewers and whether auto-merge to staging is allowed. Only the low tier may skip human review, and only after the platform has a track record (outcome metrics) on that repo.
- **PR-babysitter step `pr_followup` (new):** after opening a PR (staging and product), the workflow watches CI and review comments, has the agent address failures and comments, handles merge conflicts, with a retry cap and escalation to a human. Triggered by webhooks and signals, with polling as fallback.
- **Review load controls (new):** PR size limits, splitting by the planner, a per-reviewer queue view and "reviewer minutes per PR" metric.

## 6. Execution, environments and sandboxing
- Sandbox node pool with gVisor, ephemeral non-root pods, Cilium default-deny egress, run-scoped short-lived tokens. No provider or GitHub credentials in the sandbox. As v1.
- **Per-repo environment spec (new):** a `devcontainer.json` or Nix flake in the repo (or in `platform-config` as override) defines toolchain and setup.
- **Snapshots and warm pool (new):** `env-builder` clones each registered repo on a schedule (target every 30 min) and on push, installs dependencies, runs a smoke test, and stores an image/volume snapshot. A warm pool of pre-started sandboxes per hot repo targets start time of seconds. Cache invalidation by deps-hash.
- **Permission model (changed):** the sandbox plus egress allowlist is the boundary. Agents run without per-action prompts inside it. Gates, definitions and credentials are outside agent write access.
- **Steering (new):** runs expose a message/pause/resume/takeover channel via Temporal signals. The UI shows a live session with an input box. Takeover hands a shell/branch to a human and records the intervention.
- **Concurrency (new):** per-repo and per-org concurrency limits, fair scheduling, and cost-aware admission control.
- Executors: `cli` adapters parse stream-json/event output into the platform event schema, with base URLs pointed at the gateway; `native` loop deferred.
- **Evaluate OpenHands and Optio** (see roadmap phase 0) as either an executor, a reference, or a source of components, and record the decision in an ADR.

## 7. Telemetry & monitoring
OTel everywhere, GenAI semantic conventions, one trace per pipeline run; Collector → VictoriaMetrics/Loki/Tempo/Grafana. Budget kill-switches in the gateway, stuck-run detection, anomaly alerts.

**Outcome metrics (new, first-class, in Postgres and UI):** merged-PR rate, revert rate within N days, human edit volume on agent PRs, time to merge, reviewer minutes per PR, first-pass gate success, intervention rate. Cost per merged PR (not per run) is the headline cost metric.

## 8. Improve & adapt loop
- **Eval suites (changed):** built from the user's own repos and historical issues/bugs, with hidden acceptance tests and held-out cases. Public benchmarks (SWE-bench variants) are for sanity checks only (Verified is saturated).
- Guard against self-gaming: agents cannot read or modify eval cases, gates or their own definitions; the retrospective agent proposes changes only as PRs to `platform-config`.
- Versioned rollout with shadow/canary (x % of runs) and comparison on outcome metrics before promoting a definition version.
- Retrospective agent reads failed runs, human feedback and interventions, and proposes prompt/tool/pipeline changes.
- pgvector memory for project knowledge and known pitfalls.

## 9. UI
As v1 (projects/work board, live run DAG, transcript viewer, diff/review view, approvals inbox, definitions editor with diff, eval comparison, cost dashboards, admin/RBAC), plus: **live steering console**, **merge queue view**, **outcome dashboard**, **environment status** (snapshot age, build failures).

## 10. Infrastructure on Hetzner
As v1: Terraform (`hcloud`), Talos Kubernetes, Cilium, Argo CD, CloudNativePG (PITR to Object Storage), Temporal, Forgejo, Keycloak, cert-manager, Traefik, SOPS + OpenBao/External Secrets, dev/staging/prod environments in an EU region. Node pools: `system`, `platform`, `sandbox` (tainted, autoscaled, gVisor). **Added:** snapshot storage sizing and a registry (Harbor or Forgejo packages) for environment images.

## 11. Security (Changed in v2: moved to phase 0/1)
- **Threat model before phase 1** covering: prompt injection via issues/repo content/web, sandbox escape, credential theft via the gateway, malicious dependencies, tampering with definitions or gates, and webhook spoofing.
- Treat all repo and issue text as untrusted. Tool allowlists are per agent; egress allowlists are per profile.
- Signed definitions (cosign) and protected `platform-config`; the platform's own CVE hygiene (dependency scanning, SBOM) from the first release.
- Audit log for every credential use, promotion and approval.
- Security review gate before the first run against a real repo.

## 12. Monorepo layout
As v1, plus `images/env-builder/`, `internal/environments/`, `internal/mergequeue/`, `internal/steering/`, `internal/outcomes/`, `docs/adr/`, `docs/threat-model.md`, and for local development (§13): `dev/compose/`, `dev/kind/`, `dev/seed/`, `dev/fakes/`, `Tiltfile`, `Makefile`.

---

## 13. Local development & inner loop (New in v2)

**Goal:** a developer can run the whole platform, including a complete agent run from work item to promotion PR, on one machine (this one is WSL2), with no cloud accounts, no Hetzner and, by default, no model spend. Fast edit-test cycles come first; fidelity to production comes in layers.

### 13.1 Test tiers
| Tier | Runs on | Purpose | Target time |
|---|---|---|---|
| T0 Unit | `go test`, no containers | Domain logic, CEL gates, definition validation, Temporal testsuite + replay tests | seconds |
| T1 Compose | Docker Compose | Full stack, fast inner loop, all integration and most E2E tests | `make dev-up` < 2 min cold, < 20 s warm |
| T2 kind | kind cluster | Kubernetes-specific behaviour: pod sandboxes, RuntimeClass, NetworkPolicy, Helm charts, RBAC, operators | `make kind-up` < 6 min |
| T3 Staging | Hetzner staging cluster | Real nodes, gVisor, Hetzner LB/CSI, real models under a small budget | per release |

Every feature must be demonstrable at T1. T2 is required only for features that touch Kubernetes (sandbox pod lifecycle, egress policy, Helm/Argo packaging). T3 covers what neither can (gVisor on real nodes, scaling, DR).

### 13.2 Compose stack (`dev/compose/`)
Profiles keep the default light:
- **core** (default): Postgres (with pgvector, separate DBs for tada/temporal/forgejo), Temporal server + UI, Forgejo (staging layer), a **second Forgejo instance standing in for GitHub** (product layer), MinIO (S3), `api`, `orchestrator-worker`, `model-gateway`, `integrations`, `web` (Vite dev server).
- **obs**: OTel Collector + a single all-in-one Grafana/Loki/Tempo/Prometheus image.
- **auth**: Keycloak with a pre-imported realm. Default is a **dev auth mode** (static dev users and tokens) so the UI works without it.
- **ci**: adds a Forgejo Actions runner for repos that need it.

Design points:
- Go services run as containers with source mounts and hot reload (`air` or Tilt live-update); the web UI uses Vite HMR. Services can also run on the host against the compose dependencies (`make dev-host`) for debugger use.
- **Sandboxes in compose use a `DockerSandboxProvider`.** Run-scoped containers are created through the Docker socket (or a socket proxy limiting API calls), attached to an isolated Docker network with an egress proxy sidecar approximating the Cilium allowlist. No gVisor is needed locally (optional `runsc` runtime if installed).
- `make` targets: `dev-up`, `dev-down`, `dev-reset` (wipes volumes), `dev-seed`, `dev-logs`, `dev-e2e`.
- Everything is reproducible from scratch from the repo: pinned image tags, no manual setup steps, `make doctor` checks Docker, memory (≥ 8 GB recommended for core, 12 GB with obs) and WSL2 settings.

### 13.3 Faking the expensive and external parts
- **Model provider modes in `model-gateway`:** `replay` (default in tests: serves recorded responses keyed by request hash), `record` (calls the real provider and writes cassettes), `fake` (scripted deterministic agent behaviour for pipeline tests), and `live` (real keys from a local `.env`, budget-capped, off by default).
- **Fake agent CLI:** a small `fake-agent` binary that implements the executor's CLI protocol and applies scripted edits, so sandbox, git, gate and promotion paths are tested without any LLM. The real `claude` CLI adapter is tested against recorded streams, and with `live` mode in an opt-in smoke test.
- **GitHub stand-in:** a second Forgejo plays GitHub behind the `GitProvider` interface. A contract-test suite runs against both the Forgejo and real-GitHub implementations (the latter in nightly CI with a test org), so divergence is caught.
- **Seed data (`dev/seed/`):** sample org, project, two fixture repos (one Go, one Node, with a seeded failing test, a seeded flaky test and a seeded merge conflict), sample agent/pipeline definitions, and an eval suite.
- **Webhook ingress:** compose includes a tiny replay tool to send recorded GitHub/Forgejo webhooks, so no public tunnel is needed.

### 13.4 kind stack (`dev/kind/`)
- `kind` cluster config: 1 control-plane + 2 workers (one labelled/tainted as `sandbox`), a local registry, port mappings for the ingress.
- **Cilium as CNI** (kindnet does not enforce NetworkPolicy), so egress rules are tested for real.
- Installs the **same Helm charts used in Hetzner** with a `values-kind.yaml` overlay: CloudNativePG (1 instance), Temporal, Forgejo, MinIO, the tada services. Argo CD is optional locally; `make kind-up` uses plain Helm/Tilt, and a separate `make kind-gitops` exercises the Argo path.
- **Sandbox pods** use the k8s `SandboxProvider` with the production pod spec, a `RuntimeClass`, resource limits and NetworkPolicies. gVisor on kind is optional (`runsc` in a custom node image) and is disabled by default because it is fragile on WSL2; the pod spec is identical either way, so only T3 proves gVisor itself.
- Tilt (or Skaffold) builds images into the local registry and live-reloads into kind for a fast loop.
- Cluster-level tests: pod lifecycle and cleanup on failure, egress deny/allow, token scoping, resource-limit enforcement, node-drain during a run (Temporal retries), snapshot/warm-pool behaviour with a PVC.

### 13.5 Parity and abstractions that make this possible
- Provider interfaces with at least two implementations each, selected by config: `SandboxProvider` (docker | k8s), `GitProvider` (forgejo | github), `Model` (replay | fake | anthropic | openai | google), `ObjectStore` (MinIO | Hetzner S3), `Auth` (dev | OIDC), `Clock` (real | fake, for timeout/escalation tests).
- **One config schema** for all environments; environment differences live in values files (`values-compose`, `values-kind`, `values-staging`, `values-prod`), never in code branches.
- **Parity matrix** (documented in `docs/dev-parity.md`) lists what each tier does not prove (e.g. gVisor, Hetzner CSI, real LB, real GitHub rate limits) so nobody assumes T1 or T2 passing implies production safety.
- Local runs enforce the same security invariants as production: no provider keys inside sandboxes, run-scoped tokens, egress allowlist, gateway-only model access. Leak-canary tests run at T1 and T2.

### 13.6 Inner-loop workflows
- **Change a Go service:** edit → hot reload → `make dev-e2e SCENARIO=bugfix` (fake model, ~1–2 min).
- **Change an agent/pipeline definition:** edit YAML → `tada definitions validate && tada definitions apply --local` → run against a fixture repo in replay mode → compare outcome metrics with the previous version.
- **Change prompts:** run the eval suite locally in `replay` or `live` mode with a spend cap.
- **Debug a failed run:** `tada run replay <run-id>` reproduces a Temporal history locally; transcripts and traces are visible in the local UI/Grafana.
- **Pre-push gate:** `make verify` = T0 + T1 E2E subset; CI runs T0, T1 full, and T2 (kind in GitHub Actions); T3 on release.

### 13.7 Local-dev risks and mitigations
- **Resource use on WSL2:** document `.wslconfig` memory/CPU settings; profiles keep the default stack small.
- **Docker socket exposure** for the Docker sandbox provider is a real risk locally: use a socket proxy limited to container create/start/stop/remove, never mount the socket into agent containers, and label/clean up containers per run.
- **Drift between compose and Helm:** generate or validate compose service config from the same schema where practical, and run the E2E suite at both T1 and T2 in CI.
- **Fake-model complacency:** replay hides model behaviour changes, so scheduled live-mode smoke and eval runs remain mandatory.

---

## 14. Roadmap (Changed in v2)

| Phase | Goal | Deliverables |
|---|---|---|
| **0. Foundations & due diligence** (~3 wks) | Skeleton, environments, decisions | Monorepo, buf/sqlc/goose, CI; **local dev environment first (§13): compose core profile (PG, Temporal, Forgejo ×2, MinIO), `make dev-up/dev-reset/dev-seed/doctor`, kind cluster with Cilium and `values-kind.yaml`, Tilt, fixture repos, `docs/dev-parity.md`**; then Hetzner cluster via Terraform+Talos, Argo CD, CNPG, Temporal, observability, Keycloak. **Read OpenHands and Optio codebases; ADR on adopt/wrap/build.** **Threat model v1.** ADRs for all decisions |
| **1. Walking skeleton** (~4 wks) | One CLI agent fixes a bug end to end | Core schema + API; model-gateway (Anthropic first, metering, budgets); gVisor sandbox lifecycle; **`claude-code` CLI executor**; **env-builder v1 (spec, snapshot, no warm pool yet)**; `AGENTS.md` injection; hard-coded flow: work item → implementer on Forgejo branch → tests → Forgejo PR; first outcome metrics recorded; **gateway replay/record/fake modes, `fake-agent` CLI, `DockerSandboxProvider` and `k8s` SandboxProvider both working, flow green at T1 and T2** |
| **2. Gates, definitions & steering** (~5 wks) | The differentiator | YAML schemas, `platform-config` sync, `PipelineInterpreter` with agent/loop_until/gate/human_approval; CEL gates with evidence; reviewer + test-writer; risk tiers; **live steering console**; **`pr_followup` step**; UI v1 (runs, transcripts, approvals); MCP tool registry v1 |
| **3. Promotion & integrations** (~4 wks) | Real product flow | GitHub App (issues → work items, promotion PRs, check runs), Forgejo↔GitHub mirroring, `promote` step, **merge queue**, **warm pool**, Codex and Gemini CLI adapters, OpenAI + Google in gateway |
| **4. Outcomes & governance** (~3 wks) | Insight and control | Full OTel GenAI tracing, outcome dashboard (merge/revert/rework/review time), cost per merged PR, budget kill-switches, RBAC, audit views, alerting, concurrency/admission control |
| **5. Improve & adapt** (~4 wks) | Self-improvement | Eval suites from real repos, canary/shadow rollout, retrospective agent → PRs to platform-config, pgvector memory; `parallel`/`fan_out` and `sub_pipeline` steps if pipelines need them |
| **6. Hardening & scale** (ongoing) | Production-grade | Pen-test and sandbox-escape review, DR drills, sandbox autoscaling, multi-tenant isolation, SBOM/signing, optional native executor |

**MVP (end of phase 3):** a GitHub issue on a real repo becomes a gated, reviewed, human-approved GitHub PR produced in Forgejo, with PR follow-up and a merge queue.

**Success criteria (Changed in v2):** on one real pilot repo, by end of phase 4: ≥50% of agent PRs merged without human code edits for the low-risk class, revert rate under 5%, reviewer time per PR trending down, and median time-to-PR under 30 min for bug-fix tasks. Adjust the numbers after the first month of data.

## 15. Verification
- Tiers T0–T3 as defined in §13.1. Each feature lists the lowest tier at which it is demonstrated; CI runs T0, T1 and T2 on every PR (T2 may be limited to Kubernetes-touching paths), T3 on release.
- `make dev-up && make dev-e2e` from a clean checkout on a fresh machine succeeds without manual steps (checked in CI on a clean runner and periodically on a clean WSL2 box).
- Unit: Go tests for domain, CEL gates, definition validation; Temporal testsuite plus replay tests against recorded histories.
- Integration: testcontainers (Postgres, Temporal, Forgejo) with a recorded/fake model provider in the gateway for deterministic runs.
- E2E in CI on k3d: apply sample definitions → work item on a fixture repo → assert branch, tests, reviews, gate evaluation, approval signal, steering message handled, `pr_followup` fixes a seeded CI failure, merge queue handles a seeded conflict, promotion PR opened against a test GitHub org or second Forgejo.
- Environment tests: env-builder produces a snapshot for each fixture repo; sandbox start time from warm pool is measured and tracked.
- Security tests: prompt-injection fixtures (malicious issue text, poisoned `AGENTS.md`), egress-deny tests, credential-leak canaries in the sandbox.
- Live smoke on the staging cluster with real models under a small budget; check traces in Tempo, cost per merged PR in the UI.
- Eval regression: any change to an agent or pipeline definition runs its suite in CI and blocks on score regression.

## 16. First concrete steps
1. `git init`; monorepo skeleton, `go.mod`, buf/sqlc/goose configs, Makefile, `docs/adr/0001…` for the decisions above, `docs/threat-model.md` draft.
2. Local dev env (§13): compose core profile (Postgres+pgvector, Temporal, two Forgejos, MinIO), `make doctor/dev-up/dev-reset/dev-seed`, then the kind config with Cilium and Tilt; fixture repos in `dev/seed/`.
3. Clone and study OpenHands and Optio; write the adopt/wrap/build ADR.
4. First migration (projects, repositories, work_items, definitions, runs, llm_calls, events, repo_environments, outcome_metrics).
5. model-gateway (Anthropic + metering) → env-builder v1 → `claude-code` executor → the phase-1 hard-coded flow.

## Open questions
- Adopt or wrap OpenHands, or build the runtime (decided by the phase-0 ADR)?
- Which repo is the pilot, and what are its languages and CI?
- Self-hosting scale target (parallel agents, repos) to size sandbox nodes and the warm pool.
- Local machine budget: is 8 GB (compose core) / 12 GB (with obs and kind) available to Docker under WSL2? This sets the default profiles.
- Tilt vs Skaffold vs plain Makefile for the kind inner loop (decide in phase 0 with a short spike).
