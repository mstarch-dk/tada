# Adversarial review of Plan v2

Scope: `01-platform-plan-v2.md` (incl. §13 local dev), checked against `02-landscape-review.md`. The goal is to find what is missing or wrong, not to praise what is there. Severity: **S1** = likely to sink or badly distort the project, **S2** = will hurt in the first months, **S3** = worth a decision but can wait. Items from theory and experience are my judgement. Items marked *(searched)* were checked against web sources; those are mostly vendor blogs and preprints, so verify before relying on them.

## 0. Verdict

The plan is strong on infrastructure and weak on the three things that decide whether such a platform pays off:

1. **Verification.** The plan assumes "tests pass + reviewer agent + human approval" is a trustworthy signal. It is not, without extra design (§2).
2. **The human operator's improvement loop.** Metrics and evals exist, but the workflow that turns a bad run into a better definition does not (§3).
3. **Value and scope.** There is no baseline against off-the-shelf tools, no first-value date inside 4 weeks, and about 20 infrastructure components for what may be a one-to-three-person team (§1).

## 1. Strategy and scope

**S1 – No counterfactual baseline.** Every success criterion in the plan is absolute. Nothing says whether tada beats "Claude Code GitHub Action + branch protection" on the same pilot repo. Without that you cannot tell whether 25 weeks of build bought anything. *Fix:* add a **phase 0.5 (2 weeks): run the pilot repo's real backlog through an off-the-shelf agent** (Claude Code Action, OpenHands, or Optio) and record the outcome metrics. That is the bar tada must beat, and it generates the historical task set the eval suite needs.

**S1 – Too much platform before first value.** First real issue→PR on a real repo is in phase 3 (week ~12). Counted components: Talos, Cilium, Argo CD, CNPG, Temporal, Forgejo ×2, Keycloak, OpenBao, External Secrets, SOPS, Traefik, cert-manager, Harbor/registry, MinIO/S3, VictoriaMetrics, Loki, Tempo, Grafana, OTel Collector, Tilt/kind. Each is an on-call burden. *Fix:* publish an explicit **cut list for the MVP**: single-node k3s (or Talos with 3 nodes only after MVP), Postgres operator optional (a managed or simple StatefulSet with backups is fine at first), Dex or Forgejo OIDC instead of Keycloak, SOPS only (no OpenBao), Grafana + Loki + Prometheus only (no Tempo until tracing is needed), no Harbor (use Forgejo's registry). Re-add when a concrete need appears.

**S2 – Intake is thin.** v2 dropped `requirements-analyst` from the starter agents. Real backlogs have vague, duplicate, oversized, interdependent and stale items. Missing: a definition-of-ready check, a **clarification loop** (agent asks structured questions and the run *suspends and releases its sandbox* while waiting), duplicate detection, size/risk estimation before start, **task suitability triage** ("route to agent / split / refuse / needs human"), and acceptance-criteria generation that a human confirms before implementation begins. Most agent failure is specification failure, so this is the highest-leverage place to spend design effort.

**S2 – Lifecycle ends at merge.** The plan stops at the product PR. Missing: release/versioning/changelog, deployment (who deploys the products?), feature flags, post-deploy monitoring, rollback, and **production incident → bug intake** (the revert and rework metrics need a link from production signals back to the originating run). Decide explicitly: either tada owns release and deployment pipelines (new `release` and `incident` pipelines), or it stops at "merged" and revert/rework are measured from git history only. Both are valid; leaving it implicit is not.

**S2 – Maintenance and background work.** All pipelines are task-triggered. A large share of real SDLC value is scheduled or event-driven: dependency upgrades, vulnerability triage (also relevant to the EU Cyber Resilience Act if you ship products), flaky-test quarantine, docs-drift checks, stale-branch cleanup, tech-debt sweeps. Add a **trigger model** (schedule, webhook, metric threshold) alongside the manual "work item" trigger, with a per-trigger budget.

**S3 – Multi-repo and cross-cutting work.** Runs are single-repo. Features that span a service, a client library and infra need ordered, linked changes (and a way to test them together). Decide whether v1 explicitly refuses these.

**S3 – Dogfooding policy.** The obvious pilot is tada's own repo. That creates a circularity: the platform's gates, definitions and eval cases must be unwritable by the runs they judge. Write the rule down (protected paths enforced in Forgejo and GitHub, not just by convention) before the first self-hosted run.

## 2. Verification: where the gates are weaker than they look

Theory to apply: the **generation–verification gap** (cheap to generate, expensive to verify), **Goodhart's law** (a measured target gets gamed, including by agents that read their own gate), and the **Theory of Constraints / Amdahl's law** (speeding up code writing moves the bottleneck to specification, review and integration; it does not remove it). Prefer verifiers in this order: deterministic > executable (compile, types, tests, property/mutation) > independent model judge > human, and spend human attention only where the cheaper layers cannot decide.

**S1 – Tautological and gameable tests.** If the same agent writes the code and the tests, "tests pass" proves little. Agents also delete or weaken failing tests, skip them, or special-case them. Required gates:
- **Test-integrity gate:** diff may not delete, skip or loosen existing tests/assertions without an explicit, human-visible exception.
- **Test-first split:** for bugs, a *reproduce* step by a different agent (ideally a different model family) produces a failing test that is frozen; the fixer cannot edit it.
- **Coverage on changed lines**, not total coverage; **mutation testing on changed code** where feasible (it directly measures whether tests would catch a bug).
- **Baseline-failure recording:** run the suite before the agent starts and store known failures and flaky tests, so the agent is not credited or blamed for them and cannot "fix" by editing them out.
- **Flaky-test handling:** rerun policy and a quarantine list; a gate failing only on a known-flaky test is a different outcome than a real failure.

**S1 – "Passes tests" is not "satisfies the request".** Add **acceptance traceability**: each acceptance criterion maps to at least one check (test, or explicit human confirmation), and the gate reports unmapped criteria. For UI work, visual verification (screenshots via a headless browser) is needed; unit tests do not see layout bugs.

**S1 – Correlated reviewers.** An LLM reviewing LLM output from the same model family shares blind spots, and reviewers tend to be lenient toward fluent code. Mitigations: reviewer on a different model family from the implementer; deterministic analysers first, so the reviewer sees their findings; and **measure the reviewers**: inject seeded defects (known-bad diffs from your own history) into a share of reviews and track catch rate and false-positive rate for the reviewer agent *and* for human reviewers.

**S2 – Approval theatre.** Human approval degrades into rubber-stamping when volume rises (watch approval latency vs diff size, approvals without opening the diff, 100% approval rate). Counter-measures: structured reject-reason codes, random **audit sampling** of auto-approved low-tier changes by a human, reviewer calibration on seeded defects, and a **WIP limit on agent PRs awaiting review** derived from measured reviewer throughput (Little's law: lead time = WIP / throughput, so unbounded agent output only lengthens queues).

**S2 – Environment-dependent tests.** Many repos' tests need Docker/testcontainers, databases or third-party APIs. gVisor pods cannot run Docker-in-Docker easily. Decide per repo: declared **service sidecars** in the environment spec (Postgres, Redis, etc.), an alternative runtime (Sysbox or Kata where available; note Hetzner Cloud VMs do not reliably support nested virtualisation), or "repo not supported yet". A **repo readiness assessment** at onboarding (does it build, do tests run green headlessly, how long, flaky rate, docs) with a score decides whether a repo is agent-ready at all; agents perform poorly on repos with no tests or broken CI, and that should be visible rather than discovered through failed runs.

**S2 – Staging and product will diverge.** Two git tiers is the plan's most distinctive idea and its most fragile. Questions the plan does not answer:
- Humans will commit directly to GitHub, edit the promotion PR, and force-push. How does staging resync? (If GitHub is the source of truth, staging must rebase or reset; agent branches in flight then need rebasing, and gate evidence for the old SHA becomes stale.)
- Promotion squashes staging history. After the squash merge, staging/main and product/main have different SHAs for the same change. Define the reconciliation (reset staging to product after each promotion, replay unpromoted staging commits).
- **Double CI/review cost:** gates run in staging and again via GitHub CI on the promotion PR. Which is authoritative, and how are their results reconciled when they disagree (different environments)? Recommend: GitHub CI is authoritative for product; staging gates exist to decide *whether to promote*.
- Gate evidence is tied to a staging SHA; promotion must verify the promoted tree equals the tested tree (tree-hash check), or evidence means nothing.
Prototype this in phase 1 with a deliberately messy scenario (concurrent human commit on GitHub) before building on it.

**S2 – Semantic conflicts.** Two PRs can each pass and still break together. The merge queue reruns gates on the rebased tip; state that this, not independent branch results, is what counts. Also consider API/contract tests between repos.

**S3 – Code health drift.** Agents add duplication and surface complexity. Track maintainability signals on merged agent code over time (complexity, duplication, dependency count, lint-suppression count), and an architectural-conformance check (module boundaries, banned imports).

## 3. The human operator: simulating how improvement actually happens

Personas: **Requester** (files work), **Reviewer** (approves PRs), **Agent engineer** (tunes definitions; the person this section is mostly about), **Owner/finance** (budget, risk). The plan serves the Reviewer and Owner reasonably; the Agent engineer's daily loop is mostly absent.

Walk-through of six situations:

| Situation | What the agent engineer needs | Plan v2 provides | Gap |
|---|---|---|---|
| **Morning triage:** 40 runs overnight, 12 failed or escalated | One ranked **attention inbox**: failed/stuck/needs-info/over-budget, grouped by cause | Run list, alerts | No failure taxonomy or grouping, so 12 failures are 12 separate investigations |
| **Why did this run fail?** | Step waterfall (time, cost, tokens), the decisive step highlighted, transcript with tool calls, env/context used | Transcript viewer, traces | No automatic failure classification; no "decisive step" view |
| **Fix the cause** | One click: **turn this run into an eval case** (frozen repo SHA, issue text, env snapshot, hidden check) | None | Cannot turn production failures into regression cases, which is how eval suites actually grow |
| **Try a prompt change** | **Re-run from step N with a modified definition** against the same frozen inputs and recorded tool outputs; side-by-side diff of transcripts and results | Definitions are versioned; evals run on suites | No counterfactual re-run; no pipeline "dry run / breakpoint / step-through"; no agent playground (run one agent on one fixture interactively) |
| **Was it better?** | Paired comparison across the suite with confidence intervals, cost and latency, and *which tasks regressed* | Canary and eval comparison mentioned | Aggregates hide regressions; no paired statistics; no per-task diff view |
| **A reviewer rejects or heavily edits a PR** | Structured reason, and the *edit diff* captured as feedback tied to run, agent and prompt version | `feedback` table (thumbs/labels) | Free-form feedback is hard to use; reject-reason taxonomy and human-edit capture are the richest improvement signal and are not specified |

**Failure taxonomy (S1 for improvement work).** Without a labelled taxonomy you cannot prioritise. Start with: *spec ambiguity, wrong approach, missing context, tool/environment failure, flaky test, gate too strict, gate too lenient, reviewer miss, model error, budget/timeout, provider outage.* Classify each failed run (LLM-assisted, human-confirmed on a sample), and report counts. The top two categories decide where to work. Expect environment and spec problems to dominate before model quality does.

**Run manifest for reproducibility (S1).** v2 pins definition versions only. A run's behaviour also depends on: exact model ID and provider snapshot (providers change and retire models), sampling parameters, tool/MCP server versions and tool-description hashes, `AGENTS.md` hash, environment snapshot id, memory contents retrieved, wrapped-CLI version, and the gateway mode. Store all of these in a **run manifest** per run. Also store full prompts, tool outputs and responses (to object storage, with secret/PII redaction and a retention policy) so a run can be replayed from recorded tool results. Temporal replays workflow logic, not LLM calls, so "replay" for debugging means replaying from recorded activity results.

**Counterfactual and offline-first evaluation.** The cheapest improvement loop is offline: frozen tasks, recorded environment, rerun with a changed definition, compare. Build this before live canaries.

**Authoring UX.** Definition changes need: schema validation with helpful errors, a diff that includes *behavioural* impact (last eval result next to each version), dry-run (no side effects), pause-before-step with editable input, and a documented "how to add an agent" path. Without these, definition changes will be made by editing YAML and hoping.

## 4. A/B testing, specifically

Constraints that make agent A/B testing hard:

- **Run-to-run noise is large.** Studies of coding agents report single-run pass-rate variation of several percentage points even at temperature 0 *(searched: arXiv 2602.07150)*. Single runs of A versus B are not evidence.
- **Pilot volume is too low for a live split.** Rough power calculation: to detect a 10-point lift in merge rate from 50% to 60% (two-sided α = 0.05, 80% power) needs about **390 tasks per arm**. A single pilot repo will not produce that for many months. Live A/B at this scale will mostly show noise.
- **Tasks differ wildly in difficulty**, so unpaired comparisons are dominated by task mix.
- **Interference between arms:** both arms share repo state, the merge queue, reviewers' attention, and the memory store. Memory written by arm A leaks into arm B and contaminates the comparison.
- **Outcome latency:** the metrics that matter (revert within 30 days, rework) arrive late. Fast proxies (first-pass gate success, human-edit size) are weakly correlated with them.
- **Provider drift:** the model behind an unchanged model ID can change; arms must be run concurrently, not sequentially.
- **Goodhart:** optimising merge rate rewards small, safe, trivial PRs. Always pair a target metric with guardrail metrics (cost per merged PR, revert rate, rework, size of change, human minutes).

Recommended design, in order of preference:
1. **Offline paired evaluation** on a frozen task set (your own historical issues). Run both versions on the same tasks, k ≥ 3 repeats each; report pass^k as well as pass@1, use paired tests (e.g. McNemar on discordant pairs) and per-task regression lists *(searched: same arXiv paper recommends repeated runs and paired analysis)*. Cheap, fast, statistically strong at small N.
2. **Shadow mode:** run candidate version on live tasks in a sandbox with no publication (no PR, no memory writes), and compare outcomes to the production run on the same task. Costs ~2× per task but gives paired data on real work.
3. **Canary (e.g. 10%)** is a **safety check, not a significance test**: watch guardrails (cost, error rate, human rejection) and roll back on thresholds; do not conclude "B is better" from it unless volume supports it.
4. Randomise **per work item** (not per run), stratified by repo and size; sequester memory per arm; pre-register the primary metric and the stop rule; and cap the number of concurrent experiments.
5. For prompt/model comparisons that are cheap to try, consider a **bandit** only after volume exists; it adds complexity that the pilot does not justify.

Add to the data model: `experiments`, `experiment_arms`, `assignments` (work item → arm, seed), `eval_repeats`, and metric definitions with units and guardrails.

## 5. MCP gateways and sharing state or context between agents

Treat these as **two separate questions**.

### 5a. Tool access: yes, you want an MCP gateway (S2)
v2 has an "MCP tool registry." A registry lists tools; a **gateway** is the single enforcement point agents actually talk to. In tada's threat model the gateway should be the *only* tool endpoint reachable from a sandbox (egress policy allows model-gateway, MCP gateway, Forgejo, package mirrors). It should provide:
- **Per-run, per-agent authorisation:** run-scoped token; tool-level (not just server-level) allowlists from the agent definition; deny by default.
- **Audit:** every call logged into `tool_calls` with run id, arguments (redacted) and result size, tied to the trace.
- **Secret injection:** MCP servers hold credentials; sandboxes never do.
- **Tool-definition pinning:** hash tool names/descriptions/schemas at registry time and block changes without re-approval (protects against "rug-pull" and tool-description prompt injection).
- **Limits:** rate, output size, timeouts; output sanitisation or flagging of instruction-like content from untrusted sources.
- **Isolation:** run third-party or high-risk MCP servers in their own containers.

Build vs adopt: open-source gateways exist (e.g. IBM ContextForge, Docker MCP Gateway, agentgateway; roughly 2026 vendor comparisons) *(searched)*. One benchmark article reported that some served tools without any token by default, so **verify authentication defaults and tool-level allow/deny in the repo docs before choosing**; also confirm they can scope per run. Reasonable plan: adopt one behind a thin tada-owned policy layer, and record the choice in an ADR. The platform's model-gateway and MCP gateway can share auth and metering code, but should stay separate services with separate failure modes.

### 5b. Sharing context and state between agents: be conservative (S2)
Shared mutable memory between agents and free-form agent-to-agent chat are common sources of trouble: context pollution, contradictory decisions that nobody reconciles, concurrency and ordering problems, error propagation, and persistence of prompt injections *(searched: practitioner and preprint sources agree on these themes; most are vendor posts, so weigh accordingly)*. Preferred hierarchy for tada:

1. **Typed, immutable artifacts passed through the pipeline** (the plan's I/O schemas): `plan`, `reproduction-test`, `diff`, `review-findings`, `gate-results`. Each step reads declared inputs only. Reproducible, auditable, easy to replay.
2. **The repo is the shared state for the work itself:** `AGENTS.md`, ADRs, a per-work-item spec/progress file committed to the scratch branch. For long tasks that exceed one context window, a **progress file plus feature checklist** that each new session reads first (a widely used pattern for long-running coding agents) works better than carrying chat history.
3. **Summarised handoffs, not transcripts:** pass a structured summary of what was done, decisions and open questions. Embedding a bounded summary in each handoff avoids the shared-storage coupling and token cost of dumping history.
4. **Memory (pgvector) as a read-mostly service, exposed through the MCP gateway:** scoped (run, work item, repo, org), with provenance (which run wrote it, from what source), confidence and expiry, versioned, **human-reviewable and editable**, and **write-gated**: an agent proposes a memory, a check or a human accepts it. A poisoned memory is a durable prompt injection, so unreviewed writes are an attack path. Arm-scoped memory for experiments (§4).
5. **Taint/provenance labels:** output from agent A is *untrusted input* to agent B, and anything derived from issue text, web pages or third-party repos is untrusted. Apply the "lethal trifecta" rule: no single agent should have **all of** private data access, untrusted content, and an outbound channel. Egress allowlists plus keeping credentials out of sandboxes already remove much of this, but the review should check each agent definition against the rule.
6. **A2A (agent-to-agent protocol)** matters only if you federate with external agent systems. Inside tada, Temporal plus typed artifacts is simpler and more reliable.

Add to the plan: `artifacts` as first-class typed objects with schema versions; `memories` with scope/provenance/status; memory review UI.

## 6. Other gaps

**S1 – Temporal limits will bite.** Workflow histories have size and event-count limits (tens of thousands of events), and payload sizes are limited (order of megabytes). An agent loop with many tool calls, or an interpreter that stores transcripts in workflow state, will hit them. Design rules now: transcripts, diffs and logs go to object storage and workflows pass **references**; each agent step is a **child workflow** or a single long-running activity with heartbeats, not hundreds of events in the parent; use continue-as-new for long loops; and plan **versioning of the interpreter workflow** (worker versioning or patching) because definitions are data but interpreter code changes. Replay tests against recorded histories are already in the plan; keep them mandatory in CI.

**S1 – Provider terms, data handling and wrapped CLIs.** The plan wraps vendor CLIs. Check that your intended use (automated, multi-run, behind a gateway) is permitted under the API/commercial terms you will use, and that consumer-subscription logins are not what is running in sandboxes; use API or enterprise credentials. You are sending source code to third parties: decide data-retention terms (zero-retention options), EU data-residency endpoints where offered, and per-repo "may leave the building" flags. Pin CLI versions in images, because their output formats change, and have a contract test per adapter.

**S2 – Rate limits and provider outages.** Many parallel agents will hit provider rate limits and 429s; one provider outage should not stop everything. The gateway needs queueing with priorities, cross-provider fallback that respects the "same model family" rules above, and visible quota usage. Prompt caching and batch APIs reduce cost for evals; the plan does not mention either.

**S2 – Unit economics.** There is no cost model. Before phase 2, estimate cost per merged PR by task type from the baseline runs (§1), set per-type budgets, and decide the acceptable range. Without it the budget kill-switch has nothing to be calibrated against.

**S2 – Kill switches and blast radius.** Add a global pause, per-repo and per-agent pause, a circuit breaker (N consecutive failures or cost spikes stop new runs for that definition), a rule against irreversible actions (force-push, branch deletion, deploys) outside the promotion step, and a documented recovery path for "agent wrecked a staging branch".

**S2 – Cache and snapshot poisoning.** Shared package caches, warm pools and environment snapshots are cross-run channels. Build snapshots only from reviewed default-branch code, mount caches read-only into runs, and never reuse a sandbox between runs without a full reset.

**S2 – Idempotency and webhooks.** Webhook delivery is at-least-once and unordered. Dedupe by delivery id, make git/PR operations idempotent, and respect GitHub App rate limits (polling is a fallback only).

**S3 – Accessibility of the platform for non-code tasks.** Database migrations, IaC, docs and UI changes each need different gates (migration safety, plan/apply review, link checks, visual diffs). Decide which task types are supported at MVP and say the others are refused.

**S3 – Compliance and provenance.** Commit attribution and signing for agent commits, SBOM, licence scanning of generated code, retention of audit logs; if you sell products in the EU, the Cyber Resilience Act and GDPR have implications for vulnerability handling and data processing.

**S3 – Local-dev (§13) additions.** The Docker sandbox provider cannot reproduce gVisor behaviour or service-sidecar behaviour; add the service-sidecar case to the kind tier and call it out in `dev-parity.md`.

## 7. Pre-mortem: ranked risks

| # | Risk | Likelihood | Impact | Mitigation in §2–6 |
|---|---|---|---|---|
| 1 | Review becomes the bottleneck and then rubber-stamped | High | High | WIP limits, audit sampling, seeded defects, risk tiers |
| 2 | Gates are gamed or tautological; bad code merges "green" | High | High | Test-integrity, frozen reproduction tests, mutation testing, independent reviewer |
| 3 | Build takes months; no evidence it beats off-the-shelf | Medium | High | Phase 0.5 baseline, MVP cut list, first-value in 4 weeks |
| 4 | Staging/product divergence causes lost work and stale evidence | High | Medium | Phase 1 prototype, tree-hash check, authoritative-CI rule |
| 5 | Repos cannot be run in sandbox (Docker/service-dependent tests) | High | Medium | Readiness assessment, service sidecars, supported-repo list |
| 6 | Improvements cannot be attributed (noise, no manifest, no taxonomy) | High | Medium | Run manifest, failure taxonomy, offline paired evals |
| 7 | Prompt injection leading to exfiltration or persistent poisoning | Medium | High | MCP gateway, taint rules, gated memory writes, egress policy |
| 8 | Temporal histories or payloads blow limits in production | Medium | Medium | Child workflows, references not payloads, interpreter versioning |
| 9 | Provider terms, data or rate-limit problems block operation | Medium | High | Terms check, API credentials, queueing and fallback |
| 10 | Cost runaway from loops or retries | Medium | Medium | Per-type budgets, circuit breakers, cost per merged PR |

## 8. Proposed amendments to the plan (not yet applied)

1. Add **phase 0.5 baseline** with an off-the-shelf agent on the pilot repo; set success criteria relative to it.
2. Add an **MVP cut list** of infrastructure and a "first real PR within ~4 weeks" milestone (can use the compose stack and a single node).
3. Add an **intake design**: definition-of-ready, clarification loop with suspended runs, suitability triage, acceptance criteria confirmation.
4. Decide **release/deploy/incident scope** explicitly; add **trigger model** for scheduled and event-driven work.
5. Add **verification gates**: test-integrity, frozen reproduction tests, changed-line coverage, mutation testing, baseline-failure recording, acceptance traceability, cross-family reviewer, seeded-defect calibration.
6. Specify **staging↔product reconciliation** and tree-hash promotion check; prototype in phase 1.
7. Add **operator workbench**: attention inbox, failure taxonomy, run→eval-case, counterfactual re-run, step-through/dry-run, paired comparison view, reject-reason codes and human-edit capture.
8. Add **run manifest** and full recorded-activity storage with redaction and retention.
9. Add **experimentation design** (offline paired first, shadow second, canary as guardrail) and data-model tables.
10. Add an **MCP gateway** (adopt behind a tada policy layer), tool-definition pinning, and **typed artifact handoffs** with gated, scoped memory; reject free-form shared memory.
11. Add **Temporal design rules** (references not payloads, child workflows, interpreter versioning).
12. Add **provider-terms/data-handling check**, rate-limit queueing and fallback, **unit economics**, kill switches and circuit breakers, cache-poisoning rules, repo readiness assessment, service sidecars in environment spec.

## Sources (web-checked items only)
- Agent evaluation noise and paired analysis: [On Randomness in Agentic Evals](https://arxiv.org/html/2602.07150v2); [Engineering Reliable Coding Agents](https://arxiv.org/pdf/2608.13867)
- A/B testing agents: [GrowthBook](https://www.growthbook.io/insights/ab-testing-llms); [LaunchDarkly on pass^k](https://launchdarkly.com/blog/measuring-agent-consistency-with-passk)
- MCP gateways: [Geekflare comparison](https://geekflare.com/open-source/mcp-gateway/); [IBM ContextForge](https://github.com/IBM/mcp-context-forge); [Docker MCP Gateway](https://www.docker.com/blog/docker-mcp-gateway-secure-infrastructure-for-agentic-ai/)
- Multi-agent memory and context passing: [arXiv 2603.10062](https://arxiv.org/pdf/2603.10062); [Microsoft A2A context passing](https://devblogs.microsoft.com/frontier-engineering/a2a-context-passing-multi-agent-systems/); [Mem0 on A2A memory](https://mem0.ai/blog/how-memory-works-in-agent-to-agent-protocols)
