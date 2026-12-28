# Plan v3: Agentic SDLC Platform ("tada")

Supersedes `01-platform-plan-v2.md`. v1 and v2 are kept for history. v3 folds in the twelve amendments from `03-adversarial-review.md`; evidence for the market positioning is in `02-landscape-review.md`. Section 0 lists what changed.

## Context
A self-hosted platform that manages, orchestrates, reviews, monitors, improves and adapts autonomous AI agents that design, build, test, improve and bug-fix software. It runs on Kubernetes on Hetzner, uses Postgres, has a UI and telemetry, integrates with the frontier model providers and GitHub, and promotes work through layered git repositories (in-progress → vetted product).

The market is crowded. Sandboxed agents, issue→PR flow, wrapped CLIs and Temporal are commodity. **tada's differentiators** are: (1) the two-tier git model with evidence-backed promotion, (2) verification gates that are hard to game, (3) versioned declarative definitions, and (4) an operator workbench and evaluation loop that make agent flows measurably improvable. v3 builds those first and proves value against an off-the-shelf baseline before investing in heavy infrastructure.

**Decisions:** Go control plane, React/TS UI, Temporal, Postgres, self-hosted Forgejo for in-progress work, GitHub for product, pluggable executors (wrapped CLIs default), Hetzner for production, Docker Compose + kind for the local inner loop.

## Guiding principles
1. **Prove value before building the platform.** Baseline against off-the-shelf tools; first real PR within about 4 weeks.
2. **Build the differentiators first;** adopt or wrap commodity parts.
3. **Verification is the product.** Prefer verifiers in this order: deterministic > executable (compile, types, tests, mutation) > independent model judge > human. Spend human attention only where cheaper layers cannot decide.
4. **Environment quality beats model cleverness.**
5. **The sandbox boundary is the permission model.** Quarantine and egress control replace per-action prompts.
6. **Measure outcomes, not activity,** and always pair a target metric with guardrails (Goodhart).
7. **Reviewer attention is the scarce resource.** Limit work in progress to what reviewers can absorb.
8. **Everything is reproducible and replayable:** run manifests, recorded activities, pinned versions.
9. **Typed artifacts over shared chat.** Agents hand off structured, immutable artifacts; memory is scoped, reviewed and write-gated.
10. **Security from day one.** The platform holds keys and reads untrusted text.
11. **The inner loop runs on a laptop.** The full flow works locally with no cloud accounts and no model spend by default.
12. **Keep the definition language small** until real pipelines demand more.
13. **State scope explicitly.** What tada refuses to do is as important as what it does.

---

## 0. What changed from v2
| Review item | Where in v3 |
|---|---|
| 1 Baseline phase | §16 phase 0.5; success criteria relative to baseline |
| 2 MVP cut list, first value in ~4 weeks | §14, §16 |
| 3 Intake design | §3 |
| 4 Release/deploy/incident scope; triggers | §3.4, §3.5 |
| 5 Verification gates | §6 |
| 6 Staging↔product reconciliation | §5 |
| 7 Operator workbench | §9 |
| 8 Run manifest, recorded activities | §2, §9.4 |
| 9 Experimentation design | §10 |
| 10 MCP gateway, typed artifacts, gated memory | §8 |
| 11 Temporal design rules | §12 |
| 12 Provider terms, rate limits, economics, kill switches, cache poisoning, readiness, sidecars | §7, §11, §13 |

---

## 1. Architecture
*(Note 2026-12-19, TASK-1.30: this sketch is kept as it was planned. The current architecture, with the decisions of the ADRs, is in [docs/architecture/](../docs/architecture/README.md).)*

```
UI (React/TS, Connect-RPC) ── OIDC (Dex or Forgejo OIDC; dev auth locally)
        │
api (Go) ── Postgres (+pgvector)
        │ start/signal
Temporal ─ orchestrator-worker (PipelineInterpreter, gates, promotion, PR follow-up, triggers)
        │
sandbox (gVisor pod | docker) ── agent-runner ── executor: cli (default) | native (later)
        │                │ tool calls                │ model calls
        │          mcp-gateway ── MCP servers   model-gateway ── Anthropic / OpenAI / Google
        │
Forgejo (staging) ──promote (tree-hash verified)──▶ GitHub (product, authoritative CI)
Object storage: transcripts, recorded activities, artifacts, snapshots
Telemetry: OTel → Prometheus / Loki (Tempo later) → Grafana
```

Services (one Go monorepo, one binary per `cmd/`):
`api`, `orchestrator-worker`, `agent-runner`, `model-gateway`, `mcp-gateway` (policy layer over an adopted gateway), `integrations` (GitHub App, Forgejo, webhooks), `env-builder`, `tada` CLI.

---

## 2. Data model (Postgres)
Tooling: goose/atlas, sqlc, pgvector. Blobs in S3-compatible storage (MinIO locally, Hetzner Object Storage in production). Append-only `events` as the audit log. *(Note 2026-12-19, TASK-1.28: goose, see [ADR-0009](../docs/adr/0009-postgres-as-the-only-database.md).)*

- **Org/tenancy:** orgs, users, teams, role_bindings, projects.
- **Repos:** repositories (`layer ∈ {scratch, staging, product}`, provider, upstream link, **supported/readiness status and score**), repo_credentials (references only), `repo_environments` (spec, service sidecars, snapshot id, deps hash, built_at, status), `repo_context_files` (AGENTS.md/CLAUDE.md content + hash), `protected_paths`.
- **Work:** work_items (epic/story/task/bug/improvement/maintenance; source; **state machine incl. `needs_info`, `ready`, `declined`**), work_item_links, `acceptance_criteria` (text, check mapping, confirmed_by), `triggers` (schedule/webhook/metric rule, budget).
- **Definitions** (immutable, content-hashed, signed): agent_definitions, pipeline_definitions, prompt_templates, gate_definitions, tool_definitions.
- **Execution:** pipeline_runs, step_runs, agent_runs, llm_calls, tool_calls, **`run_manifests`** (model id and snapshot, sampling params, executor/CLI version, tool and MCP server versions + tool-description hashes, AGENTS.md hash, env snapshot id, memory ids retrieved, gateway mode, definition versions), **`recorded_activities`** (references to redacted prompts, tool outputs and responses in object storage; retention policy), `artifacts` (typed, schema-versioned, immutable).
- **Steering:** run_messages, run_interventions (pause/redirect/takeover).
- **PR/merge:** pr_feedback_events, merge_queue_entries, promotions (staging SHA, tested tree hash, promoted tree hash, product PR).
- **Quality:** reviews (structured findings), gate_evaluations (+evidence), approvals (**reason codes, time-to-decision, diff size, opened-diff flag**), `human_edits` (diff between agent PR and merged result), `seeded_defects` and `seeded_defect_results`.
- **Failure analysis:** `failure_classes` (taxonomy), `run_classifications` (class, confidence, confirmed_by).
- **Evaluation/experiments:** eval_suites, eval_cases (frozen repo SHA, task text, env snapshot, hidden checks, source run), eval_runs, `eval_repeats`, scores, `experiments`, `experiment_arms`, `assignments`, metric definitions (+ guardrails).
- **Memory:** `memories` (scope, content, provenance, confidence, expiry, status `proposed|accepted|rejected|expired`, arm scope).
- **Outcomes:** `outcome_metrics` (merged, reverted within N days, human edit volume, reviewer minutes, time to merge, cost).
- **Governance:** budgets (per task type), policies, `circuit_breakers`, `kill_switches`.

---

## 3. Intake, triggers and scope

*(Note 2026-12-22: work items become a backlog that people, their assistants and tada's agents share: hierarchy, dependencies, priority, milestones, notes and follow-ups. It lives in Postgres, on par with Backlog.md, with a command line and MCP as ways in. tada starts released items by itself, in their order. GitHub Issues are not used. See [ADR-0038](../docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md) and the [user stories](../docs/user-stories.md).)*

### 3.1 Intake pipeline
Work items enter as `draft` and pass through:
1. **Definition-of-ready check:** has a reproducible description, expected behaviour, and a target repo.
2. **Duplicate and relatedness detection** against open and recent items.
3. **Suitability triage** (`requirements-analyst` + rules): route to an agent pipeline, *split* into smaller items, *decline* (with reason), or *human-only*. Inputs: size and risk estimate, repo readiness, task type supported at MVP.
4. **Acceptance criteria:** the agent proposes criteria; a human confirms before implementation. Each criterion is later mapped to a check (§6).
5. **Cost estimate** from historical per-type cost; item blocked if above the per-type budget.

### 3.2 Clarification loop
If the agent needs information it emits structured questions and the run moves to `needs_info`: the run **suspends and releases its sandbox** (Temporal wait, no resources held), notifies the requester, and resumes on answer or times out to `declined`.

### 3.3 Supported task types (explicit scope)
MVP supports: bug fix, small feature, test addition, refactor (behaviour-preserving), dependency upgrade. **Refused at MVP, with a clear message:** DB migrations affecting production data, infrastructure-as-code apply, multi-repo coordinated changes, UI work needing visual verification (added later with screenshot gates), security-sensitive changes (auth, crypto) without mandatory human design review. *(Note 2026-12-18, TASK-1.23: the MVP is stricter in three places. It refuses every database migration, changes to infrastructure files and not only applying them, and security-sensitive changes even with a design review. Any type not listed as supported is refused too. See [ADR-0006](../docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md).)*

### 3.4 Trigger model
Pipelines start from: a work item, a **schedule** (dependency upgrades, vulnerability triage, flaky-test quarantine, docs drift, stale-branch cleanup, tech-debt sweeps), a **webhook** (issue label, CI failure, production alert), or a **metric rule**. Each trigger has its own budget, concurrency cap and kill switch. *(Note 2026-12-19, TASK-1.22: a production alert starts no run before phase 6. See [ADR-0018](../docs/adr/0018-tada-ends-at-the-merged-product-pull-request.md).)*

### 3.5 Release, deploy and incident scope (decision recorded in an ADR in phase 0)
Default for v3: **tada's responsibility ends at a merged product PR.** Release, deploy and rollback stay in the product repos' existing pipelines. tada ingests **production signals** (reverts, incident labels, alert webhooks) and links them to the originating run so revert and rework metrics are real. Adding `release` and `incident` pipelines is a phase 6 option, not an MVP item. *(Note 2026-12-19, TASK-1.22: decided in [ADR-0018](../docs/adr/0018-tada-ends-at-the-merged-product-pull-request.md). Reverts are recorded from phase 1, incident labels and alerts from phase 4. Only links that are certain count in a metric.)*

### 3.6 Pilot and dogfooding policy
Pilot first on a non-critical repo with real tests and CI. Using tada's own repo as a pilot is allowed only after **protected paths** (gates, definitions, eval cases, `platform-config`, CI config) are enforced by Forgejo and GitHub branch protection so that no agent run can modify what judges it. *(Note 2026-12-19, TASK-1.25: the list, the enforcement on both hosts and the further conditions for tada's own repo are in [ADR-0016](../docs/adr/0016-protected-paths-and-dogfooding-rules.md). Not before phase 2.)*

---

## 4. Definition layer
*(Note 2026-12-22: all supported types share one general pipeline. The agent chooses how it works, and tada chooses the checks from the type, the criteria and the change: [ADR-0039](../docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md).)*

YAML in a `platform-config` git repo, JSON-Schema validated, synced into Postgres as immutable signed versions (cosign); UI edits become PRs; `platform-config` is a protected path.

**AgentDefinition:** role, I/O artifact schemas, `executor` (`claude-code` default, then `codex`, `gemini-cli`; `native` deferred), model policy (primary, fallback **in a different family where the role requires independence**), prompt template ref, tool allowlist (tool-level, by name via the MCP gateway), sandbox profile (image, resources, egress profile, **service sidecars**), budget, `independence` constraints (e.g. reviewer must differ from implementer model family). *(Note 2026-12-18, TASK-1.18: the default executor is `openhands`; see [ADR-0003](../docs/adr/0003-run-agents-with-the-openhands-agent-server.md).)*

**PipelineDefinition v1 step kinds:** `agent`, `loop_until`, `gate`, `human_approval`, `promote`, `pr_followup`, `await_input` (clarification). **Deferred until a real pipeline needs them:** `parallel`/`fan_out`, `sub_pipeline`, plugin step types.

**Starter agents:** `requirements-analyst`, `planner`, `reproducer` (writes the failing test), `implementer`, `test-writer`, `reviewer` (code, security), `bug-triager`, `retrospective`. **Starter pipelines:** `bugfix` (triage → reproduce & freeze test → fix loop → gates → review → approval → promote → PR follow-up), then `feature`, then maintenance pipelines (`dependency-upgrade`).

**Repo context:** every run reads `AGENTS.md`/CLAUDE.md and injects it; hash recorded in the manifest.

---

## 5. Git layering, promotion and reconciliation
*(Note 2026-12-22: a person releases work with a mode, `auto`, `plan` or `manual`, and merges on GitHub. Where the owner allows it, pull requests open without an approval in tada, one for each item: [ADR-0040](../docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md).)*


**Layers:** scratch branches (per run, Forgejo) → staging (`staging/main`, Forgejo mirror of the product repo) → product (GitHub). **GitHub `main` is the source of truth.**

**Authority rule:** staging gates decide *whether to promote*; **GitHub CI on the promotion PR is authoritative for product.** Disagreements between the two are logged as `ci_divergence` events and tracked as a metric.

**Promotion integrity:** gate evidence is bound to the staging commit and its **tree hash**. Before opening the promotion PR, `promote` verifies that the tree being promoted equals the tree that passed gates; any difference (rebase, human edit) invalidates evidence and re-runs gates.

**Reconciliation rules (designed and prototyped in phase 1):**
- Humans may commit to GitHub, edit the promotion PR, or force-push. A **sync controller** watches GitHub `main` and the promotion PR; staging resets to product `main` after each promotion and **replays unpromoted staging commits** on top; in-flight agent branches are rebased and their evidence marked stale. *(Note 2026-12-19, TASK-1.25: Forgejo refuses a force push to a protected branch. A reset is a new commit with the product's tree, or lifts the rule for a moment; a rebased run gets a new branch. See [ADR-0016](../docs/adr/0016-protected-paths-and-dogfooding-rules.md).)*
- Squash merges produce different SHAs in the two tiers; the promotions table records the mapping (staging SHA range ↔ product SHA).
- Human edits on a promotion PR are captured as `human_edits` (feedback signal) and cause gate re-run.

**Merge queue:** per-repo queue serialises staging merges, reruns gates on the rebased tip (that result, not independent branch results, is what counts), routes conflicts back to the agent with bounded retries or to a human.

**Phase 1 prototype scenario (mandatory):** concurrent human commit to GitHub while an agent PR is in staging; verify resync, stale-evidence handling and tree-hash check.

`GitProvider` interface (Forgejo, GitHub). A contract-test suite runs against both; nightly CI runs it against a real GitHub test org.

---

## 6. Verification and gates

### 6.1 Verification hierarchy and gate set
Gate checks (typed results, evidence stored, policy as CEL):
- **Build / tests / lint / static analysis / secrets scan / dependency + container scan / licence / diff size and scope.**
- **Test-integrity gate:** diff may not delete, skip or loosen existing tests or assertions without an explicit, human-visible exception.
- **Frozen reproduction test:** for bugs, the `reproducer` agent (different model family from the fixer where possible) produces a failing test first; it is frozen, and the fixer cannot edit it. The gate requires fail-before, pass-after.
- **Baseline-failure recording:** the suite runs before the agent starts; known failures and flaky tests are stored. A failure on a known-flaky test is a distinct outcome from a real failure; rerun policy and quarantine list per repo.
- **Changed-line coverage** (not total coverage) and **mutation testing on changed code** where the language and runtime cost allow.
- **Acceptance traceability:** every confirmed acceptance criterion maps to a check (test or explicit human confirmation); unmapped criteria block the gate.
- **Independent reviewer:** reviewer agent runs on a different model family from the implementer, receives deterministic analyser findings first, and outputs structured findings (severity, file, line, blocking).
- **Protected-path gate:** any change to protected paths requires human approval and cannot be made by agent runs.
- **Code-health tracking:** complexity, duplication, dependency count, lint-suppression count and architectural conformance (module boundaries, banned imports), tracked over time per repo.
- **Human approval** by risk tier.

### 6.2 Risk tiers
Each change gets a tier (docs/test-only, low, medium, high) from path and diff rules. The tier sets required reviewers and whether human review can be skipped. Only the low tier may skip it, only after the repo has a positive track record in outcome metrics, and with **random audit sampling** (a fixed percentage of skipped reviews goes to a human anyway). *(Note 2026-12-22: the merge on GitHub is always a person's decision, also for the low tier: [ADR-0040](../docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md).)*

### 6.3 Reviewer calibration and approval hygiene
- **Seeded defects:** known-bad diffs from your own history are injected into a share of review tasks. Catch rate and false-positive rate are tracked for the reviewer agent and for human reviewers.
- **Approval hygiene metrics:** time-to-decision vs diff size, approvals without opening the diff, approval rate by reviewer. Structured reject-reason codes are mandatory.
- **WIP limit:** a cap on agent PRs awaiting review per repo and per reviewer, derived from measured reviewer throughput; admission control holds new runs when exceeded.
- **PR size limits;** the planner splits oversize work.

### 6.4 PR follow-up (`pr_followup`)
After a PR opens (staging and product), the workflow handles CI failures, review comments and merge conflicts via the agent, with a retry cap and escalation. Triggered by webhooks and signals; polling is fallback only. All webhook handlers dedupe by delivery id and are idempotent.

---

## 7. Execution, environments and sandboxing
- **Sandboxes:** gVisor pods (production), Docker containers (local). Ephemeral, non-root, resource limits, Cilium default-deny egress, run-scoped short-lived tokens. No provider or GitHub credentials inside. The sandbox plus egress allowlist is the permission boundary; agents run without per-action confirmation inside it. *(Note 2026-12-18, TASK-1.29: this holds from the first real run. The phase 1 pilot meets it without Kubernetes: gVisor in Docker on a separate server, with default-deny egress by Docker networks and firewalls instead of Cilium. See [ADR-0005](../docs/adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md).)*
- **Reachable from a sandbox:** model-gateway, mcp-gateway, Forgejo, package mirrors, and anything in the agent's egress profile. Nothing else.
- **Environment spec** per repo: devcontainer or Nix flake (or override in `platform-config`), plus **declared service sidecars** (Postgres, Redis, etc., as pod containers) for tests that need services. Docker-in-Docker is not supported under gVisor; repos that require it are marked unsupported unless an alternative runtime (Sysbox/Kata where available) is approved. Hetzner Cloud VMs do not reliably support nested virtualisation.
- **Repo readiness assessment** at onboarding: builds headlessly, tests run green, duration, flaky rate, docs/AGENTS.md present. Produces a score and a supported/unsupported decision; low-readiness repos are visible instead of discovered through failed runs. An `env-builder` agent can draft the environment spec for human approval.
- **Snapshots and warm pool:** `env-builder` snapshots each registered repo on a schedule (target 30 min) and on push, **built only from reviewed default-branch code**; warm pool for hot repos; sandboxes are never reused between runs without full reset; **package caches are mounted read-only into runs**.
- **Steering:** message/pause/resume/takeover via Temporal signals; takeover hands a branch and shell to a human and records the intervention.
- **Concurrency and admission control:** per-repo, per-trigger and per-org limits; cost-aware and WIP-aware admission (§6.3).
- **Executors:** `cli` adapters parse stream-json/events into the platform schema, pointed at the gateways; CLI versions pinned in images with a contract test per adapter. `native` loop deferred.
- **Adopt/wrap/build ADR:** phase 0 studies OpenHands and Optio; outcome recorded. *(Note 2026-12-18, TASK-1.18: the first executor wraps the OpenHands agent server, for Claude models and for models on the Hetzner Inference API. CLI executors such as `claude-code` come later, behind the same interface. See [ADR-0003](../docs/adr/0003-run-agents-with-the-openhands-agent-server.md).)*

---

## 8. Tool and context layer

### 8.1 MCP gateway (adopt behind a tada policy layer)
The only tool endpoint reachable from sandboxes. Provides:
- **Per-run, per-agent authorisation:** run-scoped token; **tool-level allowlists** from the agent definition; deny by default.
- **Audit:** every call written to `tool_calls` with run id, redacted arguments, result size, trace id.
- **Secret injection:** MCP servers hold credentials; sandboxes never do.
- **Tool-definition pinning:** names, descriptions and schemas hashed at registration; changes blocked until re-approved (guards against rug-pulls and description injection). Hashes go in the run manifest.
- **Limits:** rate, output size, timeouts; flagging of instruction-like content in outputs from untrusted sources.
- **Isolation:** third-party and high-risk MCP servers run in their own containers.
- **Choice:** evaluate open-source gateways (IBM ContextForge, Docker MCP Gateway, agentgateway) in phase 0. Verify auth defaults (one benchmark found some serving tools unauthenticated) and per-run scoping from the repos' docs. ADR records the decision. Model-gateway and MCP gateway share auth/metering libraries but stay separate services. *(Note 2026-12-19, TASK-1.20: agentgateway, with tada's `mcp-gateway` as a policy service behind its hook, see [ADR-0015](../docs/adr/0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md).)*

### 8.2 Context and state between agents
1. **Typed immutable artifacts** (`plan`, `reproduction-test`, `diff`, `review-findings`, `gate-results`) with schema versions are the primary handoff. Steps read declared inputs only.
2. **The repo is shared working state:** AGENTS.md, ADRs, a per-work-item spec and **progress file plus checklist** on the scratch branch, read first by each new session for long tasks.
3. **Summarised handoffs, not transcripts.**
4. **Memory (pgvector)** is a read-mostly service exposed via the MCP gateway: scoped (run, work item, repo, org), with provenance, confidence, expiry and version; **write-gated** (agents propose; a check or human accepts); human-reviewable and editable in the UI; **arm-scoped** during experiments. *(Note 2026-12-22: the notes of finished items in the backlog come first, see [ADR-0038](../docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md).)*
5. **Taint and provenance:** output from agent A is untrusted input to agent B; anything derived from issue text, web content or third-party repos is untrusted. **Lethal-trifecta check on every agent definition at validation time:** no agent may have private-data access, untrusted-content exposure and an outbound channel together.
6. **A2A** is out of scope unless federating with external agent systems.
Free-form shared memory and agent-to-agent chat are **not** supported.

---

## 9. Operator workbench (agent-engineer experience)

Personas: **Requester**, **Reviewer**, **Agent engineer**, **Owner**.

### 9.1 Attention inbox and failure taxonomy
Ranked inbox of failed, stuck, `needs_info`, over-budget and escalated runs, **grouped by failure class**. Starter taxonomy: *spec ambiguity, wrong approach, missing context, tool/environment failure, flaky test, gate too strict, gate too lenient, reviewer miss, model error, budget/timeout, provider outage.* Runs are classified (LLM-assisted, human-confirmed on a sample); a dashboard shows class counts over time and per definition version.

### 9.2 Investigating a run
Step waterfall (time, cost, tokens), decisive-step highlight, transcript with tool calls, diffs, the manifest (what exact versions ran), evidence, and links to production signals.

### 9.3 Turning failures into improvements
- **Run → eval case** in one click (frozen repo SHA, task text, env snapshot, hidden check).
- **Counterfactual re-run:** re-run from step N with a modified definition against recorded activities and the same frozen inputs.
- **Agent playground:** run one agent on one fixture interactively.
- **Pipeline dry-run and step-through:** no-side-effect mode; pause before step N with editable input.
- **Paired comparison view:** per-task results for two versions, pass@1 and pass^k, confidence intervals, cost and latency, and an explicit **list of tasks that regressed**.
- **Definition editor:** schema validation with useful errors; diff view showing the last eval result next to each version; documented "add an agent" path.

### 9.4 Feedback capture
Structured **reject-reason codes**; `human_edits` (diff between the agent's PR and what merged) linked to run, agent and prompt version; reviewer annotations; all feed the taxonomy and the retrospective agent.

### 9.5 Reviewer experience
Summary of change and intent, evidence checklist (gates, traceability, risk tier), risk highlights, size warnings, and the WIP/queue view. Audit-sampled items are indistinguishable from normal ones.

### 9.6 Reproducibility
Run manifest (§2) stored for every run. Full prompts, tool outputs and responses stored in object storage with **secret/PII redaction and a retention policy**. "Replay" in tada means replaying from recorded activity results, since Temporal replays workflow logic, not LLM calls.

---

## 10. Experimentation and improvement

**Principles:** run-to-run noise is large (single-run pass rates can vary by several points even at temperature 0); pilot volume is too low for live significance (≈390 tasks per arm to detect a 50%→60% lift at α=0.05, 80% power); arms interfere through shared repo state, queues, reviewers and memory; outcome metrics are late; providers drift.

**Order of use:**
1. **Offline paired evaluation** on frozen tasks from your own historical issues and the baseline runs. Same tasks under both versions, **k ≥ 3 repeats**, pass@1 and pass^k, paired tests (e.g. McNemar on discordant pairs), per-task regression list. Held-out cases the agents never see; agents cannot read or modify eval cases or gates.
2. **Shadow mode:** candidate runs on live tasks with no publication (no PR, no memory writes); compared with the production run on the same task. ~2× cost, paired data.
3. **Canary (e.g. 10%)** as a **safety check**, not a significance test: guardrails on cost, error rate, rejection rate with automatic rollback.
4. **Design rules:** randomise per work item, stratified by repo and size; arm-scoped memory; pre-registered primary metric and stop rule; cap concurrent experiments; run arms concurrently; pin exact model snapshots in the manifest.
5. **Bandits** only once volume exists.

**Metrics:** primary and guardrail per experiment (merge rate, revert rate, rework, cost per merged PR, change size, human minutes). Cost per merged PR is the headline cost metric.

**Retrospective agent:** reads classified failures, reject reasons, human edits and interventions; proposes prompt/tool/pipeline changes **only as PRs to `platform-config`**, which must pass offline evals and human approval. It cannot touch gates or eval cases.

---

## 11. Telemetry, economics and guardrails
- **OTel** everywhere with GenAI semantic conventions; one trace per pipeline run. MVP stack: Prometheus, Loki, Grafana; Tempo added when tracing needs it.
- **Outcome dashboard:** merged-PR rate, revert rate within N days, human edit volume, time to merge, reviewer minutes per PR, first-pass gate success, intervention rate, `ci_divergence` rate, seeded-defect catch rate, approval hygiene, code-health trend.
- **Unit economics:** after the baseline (phase 0.5), estimate cost per merged PR by task type; set per-type budgets; decide the acceptable range. Budgets are enforced by the gateways.
- **Provider management in model-gateway:** priority queueing for rate limits and 429s; cross-provider fallback that respects independence constraints; quota visibility; prompt caching; batch API for evals; model-retirement alerts.
- **Kill switches and circuit breakers:** global, per-repo, per-agent and per-trigger pause; circuit breaker after N consecutive failures or a cost spike; **no irreversible actions** (force-push, branch deletion, deploys) outside the audited promotion step; documented recovery for a damaged staging branch.
- **Stuck-run detection** via Temporal heartbeats and timeouts; anomaly alerts for cost spikes and loops.

---

## 12. Temporal design rules
- Transcripts, diffs, logs and artifacts go to object storage; workflows and activities pass **references**, not payloads (payload and history sizes are limited).
- Each agent step is a **child workflow** or a single long-running activity with heartbeats; the parent holds only step results and references.
- Use **continue-as-new** for long loops and long-lived triggers.
- **Version the interpreter:** use worker versioning or patching; definitions are data but interpreter code changes. Replay tests against recorded histories are mandatory in CI.
- Human waits (approval, clarification) are signals/timers with timeouts and escalation; **no sandbox held during waits.**
- Activities are idempotent; git and PR operations carry idempotency keys.

---

## 13. Security, provider terms and compliance
- **Threat model before phase 1** (`docs/threat-model.md`): prompt injection via issues, repo content, web and tool outputs; sandbox escape; credential theft via the gateways; malicious dependencies; tampering with definitions, gates or evals; webhook spoofing; cache and snapshot poisoning; poisoned memory; MCP tool-description injection.
- **Provider terms and data handling (decision in phase 0, ADR):** confirm that automated, multi-run use of wrapped CLIs behind a gateway is permitted under the API or commercial terms; run **API or enterprise credentials, not consumer-subscription logins**, in sandboxes; choose data-retention settings (zero-retention where available) and EU-region endpoints where offered; per-repo flag for "code may be sent to providers". *(Note 2026-12-18, TASK-1.21: the flag has three levels, `none`, `eu` and `standard`; see [ADR-0004](../docs/adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md).)*
- Signed definitions; protected `platform-config`; platform dependency scanning and SBOM from the first release.
- Audit log for every credential use, tool call, promotion and approval; commit attribution and signing for agent commits; licence scanning of generated code.
- Compliance notes: GDPR for any personal data in repos or issues; Cyber Resilience Act implications if products are sold in the EU.
- Security review gate before the first run against a real repo; leak-canary and prompt-injection fixtures in tests. *(Note 2026-12-19, TASK-1.28: the review checks the [minimum controls](../docs/threat-model.md#before-the-first-run-on-a-real-repository) of the threat model. They bring parts of later phases into phase 1: protected paths, credentials per run, login, a package mirror, budgets and a stop switch. The tasks are in milestone `m-1`.)*

---

## 14. Infrastructure: MVP cut list and growth path

**MVP (through the first real pilot):**
- Local Docker Compose stack for development; a **single Hetzner server (or small k3s cluster) for the pilot**, Terraform-provisioned. *(Note 2026-12-18, TASK-1.29: the pilot has two servers, one for the platform and one that runs only sandboxes; see [ADR-0005](../docs/adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md). This also replaces "single-node deployment" in section 16.)*
- Postgres as a simple operator-managed or StatefulSet instance with WAL archiving/backups to Object Storage; separate databases for tada, temporal, forgejo.
- Temporal (Postgres-backed), Forgejo, MinIO or Hetzner Object Storage.
- Auth: **Dex or Forgejo OIDC** (dev auth locally); no Keycloak. *(Note 2026-12-19, TASK-1.24: Dex, with login through GitHub, from phase 1. Roles are kept in tada. `orchestrator-worker` issues the run tokens, and each run has its own Forgejo user. See [ADR-0019](../docs/adr/0019-dex-for-people-and-own-credentials-for-each-run.md).)*
- Secrets: **SOPS (age) + External Secrets-compatible** layout; no OpenBao.
- Observability: Prometheus, Loki, Grafana, OTel Collector. No Tempo, no VictoriaMetrics. *(Note 2026-12-18, TASK-1.9: the local `obs` profile does include Tempo, so that traces can be found in Grafana during development. This line still holds for deployments.)*
- Registry: Forgejo packages; no Harbor.
- gVisor sandbox node pool tainted for sandboxes once on Kubernetes. *(Note 2026-12-18, TASK-1.29: only the node pool waits for Kubernetes. gVisor and default-deny egress do not: the pilot has both from the first real run, and section 7 takes precedence. Cilium stays in the growth path.)*
- GitOps via plain Helm and Make until Argo CD is justified.

**Growth path (add when a concrete need appears):** Talos multi-node cluster, Cilium (needed once real egress policy matters; use it in kind from day one), Argo CD, CloudNativePG, Keycloak, OpenBao, Tempo, Harbor, separate staging cluster.

Environments: `dev` (compose/kind), `staging`, `prod`, in an EU region.

---

## 15. Local development and inner loop

**Goal:** the whole platform and a complete agent run, from work item to promotion PR, runs on one machine (WSL2) with no cloud accounts and, by default, no model spend.

### 15.1 Test tiers
| Tier | Runs on | Purpose | Target |
|---|---|---|---|
| T0 | `go test` | Domain logic, CEL gates, definition validation, Temporal testsuite + replay tests | seconds |
| T1 | Docker Compose | Full stack, fast inner loop, most integration and E2E tests | `make dev-up` < 2 min cold, < 20 s warm |
| T2 | kind | Kubernetes-specific: pod sandboxes, RuntimeClass, NetworkPolicy, Helm, service sidecars | `make kind-up` < 6 min |
| T3 | Hetzner staging | gVisor on real nodes, scaling, real models under budget | per release |

Every feature must work at T1. T2 is required for Kubernetes-touching features. T3 covers the rest.

### 15.2 Compose stack (`dev/compose/`)
Profiles: **core** (Postgres+pgvector, Temporal + UI, Forgejo ×2 with the second standing in for GitHub, MinIO, api, orchestrator-worker, model-gateway, mcp-gateway, integrations, web); **obs** (OTel Collector + Grafana/Loki/Prometheus); **auth** (Dex or Keycloak realm; default is dev-auth) *(Note 2026-12-19, TASK-1.28: Dex with fixed users, see ADR-0019)*; **ci** (Forgejo Actions runner). Hot reload for Go (air/Tilt) and Vite HMR; services can also run on the host (`make dev-host`). Docker sandbox provider uses a **socket proxy limited to create/start/stop/remove**; never mount the socket into agents; egress proxy sidecar approximates the allowlist. Targets: `dev-up`, `dev-down`, `dev-reset`, `dev-seed`, `dev-logs`, `dev-e2e`, `doctor` (checks Docker, memory ≥ 8 GB core / 12 GB with obs, WSL2 settings).

### 15.3 Faking expensive and external parts
- **Model gateway modes:** `replay` (default in tests), `record`, `fake` (scripted), `live` (real keys from local `.env`, budget-capped, off by default).
- **`fake-agent` CLI** implements the executor protocol and applies scripted edits, so sandbox, git, gate and promotion paths run with no LLM. The real CLI adapter is tested against recorded streams, plus an opt-in live smoke test.
- **GitHub stand-in:** second Forgejo behind `GitProvider`; contract tests against real GitHub nightly.
- **Seed data:** sample org/project, two fixture repos (Go, Node) with seeded failing, flaky and conflicting cases, a repo whose tests need a service sidecar, sample definitions, an eval suite, and **seeded-defect diffs**.
- **Webhook replay tool;** no public tunnel needed.
- **Staging↔product divergence scenario** is a fixture (concurrent human commit on the "GitHub" Forgejo).

### 15.4 kind stack (`dev/kind/`)
1 control-plane + 2 workers (one tainted `sandbox`), local registry, **Cilium as CNI**, the same Helm charts as production with `values-kind.yaml`, Tilt for live reload, Argo CD optional (`make kind-gitops`). Sandbox pods use the production pod spec, RuntimeClass, limits, NetworkPolicies, **service sidecars**. gVisor on kind is optional and off by default (fragile on WSL2). Cluster tests: pod lifecycle and cleanup, egress allow/deny, token scoping, resource limits, node-drain mid-run (Temporal retry), snapshot/warm-pool behaviour with PVCs.

### 15.5 Parity
Provider interfaces with ≥ 2 implementations selected by config: `SandboxProvider` (docker | k8s), `GitProvider`, `Model` (replay | fake | anthropic | openai | google), `ObjectStore`, `Auth` (dev | OIDC), `Clock` (real | fake). One config schema; differences live in values files (`values-compose`, `values-kind`, `values-staging`, `values-prod`). `docs/dev-parity.md` lists what each tier does **not** prove (gVisor, Hetzner CSI/LB, GitHub rate limits). Security invariants are enforced locally too (no keys in sandboxes, run-scoped tokens, gateway-only access); leak-canary tests run at T1 and T2.

### 15.6 Inner-loop workflows
Change a service → hot reload → `make dev-e2e SCENARIO=bugfix` (fake model, 1–2 min). Change a definition → validate → apply locally → run on a fixture in replay mode → compare outcome metrics. Change prompts → run the eval suite locally in replay or capped live mode. Debug a run → `tada run replay <id>` from recorded activities. Pre-push `make verify` = T0 + T1 E2E subset; CI runs T0, T1 and T2; T3 on release. *(Note 2026-12-19, TASK-1.28: the owner reduced CI on 2026-12-18. It runs the secret scan and T0 on pull requests. T1 and T2 run locally, and on GitHub only when started by hand. See the [README](../docs/checks.md#ci).)*

### 15.7 Local-dev risks
WSL2 resource limits (document `.wslconfig`); Docker socket exposure (proxy); compose/Helm drift (run E2E at T1 and T2 in CI); replay complacency (scheduled live smoke and evals remain mandatory).

---

## 16. Roadmap

| Phase | Goal | Deliverables |
|---|---|---|
| **0. Foundations & decisions** (~2 wks) | Skeleton, local env, decisions | Monorepo, buf/sqlc/goose, CI; **compose core profile + kind with Cilium, Tilt, fixture repos, `doctor`, `dev-parity.md`**; threat model v1; study OpenHands and Optio; evaluate MCP gateways; **ADRs**: adopt/wrap/build, MCP gateway choice, provider terms and data handling, release/deploy scope, supported task types, auth choice, protected-paths policy |
| **0.5 Baseline** (2 wks, parallel with phase 1 start) | Counterfactual and task set | Pick pilot repo; run its real backlog through an off-the-shelf agent (Claude Code Action, OpenHands or Optio) with branch protection; record outcome metrics, cost per merged PR by task type, failure classes; extract the first eval task set; **set tada's success criteria relative to this baseline** |
| **1. Walking skeleton + first value** (~3 wks) | One real PR on the pilot repo, ~week 4–5 from start | Core schema incl. manifest and recorded activities; model-gateway (Anthropic, metering, budgets, replay/record/fake); Docker and k8s `SandboxProvider`; **`claude-code` CLI executor**; env-builder v1 (spec, snapshot, readiness assessment); AGENTS.md injection; hard-coded bugfix flow through Forgejo to a PR; first outcome metrics; **staging↔product reconciliation prototype with tree-hash check and the divergence scenario**; single-node deployment on Hetzner for the pilot; green at T1 and T2 |
| **2. Verification, definitions & intake** (~5 wks) | The differentiator | YAML schemas, `platform-config` sync with signing, `PipelineInterpreter` (agent/loop_until/gate/human_approval/await_input), Temporal design rules, CEL gates with evidence; **full §6 gate set** (test-integrity, frozen reproduction, baseline failures, changed-line coverage, mutation where feasible, acceptance traceability, cross-family reviewer, protected paths); risk tiers; **intake pipeline and clarification loop**; **MCP gateway with tool pinning and per-run allowlists**; typed artifacts; live steering console; `pr_followup`; UI v1; failure classification v1 |
| **3. Promotion & integrations** (~4 wks) | Real product flow | GitHub App (issues → work items, promotion PRs, check runs), sync controller, `promote` with authority rule, **merge queue**, warm pool, Codex and Gemini CLI adapters, OpenAI + Google in the gateway, rate-limit queueing and fallback, kill switches and circuit breakers, trigger model (schedules, webhooks) with `dependency-upgrade` pipeline |
| **4. Operator workbench & outcomes** (~4 wks) | Make improvement possible | Attention inbox, taxonomy dashboard, run→eval case, counterfactual re-run, playground, dry-run/step-through, definition diff with eval results, reject-reason codes, `human_edits` capture, reviewer view, seeded-defect calibration, WIP limits and audit sampling, outcome dashboard, unit-economics budgets, RBAC, audit views |
| **5. Experimentation & adaptation** (~4 wks) | Self-improvement, safely | Eval suites from real history, offline paired evaluation (repeats, pass^k, McNemar, regression lists), shadow mode, canary with guardrails, experiments tables, retrospective agent → PRs to `platform-config`, gated and scoped memory with review UI |
| **6. Hardening, scope growth** (ongoing) | Production-grade | Pen-test and sandbox-escape review, DR drills, move to growth-path infrastructure as needed (§14), multi-tenant isolation, optional native executor, `parallel`/`fan_out` and `sub_pipeline` if needed, visual verification for UI tasks, optional `release` and `incident` pipelines, multi-repo changes |

*(Note 2026-12-18, TASK-1.18: in phase 1, an `openhands` executor replaces the `claude-code` CLI executor, and the model-gateway supports Hetzner as well as Anthropic. Phase 1 starts with a trial run on Hetzner. See [ADR-0003](../docs/adr/0003-run-agents-with-the-openhands-agent-server.md).)*

*(Note 2026-12-19, TASK-8: the model-gateway supports Mistral as a third provider in phase 1. See [ADR-0004](../docs/adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md).)*

*(Note 2026-12-28: phases 3 to 6 are no longer the order of work. Parts of phases 3 and 4 were built early. What comes after the pilot, and what is left out, is in [beyond-the-pilot.md](../docs/research/beyond-the-pilot.md).)*

**MVP:** end of phase 3. **First real value:** phase 1 (about week 4–5). **Gate for continuing past phase 1:** the pilot shows at least baseline-level outcomes at comparable or lower human review time; otherwise reconsider build vs adopt.

**Success criteria (relative to baseline, adjust after baseline data):** by end of phase 4 on the pilot repo, versus the phase 0.5 baseline: merged-PR rate not lower, revert rate lower or equal and under 5%, human edits per merged PR lower, reviewer minutes per PR lower, cost per merged PR within the agreed per-type budget, seeded-defect catch rate (reviewers combined) above an agreed threshold, and ≥ 50% of low-tier PRs merged without human code edits.

*(Note 2026-12-19, TASK-6: the baseline is done, and the owner replaced these criteria with [success-criteria.md](../docs/research/success-criteria.md). Two decide: the review in tada stops patches that give wrong results although all tests pass, and at most 1 in 10 such patches reaches the owner. It also makes the gate after phase 1 concrete, and adds one after phase 2: tada must beat the same agent followed by a single review with a second model.)*

*(Note 2026-12-23: the owner dropped both gates, after phase 1 and after phase 2, and cancelled the ten pilot tasks (TASK-12.18). Wrong patches no longer decide about tada. Phase 2 ends with one general pipeline and a scoreboard: which model did which work, how much was accepted, and at what cost. See the note in [success-criteria.md](../docs/research/success-criteria.md) and TASK-21.)*

---

## 17. Verification of the platform
- **T0:** unit tests; CEL gates; definition validation; Temporal testsuite and **replay tests against recorded histories (mandatory)**; lethal-trifecta validator tests.
- **T1 integration/E2E** (fake model; deterministic): apply sample definitions → work item on fixture repo → assert branch, tests, frozen reproduction test, test-integrity gate blocks a test-weakening diff, reviewer findings stored, gate evaluated with evidence, approval signal resumes the run, steering message handled, `await_input` suspends and releases the sandbox, `pr_followup` fixes a seeded CI failure, merge queue handles a seeded conflict, staging↔product divergence scenario resolves with stale evidence invalidated, promotion tree-hash check rejects a mutated tree, promotion PR opens against the stand-in GitHub.
- **T2:** pod lifecycle, egress deny/allow, MCP-gateway allowlist and tool-pinning enforcement, service-sidecar repo passes, node drain mid-run, cache read-only enforcement.
- **Security tests:** prompt-injection fixtures (malicious issue text, poisoned AGENTS.md, malicious tool output, poisoned memory proposal), credential-leak canaries, egress-deny tests, MCP tool-description change blocked.
- **Evaluation system tests:** paired-evaluation statistics validated on synthetic outcomes; seeded-defect pipeline measures a deliberately weak reviewer correctly.
- **Clean-checkout test:** `make dev-up && make dev-e2e` succeeds from scratch in CI and periodically on a clean WSL2 machine.
- **T3 live smoke** with real models and a small budget; traces and cost per merged PR checked.
- **Regression policy:** any change to an agent or pipeline definition runs its eval suite in CI and blocks on regression (per-task, not only aggregate).

---

## 18. First concrete steps
1. `git init`; monorepo skeleton, `go.mod`, buf/sqlc/goose, Makefile; `docs/adr/` seeded with the phase 0 decision list; `docs/threat-model.md` draft; `plans/` retained.
2. Compose core profile (Postgres+pgvector, Temporal, two Forgejos, MinIO) with `make doctor/dev-up/dev-reset/dev-seed`; fixture repos in `dev/seed/`; then kind config with Cilium and Tilt.
3. Choose the pilot repo; start the phase 0.5 baseline immediately (it needs no tada code).
4. Clone and study OpenHands, Optio and the candidate MCP gateways; write the ADRs.
5. First migration (projects, repositories, work_items, definitions, runs, llm_calls, events, repo_environments, run_manifests, recorded_activities, outcome_metrics).
6. model-gateway (Anthropic + metering + replay/record/fake) → env-builder v1 → `claude-code` executor → hard-coded bugfix flow → reconciliation prototype.

## 19. Open questions
- Which repo is the pilot (languages, CI, test runtime, service dependencies)? *(Note 2026-12-18, TASK-1.27: market-radar, see [pilot-candidates.md](../docs/research/pilot-candidates.md#the-decision).)*
- Team size and on-call capacity (decides how much of the growth-path infrastructure is realistic)?
- Adopt or wrap OpenHands, or build the runtime (phase 0 ADR)? *(Note 2026-12-18, TASK-1.18: wrap the OpenHands agent server in a thin layer of our own, see [ADR-0003](../docs/adr/0003-run-agents-with-the-openhands-agent-server.md).)*
- Which provider agreements and credentials will be used, and what are the data-retention and residency requirements? *(Note 2026-12-18, TASK-1.21: answered in [ADR-0004](../docs/adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md), which lists the points that still need a provider or a lawyer.)*
- Local machine budget: is 8 GB (core) / 12 GB (with obs and kind) available to Docker under WSL2?
- Tilt vs Skaffold vs Make for the kind loop (short phase 0 spike). *(Note 2026-12-18, TASK-1.11: Tilt, see [ADR-0013](../docs/adr/0013-four-test-tiers-with-the-inner-loop-on-one-machine.md).)*
- Is tada responsible for release/deploy at any point (default: no)?
