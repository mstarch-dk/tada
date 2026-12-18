# Plan: Agentic SDLC Platform (working name "tada")

## Context
You want a platform that manages, orchestrates, reviews, monitors, improves and adapts autonomous AI agents. The agents design, build, test, improve and bug-fix software. It runs as Kubernetes services on Hetzner, uses Postgres for its data model, and has a UI and telemetry. It connects to the frontier models (Anthropic, OpenAI, Google) and to GitHub. Agent work moves up through layers of git repositories, and only work that passes every gate reaches the product repos. Agent types and pipelines are declared as definitions you can extend.

`/home/mstarch/tada` is empty, so this is a greenfield build.

**Decisions so far:**
- **Language:** Go for the control plane; TypeScript/React for the UI.
- **Workflow engine:** Temporal for durable orchestration.
- **In-progress git layer:** self-hosted Forgejo.
- **Agent executors:** pluggable. A native Go tool loop and wrapped agent CLIs (Claude Code, Codex, Gemini CLI) run side by side.

---

## 1. Architecture overview

```
                ┌──────────── UI (React/TS, Connect-RPC client) ─────────────┐
                │ boards · run viewer · approvals · definitions · evals · cost│
                └───────────────────────────┬────────────────────────────────┘
                                            │ OIDC (Keycloak)
┌───────────────────────────────────────────▼──────────────────────────────────────┐
│ control-plane API (Go, connect-go)  ── Postgres (CNPG) + pgvector                │
│   projects · work items · definitions registry · approvals · audit/event log     │
└───────┬─────────────────────┬─────────────────────┬──────────────────────────────┘
        │ start/signal        │                     │ webhooks
┌───────▼────────┐   ┌────────▼─────────┐   ┌───────▼────────────┐
│ Temporal       │   │ model-gateway    │   │ integrations       │
│ (PG-backed)    │   │ Anthropic/OpenAI/│   │ GitHub App, Forgejo│
│                │   │ Google; budgets, │   │ issue ingest, PRs, │
└───────┬────────┘   │ routing, metering│   │ status checks      │
        │            └────────▲─────────┘   └───────▲────────────┘
┌───────▼──────────────────┐  │                     │
│ orchestrator-worker (Go) │  │ run-scoped token    │
│ PipelineInterpreter wf,  │  │                     │
│ gates (CEL), promotion   │  │                     │
└───────┬──────────────────┘  │                     │
        │ creates pod / gRPC  │                     │
┌───────▼─────────────────────┴───┐        ┌────────┴──────────┐
│ sandbox pods (gVisor, own pool) │──git──▶│ Forgejo (staging) │──promote──▶ GitHub (product)
│ agent-runner: native loop | CLI │        └───────────────────┘
└─────────────────────────────────┘
Telemetry: OTel everywhere → Collector → VictoriaMetrics/Prometheus, Loki, Tempo → Grafana
```

### Services (all Go, one monorepo, one binary per `cmd/`)
| Service | Responsibility |
|---|---|
| `api` | Connect-RPC/REST API for the UI and CLI, RBAC, definitions registry, approvals inbox, event log |
| `orchestrator-worker` | Temporal workers: the generic `PipelineInterpreter` workflow plus activities (sandbox lifecycle, gates, git ops, promotion) |
| `agent-runner` | Runs inside each sandbox pod. Executes one agent step using the **native loop** or a **CLI adapter**, then streams events back over gRPC |
| `model-gateway` | The only holder of provider keys. Gives agents one unified API and handles routing/fallback, per-run/project budgets, rate limits, cost metering, prompt-cache hints and OTel GenAI spans |
| `integrations` | GitHub App (webhooks, issues→work items, PRs, checks) and Forgejo API/webhooks |
| `tada` CLI | Developer/admin CLI: apply definitions, start runs, tail logs |

---

## 2. Domain & data model (Postgres)
Migrations use **goose** or **atlas**. Typed queries use **sqlc**. Use `jsonb` for flexible payloads and `pgvector` for agent memory and code/knowledge retrieval.

- **Org/tenancy:** `orgs`, `users`, `teams`, `role_bindings`, `projects`
- **Repos:** `repositories`, with `layer ∈ {scratch, staging, product}`, a provider (forgejo/github) and a link to the upstream repo; `repo_credentials` holds references to secrets, never the secrets
- **Work:** `work_items` (epic/story/task/bug/improvement; source: UI, GitHub issue, agent-generated), `work_item_links`
- **Definitions** (immutable and versioned; content-hashed): `agent_definitions`, `pipeline_definitions`, `prompt_templates`, `gate_definitions`, `tool_definitions`
- **Execution:** `pipeline_runs`, `step_runs`, `agent_runs`, `llm_calls` (model, tokens in/out/cached, cost, latency), `tool_calls`, `artifacts` (metadata only; blobs go to S3)
- **Quality:** `reviews` (structured findings), `gate_evaluations`, `approvals` (who, when, decision, comment), `promotions` (staging SHA → product PR/SHA)
- **Improvement:** `eval_suites`, `eval_cases`, `eval_runs`, `scores`, `feedback` (human thumbs/labels on runs), `retrospectives`
- **Governance:** `budgets`, `policies`, an append-only `events` audit log (also the source for UI live updates via `LISTEN/NOTIFY` → SSE)

Large blobs (transcripts, logs, build artifacts) go to **Hetzner Object Storage** (S3-compatible).

---

## 3. Agent & pipeline definition layer (the extensible core)
Definitions are **YAML in a `platform-config` git repo** (GitOps). They are validated against a JSON Schema generated from Go types and synced into Postgres as immutable versions. The UI can edit them, and an edit becomes a PR to that repo.

**AgentDefinition** (example `implementer@v3`):
- `role`, `description`, `inputs`/`outputs` (JSON Schema; outputs are enforced as structured results)
- `executor: native | claude-code | codex | gemini-cli`
- `model_policy`: primary, fallbacks, max tokens, temperature/reasoning effort
- `prompt`: a template ref plus variables
- `tools`: an allowlist (fs, shell, git, test-runner, search, MCP servers)
- `sandbox`: image, CPU/mem, network egress profile, timeout
- `budget`: tokens, cost, wall-time, max iterations

**Starter agent catalogue:** `requirements-analyst`, `architect`, `planner` (breaks work into tasks), `implementer`, `test-writer`, `reviewer` (code, security, architecture variants), `bug-triager`, `bug-fixer`, `refactorer`, `docs-writer`, `release-manager`, `retrospective` (meta).

**PipelineDefinition:** a DAG of steps. Step kinds:
- `agent`: run an agent definition
- `parallel` / `fan_out`: e.g. 3 reviewers, or N tasks from the planner output
- `loop_until`: e.g. implement → test → fix until the gate passes or `max_iter`
- `gate`: checks + a CEL expression
- `human_approval`: Temporal signal with a timeout and escalation
- `sub_pipeline`
- `promote`: staging → product

Data flows between steps by referencing earlier outputs (`${steps.plan.output.tasks}`).

**Interpreter:** one generic, versioned Temporal workflow (`PipelineInterpreter`) walks the definition. Each run pins exact definition versions, so it stays reproducible and replay-safe. New step kinds register as Go plugins against a `StepExecutor` interface.

**Starter pipelines:** `feature` (analyse → plan → implement/test loop → parallel review → gates → human approval → promote), `bugfix` (triage → reproduce with a failing test → fix loop → review → promote), `refactor`, `dependency-upgrade`, `eval` (run an agent definition against an eval suite).

---

## 4. Git layering & promotion
1. **Scratch:** each agent run works on its own branch in a Forgejo repo, `runs/<run-id>/<step>`. These branches are cheap and disposable.
2. **Staging (integration):** a Forgejo mirror of each product repo. Agent branches merge into `staging/main` through Forgejo PRs once reviews and CI pass. CI runs as Temporal-orchestrated jobs in sandbox pods, or through Forgejo Actions runners; start with the Temporal-orchestrated jobs so gate data lands in our database.
3. **Product:** GitHub. The `promote` step builds a curated, squashed change set from staging and opens a **GitHub PR** through the GitHub App. It attaches the run summary, review findings and gate evidence. Merging requires human approval by default (branch protection plus a GitHub check run posted by the platform).

Sync rules: GitHub `main` is the source of truth. Forgejo mirrors pull from GitHub on a schedule and on webhooks. Agents rebase their branches before review. A `GitProvider` interface (Forgejo and GitHub implementations) keeps the hosting pluggable.

---

## 5. Gates & review
- **Gate checks**, each producing a typed result: build/test pass, coverage delta, lint/static analysis (golangci-lint, semgrep), secrets scan (gitleaks), dependency/container scan (trivy), diff size/scope limits, license check, reviewer-agent verdicts (structured: severity, file, line), LLM-judge rubric scores, human approvals.
- **Gate policy** is a CEL expression (google/cel-go) over check results, e.g. `tests.passed && reviews.all(r, r.blocking == 0) && coverage.delta >= -0.5`.
- Every gate evaluation is stored with evidence. This record backs both audit and the improvement loop.

---

## 6. Execution & sandboxing
- A dedicated **sandbox node pool** with **gVisor** `RuntimeClass` (Hetzner Cloud VMs have no reliable nested virtualization, which rules out Kata there). Pods are ephemeral, run as non-root, use a read-only base image plus a workspace volume, and have CPU/mem/time limits.
- **Cilium** network policies deny egress by default. Allowed destinations: model-gateway, Forgejo, package mirrors/proxies (Athens, npm and PyPI proxy caches), and anything else listed in the agent's egress profile.
- **Credentials:** a sandbox only gets a short-lived, run-scoped token (for the gateway and its scratch branch). It never sees provider API keys or GitHub credentials.
- **Executor interface** in `agent-runner`:
  - `native`: a Go tool-use loop over a provider-agnostic `Model` interface (Anthropic, OpenAI and Google implementations, all called through the gateway). Tools are Go implementations plus MCP clients.
  - `cli`: adapters that run Claude Code (`claude -p --output-format stream-json`), Codex CLI and Gemini CLI headless. Their base URLs point at the gateway, and adapters parse their streams into the platform's event schema.
- Treat everything an agent reads (repo contents, issues, web) as untrusted input. Keep tool allowlists tight, and never let an agent change gates or its own definition directly.

---

## 7. Telemetry & monitoring
- Every service and agent-runner is instrumented with **OpenTelemetry** (traces, metrics, logs), using the **OTel GenAI semantic conventions** for LLM spans. One trace spans a whole pipeline run: pipeline → step → agent → LLM/tool calls.
- Stack: OTel Collector → **VictoriaMetrics** (or Prometheus), **Loki** (logs), **Tempo** (traces), **Grafana** (ops dashboards, alerting).
- Domain metrics live in Postgres and the UI: cost per run/project/agent/model, success rate per agent-definition version, iterations-to-green, gate failure reasons, human override rate, lead time from work item to promotion.
- **Guardrails:** budget kill-switches in the gateway, stuck-run detection (Temporal heartbeats), and anomaly alerts (cost spikes, loops).

---

## 8. Improve & adapt loop (the meta layer)
1. **Eval suites:** golden tasks (sample repos plus a task plus hidden acceptance tests). Each agent or pipeline definition version is scored on them.
2. **Versioned rollout:** a new definition version runs in `shadow` or `canary` (x % of runs), and its metrics are compared with the current version before promotion.
3. **Retrospective agent:** reads failed or slow runs, human feedback and gate evidence. It proposes changes to prompts, tool allowlists or pipelines **as PRs to `platform-config`**. Those PRs go through evals plus human approval, so the platform improves itself through its own gates.
4. **Memory:** pgvector stores project knowledge, past decisions and known pitfalls, retrieved into agent context.

---

## 9. UI (React + TypeScript, Vite, Connect-ES generated client)
Views:
- Projects and work-item board
- Live pipeline-run DAG (SSE)
- Agent transcript viewer (messages, tool calls, diffs, cost)
- Review/diff view with findings
- **Approvals inbox**
- Definitions browser and editor (with schema validation and version diff)
- Eval results and version comparison
- Cost/budget dashboards
- Admin/RBAC

Grafana panels are embedded for ops metrics. Auth is OIDC via **Keycloak**.

---

## 10. Infrastructure on Hetzner
- **Provisioning:** Terraform with the `hcloud` provider. Kubernetes is **Talos Linux** on Hetzner Cloud (alternative: kube-hetzner/k3s), with hcloud CCM and CSI, a private network, Hetzner firewalls and a Hetzner LB.
- **Node pools:**
  - `system`: 3× CX/CPX
  - `platform`: CCX for Postgres, Temporal and observability
  - `sandbox`: CCX dedicated vCPU, autoscaled, tainted
  - Optional dedicated (Robot) servers later for heavy CI
- **GitOps:** Argo CD deploys everything from `deploy/`. Helm charts for our services; upstream charts for CloudNativePG, Temporal, Forgejo, Keycloak, cert-manager, ingress (Traefik), Cilium, the observability stack and External Secrets.
- **Postgres:** CloudNativePG with 3 instances, WAL archiving and backups to Hetzner Object Storage, and PITR. Separate databases for `tada`, `temporal`, `temporal_visibility`, `forgejo` and `keycloak`.
- **Secrets:** SOPS (age) in git for bootstrap, plus External Secrets backed by OpenBao for runtime provider keys and the GitHub App key.
- **Environments:** `dev` (local k3d plus docker-compose), `staging` cluster, `prod` cluster, in an EU region (fsn1/nbg1/hel1) for GDPR.

---

## 11. Monorepo layout
```
tada/
  cmd/{api,orchestrator-worker,agent-runner,model-gateway,integrations,tada}/
  internal/{domain,store(sqlc),pipeline(interpreter,steps),agents(executors,tools),
            models(anthropic,openai,google),gitprov(forgejo,github),gates(cel),
            sandbox(k8s),telemetry,auth}/
  proto/              # buf: API + runner protocol
  db/migrations/
  web/                # React UI
  definitions/        # schemas + example agents/pipelines (seed for platform-config)
  images/             # sandbox base images (go, node, python toolchains)
  deploy/{terraform,talos,helm,argocd}/
  evals/              # golden tasks + sample repos
  docs/adr/           # architecture decision records
```

---

## 12. Phased roadmap

| Phase | Goal | Key deliverables |
|---|---|---|
| **0. Foundations** (≈2–3 wks) | Skeleton and environments | Monorepo, buf/sqlc/goose, CI (GitHub Actions), local k3d + compose (PG, Temporal dev, Forgejo), Terraform+Talos cluster on Hetzner, Argo CD, CNPG, Temporal, observability stack, Keycloak; ADRs for each decision above |
| **1. Walking skeleton** (≈3–4 wks) | One agent changes code end to end | Core schema + API; model-gateway (Anthropic first, metering, budgets); sandbox pod lifecycle with gVisor; native executor with fs/shell/git tools; hard-coded workflow: work item → implementer on Forgejo scratch branch → run tests → Forgejo PR |
| **2. Definitions & pipelines** (≈4 wks) | Extensibility | YAML schemas, `platform-config` sync, `PipelineInterpreter` with agent/parallel/loop_until/gate/human_approval steps, CEL gates, reviewer + test-writer agents, UI v1 (runs, transcripts, approvals) |
| **3. Integrations & promotion** (≈3 wks) | Real product flow | GitHub App (issues → work items, promotion PRs, check runs), Forgejo↔GitHub mirroring, `promote` step, OpenAI + Google providers, CLI executor adapters (Claude Code, Codex, Gemini CLI) |
| **4. Observability & governance** (≈2–3 wks) | Insight and control | Full OTel GenAI tracing, cost and quality dashboards, budget kill-switches, RBAC, audit views, alerting |
| **5. Improve & adapt** (≈4 wks) | Self-improvement | Eval suites/runner, versioned canary/shadow rollout, retrospective agent → PRs to platform-config, pgvector memory |
| **6. Hardening & scale** (ongoing) | Production-grade | Security review/threat model (prompt injection, sandbox escape, supply chain), DR drills, sandbox autoscaling, multi-tenant isolation, SBOM/signing (cosign) |

The MVP is the end of phase 3: a GitHub issue on a real repo becomes a reviewed, gated, human-approved GitHub PR, produced by agents working in Forgejo.

---

## 13. Verification strategy
- **Unit:** Go tests for the domain, CEL gates and definition validation. Temporal workflows tested with the `testsuite` env plus **replay tests** against recorded histories, so a version change can't break running workflows.
- **Integration:** testcontainers (Postgres, Temporal dev server, Forgejo), with a **fake/recorded model provider** in the gateway so pipeline tests are deterministic and free.
- **E2E (CI, on k3d):** apply the sample definitions → create a work item on a fixture repo in `evals/` → assert: scratch branch created, tests ran, reviewer findings stored, gate evaluated, approval signal resumes the run, promotion PR opened (against a test GitHub org or a second Forgejo standing in for GitHub).
- **Live smoke on staging cluster:** the same scenario with real models under a small budget, checking traces in Tempo and cost in the UI.
- **Eval regression:** every change to an agent or pipeline definition runs its eval suite in CI and blocks on score regression.

## 14. First concrete steps (when execution starts)
1. `git init`; create the monorepo skeleton, `go.mod`, buf, sqlc and goose configs, Makefile, and docs/adr/0001–0006 for the decisions above.
2. Local dev environment: docker-compose with Postgres, Temporal and Forgejo, plus a k3d profile.
3. First migration (projects, repositories, work_items, definitions, runs, llm_calls, events).
4. model-gateway with the Anthropic provider and metering, then agent-runner native loop, then the hard-coded phase-1 workflow.
