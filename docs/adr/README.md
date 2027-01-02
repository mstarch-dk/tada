# Architecture decision records

An ADR records one decision about the design or direction of tada (Think, Architect, Develop, Assure) that later work depends on: why it was needed, what holds, what was rejected, and what would make us reopen it. **It describes tada as it is now.**

## Read these first

| ADR | What it settles |
| --- | --- |
| [0010](0010-forgejo-as-staging-layer-with-github-as-product.md) | Agents work in Forgejo, and products live on GitHub |
| [0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md) | Where a person decides, and where tada goes on alone |
| [0039](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md) | The agent chooses how to work, tada chooses the checks |
| [0034](0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md) | How a gate decides |
| [0005](0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md) | How sandboxes are isolated |
| [0016](0016-protected-paths-and-dogfooding-rules.md) | What no agent may change |
| [0019](0019-dex-for-people-and-own-credentials-for-each-run.md) | Who a person or a run is, and what each may do |
| [0038](0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md) | The backlog that people, assistants and agents share |
| [0004](0004-model-providers-api-keys-only-and-a-data-level-per-repository.md) | Which code may go to which model provider |

## Index

| ADR | Title | Status |
| --- | --- | --- |
| [0003](0003-run-agents-with-the-openhands-agent-server.md) | Run agents with the OpenHands agent server in a thin runtime layer | Accepted |
| [0004](0004-model-providers-api-keys-only-and-a-data-level-per-repository.md) | Model providers: API keys only, and a data level per repository | Accepted |
| [0005](0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md) | Run pilot sandboxes with gVisor on a separate server | Accepted |
| [0006](0006-supported-and-refused-task-types-for-the-mvp.md) | Supported and refused task types | Accepted |
| [0007](0007-go-control-plane-with-a-react-and-typescript-ui.md) | Go control plane with a React and TypeScript UI | Accepted |
| [0008](0008-temporal-as-the-workflow-engine.md) | Temporal as the workflow engine | Accepted |
| [0009](0009-postgres-as-the-only-database.md) | Postgres as the only database | Accepted |
| [0010](0010-forgejo-as-staging-layer-with-github-as-product.md) | Forgejo as staging layer with GitHub as product | Accepted |
| [0012](0012-mvp-infrastructure-cut-list-and-growth-path.md) | MVP infrastructure cut list and growth path | Accepted |
| [0013](0013-four-test-tiers-with-the-inner-loop-on-one-machine.md) | Four test tiers with the inner loop on one machine | Accepted |
| [0015](0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md) | Use agentgateway with a tada policy service for MCP tools | Accepted |
| [0016](0016-protected-paths-and-dogfooding-rules.md) | Protected paths and dogfooding rules | Accepted |
| [0018](0018-tada-ends-at-the-merged-product-pull-request.md) | tada ends at the merged product pull request | Accepted |
| [0019](0019-dex-for-people-and-own-credentials-for-each-run.md) | Dex for people, and own credentials for each run | Accepted |
| [0020](0020-pin-images-by-digest-and-sign-them-when-a-cluster-can-check-it.md) | Pin images by digest, and sign them when a cluster can check it | Accepted |
| [0021](0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md) | One package mirror that fetches on demand from fixed registries | Accepted |
| [0022](0022-environment-snapshots-are-images-with-one-unopened-archive.md) | Environment snapshots are images with one unopened archive | Accepted |
| [0024](0024-run-the-platform-server-with-docker-compose.md) | Run the platform server with Docker Compose | Accepted |
| [0025](0025-a-small-private-github-app-is-tadas-only-credential-for-github.md) | A small private GitHub App is tada's only credential for GitHub | Accepted |
| [0026](0026-limits-of-runs-from-the-baseline-and-three-stops.md) | Limits of runs from the baseline, and three stops that need only the database | Accepted |
| [0027](0027-who-may-read-recorded-data-and-how-long-it-is-kept.md) | Who may read recorded data and how long it is kept | Accepted |
| [0029](0029-delete-the-branches-of-deleted-runs-while-no-run-can-write.md) | Delete the branches of deleted runs while no run can write | Accepted |
| [0030](0030-a-small-definition-language.md) | A small definition language | Accepted |
| [0031](0031-eval-cases-live-in-a-private-repository-that-tada-cannot-read.md) | Eval cases live in a private repository that tada cannot read | Accepted |
| [0032](0032-a-new-workflow-runs-pipelines-and-its-history-keeps-the-definition.md) | A new workflow runs pipelines, and its history keeps the definition | Accepted |
| [0033](0033-a-step-gets-its-inputs-when-it-begins.md) | A step gets its inputs when it begins, and can read nothing else | Accepted |
| [0034](0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md) | A gate is a check in code and a pass rule in CEL | Accepted |
| [0035](0035-api-serves-the-pages-and-keeps-the-session-in-a-cookie.md) | `api` serves the pages and keeps the session in a cookie | Accepted |
| [0036](0036-the-owner-signs-each-version-of-the-definitions.md) | The owner signs each version of the definitions | Accepted |
| [0037](0037-the-independent-reviewer-is-an-agent-on-the-code-before-the-change.md) | The independent reviewer is an agent on the code before the change | Accepted |
| [0038](0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md) | A shared backlog in Postgres, for people, their assistants and tada's agents | Accepted |
| [0039](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md) | One general pipeline: the agent chooses how to work, tada chooses the checks | Accepted |
| [0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md) | tada works unattended: a person releases the work and merges on GitHub | Accepted |
| [0043](0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md) | The owner sets a model for each role, and the start fixes them for the run | Accepted |
| [0044](0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md) | A gate for new packages asks deps.dev through the mirror | Accepted |
| [0045](0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md) | A gate on the tests themselves, with one exception from the plan | Accepted |
| [0046](0046-what-a-person-can-approve.md) | What a person can approve | Accepted |
| [0047](0047-publish-tada-under-the-functional-source-license.md) | Publish tada under the Functional Source License | Accepted |
| [0048](0048-approve-openscale-for-the-level-standard-after-its-answers.md) | Approve OpenScale for the level standard after its answers | Proposed |
| [0049](0049-encrypt-between-servers-and-only-the-orchestrator-uses-temporal.md) | Encrypt between servers, and let only the orchestrator use Temporal | Accepted |
| [0050](0050-a-person-talks-to-tada-through-their-own-assistant.md) | A person talks to tada through their own assistant | Accepted |
| [0051](0051-a-planner-turns-a-specification-into-drafts.md) | A planner turns a specification into drafts, and may change that plan until a person approves it | Accepted |
| [0052](0052-planning-asks-models-without-a-run-and-has-an-account-of-its-own.md) | Planning asks models without a run, and has an account of its own | Accepted |
| [0053](0053-a-core-that-names-no-language-and-a-provider-for-each-ecosystem.md) | A core that names no language, and a provider for each ecosystem | Accepted |
| [0054](0054-a-core-that-names-no-product-host-and-a-provider-for-each.md) | A core that names no product host, and a provider for each | Accepted |
<!-- adr-index-end: make adr inserts new rows above this line -->

## Retired numbers

These ADRs are gone. Git has their text.

| Number | It was about | Where it went |
| --- | --- | --- |
| 0001 | goose for database migrations | [0009](0009-postgres-as-the-only-database.md) |
| 0002 | Tilt for the inner loop in kind | [0013](0013-four-test-tiers-with-the-inner-loop-on-one-machine.md), and the measurements in [kind-inner-loop.md](../research/kind-inner-loop.md) |
| 0011 | Wrapping existing agents | [0003](0003-run-agents-with-the-openhands-agent-server.md) |
| 0014 | market-radar as the pilot repository | [pilot-candidates.md](../research/pilot-candidates.md#the-decision) |
| 0017 | Mistral for public and private code | [0004](0004-model-providers-api-keys-only-and-a-data-level-per-repository.md) |
| 0023 | Seven gates in phase 1 and three tries | [0034](0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md) |
| 0028 | Publishing snapshots from a job in the cluster | [0022](0022-environment-snapshots-are-images-with-one-unopened-archive.md) |
| 0041 | Typed artifacts between steps, and budgets | [0026](0026-limits-of-runs-from-the-baseline-and-three-stops.md) for budgets, [0032](0032-a-new-workflow-runs-pipelines-and-its-history-keeps-the-definition.md) for the workflow, [0033](0033-a-step-gets-its-inputs-when-it-begins.md) for artifacts |
| 0042 | Approving any file | [0046](0046-what-a-person-can-approve.md) |

## Rules

- **An ADR is concise and reflects the state of the system.** Aim for less than 1,000 words. How something works in detail belongs in the README of its package, a runbook or the guide, and the ADR links to it.
- **An ADR can change, because things change.** Rewrite its text where it stands, so that it reads as if written today. Add no dated notes: the old wording is in git. The line `Changed` in the header has the last date and task.
- **Every change to an ADR needs the owner's acceptance before it is made.** Whoever proposes one, person or agent, shows the owner what will change and waits for the yes. That includes a new ADR, a status and a merge of two. Only links and spelling are free.
- **No ADR contradicts another one or the system.** A change to tada that makes an ADR untrue needs the change of the ADR in the same pull request, or it is not ready.
- **What is decided and not built yet** is named in the header line `Not built`, with its task.
- **Merge ADRs that cover the same decision,** and retire one that no longer says anything about the design. Numbers are never reused.
- **Keep the diagrams in step.** An ADR that changes the architecture also updates [docs/architecture/](../architecture/README.md#keeping-them-current), in the same pull request.
- **Keep the plan in step.** An accepted ADR that changes the plan is reflected in a new plan version, or in a dated note in the current plan, in the same pull request.
- ADRs live here, and not in Backlog.md's own `backlog decision` records, so there is one place to look.

## Status values

| Status | Meaning |
| --- | --- |
| Proposed | The owner has not decided. Merged code does not accept an ADR |
| Accepted | The owner decided it, and it is in force |
| Rejected | Considered and turned down; kept so that the reasoning is not lost |

There is no status for a decision that was replaced: the ADR is rewritten or retired.

## Adding an ADR

```bash
make adr NEW="Use Temporal for workflows"
```

This creates the next numbered file from [0000-template.md](0000-template.md) with status Proposed and today's date, and adds it to the index. When a title or status changes, change the file and its row together. `make test` compares them.
