# Contents for developers

For everybody who changes tada (Think, Architect, Develop, Assure) itself. Rules for coding agents are in [CLAUDE.md](../CLAUDE.md), and for tada's own agents in a sandbox in [AGENTS.md](../AGENTS.md).

## Begin

1. [Repository layout](../README.md#repository-layout): what is in which directory
2. [Development setup](dev-setup.md): from an empty machine to a passing end-to-end test
3. [Checks before a push](checks.md): what CI does, and what you run yourself
4. [What each test tier proves](dev-parity.md): read it before you rely on a passing test
5. [The directory dev/](../dev/README.md): the tools behind the make targets

## Contribute

1. [Contributing](../CONTRIBUTING.md): how a change gets in, and under which licence
2. [Code of conduct](../CODE_OF_CONDUCT.md)

## Understand the design

1. [Architecture](architecture/README.md): the diagrams, and how to keep them current
2. [Services](architecture/services.md), [pipeline](architecture/pipeline.md), [an agent run](architecture/agent-run.md) and [promotion](architecture/promotion.md)
3. [Database schema](architecture/schema.md): generated from the [migrations](../db/migrations/README.md)
4. [Threat model](threat-model.md): what each barrier is for
5. [Limits](limits/README.md): add a new limit there
6. [Decisions](adr/README.md): all ADRs, and how to add one
7. [Add a language](languages.md): what tada knows about each, and what a provider can do

## Packages

The [overview of internal/](../internal/README.md) has every package. These have a page of their own:

- **Do the work:** [bug-fix flow](../internal/pipeline/README.md), [interpreter](../internal/interpreter/README.md), [agent step](../internal/agentrun/README.md), [artifacts](../internal/artifact/README.md), [definitions](../internal/definition/README.md), [platform-config](../internal/platformconfig/README.md)
- **Keep it safe:** [sandbox](../internal/sandbox/README.md), [Docker proxy](../internal/dockerproxy/README.md), [model gateway](../internal/modelgateway/README.md), [MCP gateway](../internal/mcpgateway/README.md), [protected paths](../internal/protection/README.md)
- **Check and deliver:** [environments](../internal/environment/README.md), [gates](../internal/gates/README.md), [reviewer](../internal/review/README.md), [promotion](../internal/promotion/README.md), [product hosts](../internal/producthost/README.md), [why runs failed](../internal/failures/README.md)
- **Backlog:** [rules](../internal/backlog/README.md), [import and export](../internal/backlogimport/README.md), [tools for agents](../internal/backlogtools/README.md), [questions to a model](../internal/planning/README.md)
- **Pages:** [web/](../web/README.md), and [what they ask api](../internal/overview/README.md)

## Other directories

- [cmd/](../cmd/README.md): the binaries. [Instructions for assistants](../cmd/tada/agent-instructions.md) are part of the client
- [proto/](../proto/README.md): the API
- [definitions/](../definitions/README.md): agents, pipelines, gates, prompts and guides, and the [quarantine for flaky tests](../definitions/quarantine/README.md)
- [images/](../images/README.md): the images for sandboxes
- [deploy/](../deploy/README.md): [Helm charts](../deploy/helm/README.md) and [the pilot](../deploy/pilot/README.md)

## Test and measure

1. [Fixtures](../dev/fixtures/README.md) and [fakes](../dev/fakes/README.md): repositories and models with known behaviour
2. [Stack of the bug-fix tests](../dev/bugfix/README.md), with the kill test
3. [Login with GitHub](../dev/auth/README.md), tried by hand
4. [Evaluations](../evals/README.md), and [how they work](../internal/evals/README.md)

## Dependencies

1. [Supply chain](supply-chain.md): images, modules, tools, and the weekly round
2. [Third-party notices](../THIRD_PARTY_NOTICES.md)

## Direction

1. [Plan v3](../plans/01-platform-plan-v3.md), with its history: [v1](../plans/01-platform-plan.md), [v2](../plans/01-platform-plan-v2.md), [landscape review](../plans/02-landscape-review.md) and [adversarial review](../plans/03-adversarial-review.md)
2. [User stories](user-stories.md): what is missing for a user
3. [Capabilities](capabilities/README.md): what to build next
4. [Success criteria](research/success-criteria.md)

## Research

Records of studies. They describe their date and are not updated.

- **What to build next:** [product owner review](research/product-owner-review.md), with ideas from other tools; [shared memory, lead agents and tiers of models](research/agent-orchestration.md), with four epics to refine; [beyond the pilot](research/beyond-the-pilot.md), with what is missing from the plan and six drafts
- **Any kind of project:** [where tada is tied to a language](research/language-providers.md), and what a provider for each would hold; [sharpquill in a sandbox](research/sharpquill-trial.md), with what .NET and two Nuxt applications need; [adding .NET](research/adding-dotnet.md), with what it cost and which places had to change
- **Products on other git hosts:** [where tada is tied to GitHub](research/product-hosts.md), how Forgejo, Gitea, GitLab and Azure DevOps compare, and what a provider for each would hold. [A trial on a real Forgejo](research/product-hosts-forgejo-trial.md) says what holds there
- **General pipeline:** [scenarios and cost](research/general-pipeline.md)
- **Agents:** [baseline](research/baseline.md) with its [runner](../dev/baseline/README.md), [OpenHands](research/openhands.md), [Optio](research/optio.md)
- **Infrastructure:** [gVisor](research/gvisor.md), [MCP gateways](research/mcp-gateways.md) with their [test setup](research/mcp-gateways-run/README.md), [object store](research/object-store-ceph-or-minio.md), [Tilt, Skaffold or Make in kind](research/kind-inner-loop.md)
- **Providers:** [terms and data handling](research/provider-terms.md)
- **Pilot repository:** [candidates](research/pilot-candidates.md), [draft of its AGENTS.md](research/market-radar-AGENTS.md)
- **Readiness of repositories:** [market-radar](readiness/market-radar.md), [sharpquill](readiness/sharpquill.md), [go-stockroom](readiness/go-stockroom.md), [tada-rehearsal](readiness/tada-rehearsal.md), [tada](readiness/tada.md), [go-postgres-ledger](readiness/go-postgres-ledger.md), [node-invoicing](readiness/node-invoicing.md), [dotnet-node-bookings](readiness/dotnet-node-bookings.md)
