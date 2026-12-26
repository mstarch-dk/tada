# Architecture of tada (Think, Architect, Develop, Assure)

The current picture of tada: what it consists of, how work flows through it, and what exists today. The [plan](../../plans/01-platform-plan-v3.md) says why it is built this way, and the [ADRs](../adr/README.md) record each decision. Where they differ, the latest accepted ADR wins.

## System context

**Who and what does tada talk to?**

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
flowchart LR
  requester["Requester"]
  team["Reviewer, owner,<br/>agent engineer"]
  developer["Product developer,<br/>with an assistant"]

  tada["<b>tada</b><br/>Think, Architect,<br/>Develop, Assure"]

  github["GitHub<br/>product code, CI"]
  models["Model providers<br/>Anthropic, Hetzner, Mistral"]
  tools["MCP servers"]
  packages["Package registries,<br/>deps.dev"]

  requester -->|"items, releases"| tada
  team -->|"approvals, steering"| tada
  tada <-->|"code, pull requests"| github
  tada -->|"code, prompts"| models
  tada -.->|"tool calls"| tools
  tada -->|"via a mirror"| packages
  developer -->|"commits, merges"| github
  developer <-->|"shared backlog"| tada

  classDef person fill:#fff3d6,stroke:#d19a1d,color:#1f2a3a
  classDef service fill:#e3edfb,stroke:#4a7fc1,color:#1f2a3a
  classDef external fill:#eceff3,stroke:#8a94a3,color:#1f2a3a
  classDef planned stroke-width:2.5px,stroke-dasharray:7 5
  class requester,team,developer person
  class tada service
  class github,models,tools,packages external
  class tools planned
```

Of tada's connections, three exist: to the model providers, in `model-gateway`, to the package registries, in `package-mirror`, and to GitHub, in `integrations`, which is tested with a test repository, and runs on the pilot without a repository so far. Work comes from the shared backlog in tada, and not from issues on GitHub ([ADR-0038](../adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md)). People log in to tada with their GitHub account. tada's job ends when the pull request is merged; after that it only watches for reverts and incidents. The way to MCP servers exists, and the only one so far is tada's own, `backlog-tools`. Servers from outside can follow. OpenAI and Google follow in phase 3. OpenScale is built in, but closed until [ADR-0048](../adr/0048-approve-openscale-for-the-level-standard-after-its-answers.md) is accepted, so it is not in the diagram. Locally, a second Forgejo stands in for GitHub. Which provider may see the code of a repository depends on its data level: `none` (the default), `eu` or `standard`. At `eu` and `standard`, Mistral may train on the code that it gets.

Sources: plan sections [1](../../plans/01-platform-plan-v3.md#1-architecture) and 9, [ADR-0003](../adr/0003-run-agents-with-the-openhands-agent-server.md), [ADR-0004](../adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md), [ADR-0010](../adr/0010-forgejo-as-staging-layer-with-github-as-product.md), [ADR-0017](../adr/0017-approve-mistral-for-public-and-private-code.md), [ADR-0018](../adr/0018-tada-ends-at-the-merged-product-pull-request.md), [ADR-0019](../adr/0019-dex-for-people-and-own-credentials-for-each-run.md).

## The other diagrams

| File | Question |
| --- | --- |
| [overview.md](overview.md) | How does work flow through tada, what does it consist of, where does it run, and what keeps it safe? Four posters |
| [services.md](services.md) | Which services exist, and who calls whom? |
| [pipeline.md](pipeline.md) | What happens between a work item and a merged pull request, and where do people decide? |
| [agent-run.md](agent-run.md) | How does one agent run start, work, recover and end? |
| [promotion.md](promotion.md) | How does code get from an agent's branch to the product, and when do gate results expire? |
| [deployment.md](deployment.md) | Which machine holds what, and what can reach it? |
| [schema.md](schema.md) | Which database tables exist, and how are they linked? Generated |

Trust boundaries and threats are in the [threat model](../threat-model.md#data-flows-and-trust-boundaries), and are not repeated here. All [limits](../limits/README.md) of tada have a page of their own, with a picture for each path and the limit that counts on it.

## How to read them

- The diagrams show the **target**. A **solid border** means that the part exists today; a **dashed** one means that it is planned. Where a diagram mixes both, dotted arrows are planned connections.
- **Colours** show the role: blue for tada's services, green for data stores, red for the untrusted sandbox, yellow for people, grey for everything outside tada.
- "Phase" refers to the [roadmap](../../plans/01-platform-plan-v3.md#16-roadmap). A part can exist without being complete: `orchestrator-worker` leads a bug fix to a change, and the other pipelines are still missing.
- A diagram in an ADR shows the decision on its date and is not updated. These files are.

## Keeping them current

Update the diagram **in the same change** as the thing it shows:

| What changes | Update |
| --- | --- |
| An external system or a model provider | This file |
| A service, a data store, or a call between them | [services.md](services.md) |
| A pipeline step, a workflow, a gate, a human decision or a work item state | [pipeline.md](pipeline.md) |
| The executor, sandbox, gateways or run tokens | [agent-run.md](agent-run.md) |
| Promotion, synchronisation, the merge queue, who may write to a branch, or how definitions get to tada | [promotion.md](promotion.md) |
| A server, a network rule or an environment | [deployment.md](deployment.md) |
| A place where a person decides, who may write to the backlog, or how work starts and ends | Also [flow.svg](flow.svg) |
| A service, technology, connection, guard, credential, built image or environment | Also the posters in [overview.md](overview.md#changing-a-poster) |
| A database table | Run `make generate`, which writes [schema.md](schema.md) from the migrations |

- When a planned part is built, remove it from the `planned` class and change its state in the table of `services.md`.
- An ADR that changes the architecture updates the diagrams in the commit that accepts it.
- At the end of each phase, the exit review compares all diagrams with the accepted ADRs.

Three checks help:

| Check | Fails when |
| --- | --- |
| `make test` | A service in `cmd/` or compose, or an agent in `internal/executor/`, is missing from the table in `services.md`, the table calls something built that does not exist, a file here is missing from the index above, or a poster shows an unknown service, a wrong state or a connection that is not allowed |
| `make diagrams-check` | A Mermaid diagram anywhere in `docs/` does not render. It needs Docker and does not run in CI |
| `make generate-check` | `schema.md` does not match the migrations. It needs Docker and does not run in CI |

**No check sees a wrong arrow or an outdated flow.** Only the rule and the review at the end of a phase cover those.

### Style

- One question per file, and about 15 boxes per diagram. Split a diagram that grows beyond that. Only the [posters](overview.md) show more.
- Start each diagram with the same `init` line and `classDef` lines as the others, so that they look alike in light and dark mode.
- Keep arrow labels to about three words, and put details in the text.
- Use the names from `cmd/` and compose, and name the sources.
- Write the full name, "tada (Think, Architect, Develop, Assure)", at the first mention in each file.
- If something is not decided yet, say so instead of drawing a guess.

### Diagrams to add later

| Diagram | When |
| --- | --- |
| Gates and risk tiers | Phase 2 starts |
| Telemetry | Services send telemetry from a deployed environment |
| Evaluation and improvement | Phase 4 or 5 starts |
