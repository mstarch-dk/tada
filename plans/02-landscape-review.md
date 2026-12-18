# Landscape review: how "vanilla" is tada?

Research date: 2026-12-17. Sources are web searches, mostly secondary (blogs, aggregators, press). Funding, ARR and star figures are self-reported or estimated and often conflict, so treat them as order-of-magnitude. Items I couldn't confirm are marked *unverified*. Details of the plan are in `01-platform-plan.md`.

## 1. Short answer

**Individual building blocks of tada are commodity. The combination is not, though the combination has a close open-source neighbour.**

- The space is crowded and well funded, so "agents that turn issues into PRs in sandboxes" is not a differentiator.
- Commodity in the outline: sandboxed execution, issue→PR flow, wrapped agent CLIs, multi-model support, Temporal for durability, and OTel tracing.
- Less common in the outline: a self-hosted two-tier git model (Forgejo staging → GitHub product) with typed gates and promotion evidence; declarative versioned agent/pipeline definitions with CEL policy gates; and an eval-gated, canary-rolled self-improvement loop.
- Almost nobody ships the gates-plus-self-improvement half as a product. Most products optimise "produce a PR". That is where tada would be different, and also where the risk is.

## 2. The landscape

| Tier | Products | Adoption signals (date, source quality) | Self-host? |
|---|---|---|---|
| Frontier-lab agents | Claude Code, OpenAI Codex (cloud), Google Jules (GA at I/O, 19 May 2026) | Claude Code run-rate >$2.5B by Feb 2026 (Bloomberg-reported); a later $8B figure is *unverified*. Codex and Jules usage numbers not found | No (CLIs/SDKs embeddable) |
| Platform-bundled | GitHub Copilot coding agent + **Agent HQ** (runs Claude, Codex, Google, Cognition agents inside GitHub, rolled out Feb 2026 to Pro+/Enterprise); GitLab Duo Agent Platform; Amazon Kiro / Q; Atlassian Rovo Dev | GitHub reports ~180M developers overall; no coding-agent-specific figure found. GitLab, Kiro, Rovo: *not researched in depth* | GitLab self-managed possible; others no |
| Venture-backed autonomous engineers | **Devin / Cognition**, **Factory (Droids)**, **Cursor** (background/cloud agents) | Cognition: >$1B ARR claimed Sep 2026, valuation reports range $26B (May) to $48B (Sep). Factory: $200M at $5B (Sep 2026), $1.5B in Apr 2026. Cursor: ~$2B ARR by Mar 2026 (secondary); said >30% of its merged PRs come from cloud agents | Mostly no |
| Open source platforms | **OpenHands** (MIT core; ~76–85k stars, 2026, conflicting sources; $18.8M Series A Nov 2025; Cloud + source-available enterprise edition, "Agent Control Plane" announced May 2026); **Optio** (MIT; K8s-native, issues→PR with PR-watch loop, Claude/Codex/Copilot/Gemini; ~1k stars, undated); SWE-agent / mini-swe-agent (research scaffold, most recommend mini) | OpenHands is the clear open-source leader | Yes |
| Parallel-agent orchestrators (developer desktop) | Conductor, Gas Town, Agent Orchestrator, Vibe Kanban, Code Conductor, Orca (~39k stars, one source) | Fast-moving, mostly solo-developer tools using git worktrees | Local |
| Generic K8s agent runtimes | kagent, KAOS, Agent Barn, others | Not coding-specific | Yes |
| In-house builds (strongest evidence of what works) | **Stripe Minions** (>1,300 PRs/week, secondary reports), **Ramp Inspect** (~30–57% of merged PRs depending on source/date) | Public engineering posts | n/a |
| Infra underneath | Temporal (reported behind Codex web and Replit Agent; $5B valuation Feb 2026, vendor-sourced) | | Yes |

**Count:** at least 25 comparable products or projects exist, of which roughly 6–8 are serious, funded, general-purpose "issue → PR" platforms, and 2–3 are open-source and self-hostable at tada's scope (OpenHands, Optio, partly kagent-style runtimes). Adoption is highest for lab and platform-bundled agents. The venture-backed ones are growing very fast but are closed.

## 3. How tada compares

| tada design choice | Market position |
|---|---|
| Sandboxed ephemeral pods (gVisor), no keys in sandbox | Table stakes. OpenHands, Stripe, Ramp all do it |
| Pluggable executors (native loop + wrapped CLIs) | Converging pattern. Optio, Agent HQ, Ramp (OpenCode), Stripe (goose fork) all wrap an existing harness. **A native loop is the weakest bet** since mini-swe-agent shows a minimal scaffold matches heavy ones and the labs' CLIs improve monthly |
| Temporal | Validated by Codex/Replit reports. Differentiates from simple queue-based competitors |
| Model gateway with budgets | Common in enterprise products, rare in open source |
| YAML pipelines (loop_until, parallel, gates, approvals) | Rare in products (most are single-agent-per-task). Closest are workflow tools (Factory, GitLab flows). **Risk: a general workflow DSL is a big surface to build and maintain** |
| Forgejo staging → GitHub promotion | **Genuinely unusual.** Others use branches or PRs on one host. Strong for isolation and cost, but adds sync complexity |
| CEL gates + evidence records | Unusual as a first-class feature; most products rely on the repo's CI plus human review |
| Eval suites, canary definitions, retrospective agent | Rare. Factory markets "self-improving"; no open-source platform does it well |

## 4. Important details the outline is missing or underweights

1. **Environment setup is the main determinant of success, not the model.** Stripe and Ramp both credit pre-warmed full dev environments. Ramp snapshots every repo every 30 minutes (deps installed) so agents start ready. Stripe pre-warms a devbox pool (~10 s start). tada has sandbox base images but no per-repo environment definition, snapshotting or warm pools. **Add:** per-repo environment spec (devcontainer or Nix), scheduled snapshots and warm pool.
2. **Closing the loop on PR feedback.** Optio polls the PR every 30 s and acts on CI failures and review comments until merge. tada's plan stops at "open promotion PR". **Add:** a PR-babysitter step covering review comments, CI failures and merge conflicts, with a retry cap.
3. **Interactive/steering access.** Ramp and Devin-style products let humans chat with a running agent, take over the session, or pause and redirect. tada only has approval gates. **Add:** a mid-run message/pause/takeover channel (Temporal signals) and a live session view.
4. **Agent context conventions.** `AGENTS.md`/CLAUDE.md and repo-specific rules are now the standard way to teach agents about a repo. Tool surface also matters: Stripe exposes ~500 internal tools through one MCP server (secondary report). **Add:** read `AGENTS.md`, plus a central MCP tool registry with per-agent allowlists.
5. **Bounded blast radius replaces confirmation prompts.** Stripe's agents run without confirmation prompts *because* the devbox is quarantined. Build the permission model around the sandbox boundary and egress, not per-action approvals.
6. **Benchmark hygiene.** SWE-bench Verified is saturated (>70% pass) and Pro/V2 exist as harder replacements. Public benchmarks are poor evidence for tada's own agents. Eval suites should be **built from the user's own repos and historical issues**, with hidden tests and held-out cases, to resist the agent overfitting and gaming its own gates.
7. **Reviewer problem.** Codex-style parallelism moves the bottleneck to human review. Stripe still requires human review. Plan for review load: PR size limits, risk-tiered review, auto-merge only for low-risk classes, and a metric for reviewer time per PR.
8. **Security of the platform itself.** OpenHands had a command-injection CVE in 2026 (secondary source). A platform that holds provider keys and GitHub credentials is a high-value target. Add threat modelling, signed definitions, and treatment of issue text as untrusted input (prompt injection) earlier than phase 6.
9. **Feedback and outcome metrics.** The best signal is merged-PR rate, revert rate, time-to-merge and human edits to agent PRs (Ramp tracks the share of merged PRs from the agent). Add these as first-class metrics, not just cost and gate pass rates.
10. **Multi-tenancy and concurrency.** Many parallel agents on one repo need scheduling, merge-queue and conflict handling (the worktree orchestrators exist for this reason). tada has no merge queue or conflict strategy.

## 5. Recommendations for the plan

1. **Decide build vs adopt for the runtime layer.** OpenHands (MIT) already provides sandboxes, an agent loop and a K8s deployment. Optio is a small, close cousin. Evaluate whether tada should wrap OpenHands as one executor rather than rebuild; at minimum read both codebases before phase 1.
2. **Drop or defer the native executor.** Make wrapped CLIs (Claude Code first) the default executor, and keep the native loop as a later option behind the same interface.
3. **Narrow the differentiator and build it first.** Gates with evidence, the staging→product promotion model, and eval-driven improvement are where tada differs. Get a thin version of those working end to end before investing in a general-purpose pipeline DSL.
4. **Start the pipeline DSL small:** sequence, loop_until, gate and approval only. Add parallel and sub-pipelines when real pipelines need them.
5. **Add to the roadmap:** environment snapshots/warm pools (phase 1–2), PR-babysitter step (phase 2–3), live steering (phase 2), `AGENTS.md` support and MCP registry (phase 2), merge queue (phase 3), outcome metrics (phase 4), security review (phase 1 threat model, not phase 6).
6. **Define success by outcome:** merged-PR rate and review time on a real repo, not feature count.

## 6. Caveats

- Run-rate and valuation numbers come from aggregators and press with inconsistent figures. I did not open primary sources for most of them.
- Not researched in depth: GitLab Duo Agent Platform, Amazon Kiro, Atlassian Rovo Dev, Sweep, Augment, Cosine, Codex cloud usage. Star counts for SWE-agent, Vibe Kanban and Gas Town were not found.
- A fuller pass would read primary posts (Stripe Minions parts 1–2, Ramp's Inspect write-up, OpenHands docs, Optio README) and check live GitHub star counts.

## Sources

- OpenHands: [Series A announcement](https://openhands.dev/blog/weve-just-raised-18-8m-to-build-the-open-standard-for-autonomous-software-development), [Pulse 2.0](https://pulse2.com/openhands-18-8-million-series-a-to-bring-open-source-cloud-coding-agents-to-enterprises), [AI Engineer listing](https://ai.engineer/orgs/allhands)
- Optio: [README](https://raw.githubusercontent.com/jonwiggins/optio/refs/heads/main/README.md), [review](https://rywalker.com/research/optio)
- Cognition: [eWeek](https://www.eweek.com/news/cognition-devin-ai-coding-agent-funding/), [Unite.AI](https://www.unite.ai/cognition-says-annualized-revenue-run-rate-has-passed-1b/), [Sacra](https://sacra.com/research/cognition)
- Factory: [SiliconANGLE](https://siliconangle.com/2026/09/15/factory-raises-200m-for-its-self-improving-software-development-platform/), [Series C](https://factory.ai/news/series-c)
- Cursor: [Sacra](https://sacra.com/research/cursor), [Series C](https://cursor.com/blog/series-c)
- GitHub Agent HQ: [GitHub blog](https://github.blog/news-insights/company-news/welcome-home-agents/), [Claude and Codex on Agent HQ](https://github.blog/2026-02-04-pick-your-agent-use-claude-and-codex-on-agent-hq/)
- Claude Code: [Bloomberg](https://www.bloomberg.com/news/articles/2026-02-20/the-surprise-hit-that-made-anthropic-into-an-ai-juggernaut-mlve4nc2), [Constellation](https://www.constellationr.com/insights/news/anthropics-claude-code-revenue-doubled-jan-1)
- Temporal: [Replit case study](https://temporal.io/resources/case-studies/replit-uses-temporal-to-power-replit-agent-reliably-at-scale), [ZenML summary](https://www.zenml.io/llmops-database/building-reliable-production-ai-agents-with-durable-execution-infrastructure)
- Stripe Minions: [Part 1](https://stripe.dev/blog/minions-stripes-one-shot-end-to-end-coding-agents), [Part 2](https://stripe.dev/blog/minions-stripes-one-shot-end-to-end-coding-agents-part-2)
- Ramp Inspect: [Pragmatic Engineer](https://newsletter.pragmaticengineer.com/p/why-ramp-built-inspect), [InfoQ](https://www.infoq.com/news/2026/01/ramp-coding-agent-platform)
- Orchestrators: [Augment overview](https://www.augmentcode.com/tools/open-source-agent-orchestrators), [Aviator](https://aviator.co/blog/the-rise-of-coding-agent-orchestrators)
- K8s agent runtimes: [kagent](https://github.com/kagent-dev/kagent), [KAOS](https://github.com/axsaucedo/kaos)
- Benchmarks: [SWE-bench Pro](https://arxiv.org/pdf/2509.16941), [mini-swe-agent](https://github.com/SWE-agent/mini-swe-agent)
