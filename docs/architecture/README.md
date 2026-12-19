# Architecture of tada (Think, Architect, Develop, Assure)

The current picture of tada: what it consists of, how work flows through it, and what exists today. The [plan](../../plans/01-platform-plan-v3.md) says why it is built this way, and the [ADRs](../adr/README.md) record each decision. Where they differ, the latest accepted ADR wins.

## System context

**Who and what does tada talk to?**

```mermaid
flowchart LR
  requester["Requester"]
  reviewer["Reviewer, agent engineer, owner"]
  developer["Developer of the product"]

  tada["<b>tada</b><br/>Think, Architect,<br/>Develop, Assure"]

  github["GitHub<br/>product repositories, CI"]
  anthropic["Anthropic<br/>Claude models"]
  hetzner["Hetzner Inference API<br/>open-weight models"]
  later["OpenAI, Google<br/>phase 3"]
  tools["MCP servers<br/>phase 2"]
  packages["Package registries"]

  requester -->|"issues"| github
  requester -.->|"work items, answers"| tada
  reviewer -.->|"approvals, steering, definitions"| tada
  developer -->|"commits, merges"| github
  github -.->|"webhooks"| tada
  tada -.->|"pull requests"| github
  tada -.->|"code and prompts"| anthropic
  tada -.->|"code and prompts"| hetzner
  tada -.-> later
  tada -.->|"tool calls"| tools
  tada -.->|"through a mirror"| packages

  classDef planned stroke-dasharray:5 5
  class github,anthropic,hetzner,later,tools,packages planned
```

None of these connections exists yet. Locally, a second Forgejo stands in for GitHub. Which provider may see the code of a repository depends on its data level: `none` (the default), `eu` or `standard`.

Sources: plan sections [1](../../plans/01-platform-plan-v3.md#1-architecture) and 9, [ADR-0003](../adr/0003-run-agents-with-the-openhands-agent-server.md), [ADR-0004](../adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md), [ADR-0010](../adr/0010-forgejo-as-staging-layer-with-github-as-product.md).

## The other diagrams

| File | Question |
| --- | --- |
| [services.md](services.md) | Which services exist, and who calls whom? |
| [pipeline.md](pipeline.md) | What happens between an issue and a merged pull request, and where do people decide? |
| [agent-run.md](agent-run.md) | How does one agent run start, work, recover and end? |
| [promotion.md](promotion.md) | How does code get from an agent's branch to the product, and when do gate results expire? |
| [deployment.md](deployment.md) | Which machine holds what, and what can reach it? |

Trust boundaries and threats are in the [threat model](../threat-model.md#data-flows-and-trust-boundaries), and are not repeated here.

## How to read them

- The diagrams show the **target**. A **solid border** means that the part exists today; a **dashed** one means that it is planned. Where a diagram mixes both, dotted arrows are planned connections.
- "Phase" refers to the [roadmap](../../plans/01-platform-plan-v3.md#16-roadmap). A part can exist without being complete: `api` and `orchestrator-worker` only run the hello path today.
- A diagram in an ADR shows the decision on its date and is not updated. These files are.

## Keeping them current

Update the diagram **in the same change** as the thing it shows:

| What changes | Update |
| --- | --- |
| An external system or a model provider | This file |
| A service, a data store, or a call between them | [services.md](services.md) |
| A pipeline step, a gate, a human decision or a work item state | [pipeline.md](pipeline.md) |
| The executor, sandbox, gateways or run tokens | [agent-run.md](agent-run.md) |
| Promotion, synchronisation or the merge queue | [promotion.md](promotion.md) |
| A server, a network rule or an environment | [deployment.md](deployment.md) |

- When a planned part is built, remove it from the `planned` class and change its state in the table of `services.md`.
- An ADR that changes the architecture updates the diagrams in the commit that accepts it.
- At the end of each phase, the exit review compares all diagrams with the accepted ADRs.

Two checks help:

| Check | Fails when |
| --- | --- |
| `make test` | A service in `cmd/` or compose is missing from the table in `services.md`, the table calls something built that does not exist, or a file here is missing from the index above |
| `make diagrams-check` | A Mermaid diagram anywhere in `docs/` does not render. It needs Docker and does not run in CI |

**Neither check sees a wrong arrow or an outdated flow.** Only the rule and the review at the end of a phase cover those.

### Style

- One question per file, and about 15 boxes per diagram. Split a diagram that grows beyond that.
- Use the names from `cmd/` and compose, and name the sources.
- Write the full name, "tada (Think, Architect, Develop, Assure)", at the first mention in each file.
- If something is not decided yet, say so instead of drawing a guess.

### Diagrams to add later

| Diagram | When |
| --- | --- |
| Database schema, **generated** from the migrations and covered by `make generate-check` | The first core migration lands (phase 1) |
| Temporal workflows: parents, children and signals | The first real pipeline workflow is built (phase 1) |
| Gates and risk tiers; how definitions are synchronised and signed | Phase 2 starts |
| Telemetry | Services send telemetry from a deployed environment |
| Evaluation and improvement | Phase 4 or 5 starts |
