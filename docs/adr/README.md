# Architecture decision records

An ADR records one decision that later work depends on: why it was needed, what was chosen, what was rejected, and what would make us reopen it.

## Index

| ADR | Title | Status |
| --- | --- | --- |
| [0001](0001-use-goose-for-database-migrations.md) | Use goose for database migrations | Accepted |
| [0002](0002-use-tilt-for-the-inner-loop-in-kind.md) | Use Tilt for the inner loop in kind | Accepted |
| [0003](0003-run-agents-with-the-openhands-agent-server.md) | Run agents with the OpenHands agent server in a thin runtime layer | Accepted |
| [0004](0004-model-providers-api-keys-only-and-a-data-level-per-repository.md) | Model providers: API keys only, and a data level per repository | Accepted |
| [0005](0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md) | Run pilot sandboxes with gVisor on a separate server | Accepted |
| [0006](0006-supported-and-refused-task-types-for-the-mvp.md) | Supported and refused task types for the MVP | Accepted |
| [0007](0007-go-control-plane-with-a-react-and-typescript-ui.md) | Go control plane with a React and TypeScript UI | Accepted |
| [0008](0008-temporal-as-the-workflow-engine.md) | Temporal as the workflow engine | Accepted |
| [0009](0009-postgres-as-the-only-database.md) | Postgres as the only database | Accepted |
| [0010](0010-forgejo-as-staging-layer-with-github-as-product.md) | Forgejo as staging layer with GitHub as product | Accepted |
| [0011](0011-wrap-existing-agents-and-defer-an-own-agent-loop.md) | Wrap existing agents and defer an own agent loop | Accepted |
| [0012](0012-mvp-infrastructure-cut-list-and-growth-path.md) | MVP infrastructure cut list and growth path | Accepted |
| [0013](0013-four-test-tiers-with-the-inner-loop-on-one-machine.md) | Four test tiers with the inner loop on one machine | Accepted |
| [0014](0014-market-radar-is-the-pilot-repository.md) | market-radar is the pilot repository | Accepted |
| [0015](0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md) | Use agentgateway with a tada policy service for MCP tools | Accepted |
| [0016](0016-protected-paths-and-dogfooding-rules.md) | Protected paths and dogfooding rules | Accepted |
| [0017](0017-approve-mistral-for-public-and-private-code.md) | Approve Mistral for public and private code | Accepted |
| [0018](0018-tada-ends-at-the-merged-product-pull-request.md) | tada ends at the merged product pull request | Accepted |
| [0019](0019-dex-for-people-and-own-credentials-for-each-run.md) | Dex for people, and own credentials for each run | Accepted |
| [0020](0020-pin-images-by-digest-and-sign-them-when-a-cluster-can-check-it.md) | Pin images by digest, and sign them when a cluster can check it | Accepted |
| [0021](0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md) | One package mirror that fetches on demand from fixed registries | Accepted |
| [0023](0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md) | Seven gates in phase 1 and three tries for the agent | Proposed |
| [0024](0024-run-the-platform-server-with-docker-compose.md) | Run the platform server with Docker Compose | Accepted |
| [0025](0025-a-small-private-github-app-is-tadas-only-credential-for-github.md) | A small private GitHub App is tada's only credential for GitHub | Accepted |
| [0026](0026-limits-of-runs-from-the-baseline-and-three-stops.md) | Limits of runs from the baseline, and three stops that need only the database | Proposed |
| [0027](0027-who-may-read-recorded-data-and-how-long-it-is-kept.md) | Who may read recorded data and how long it is kept | Accepted |
| [0028](0028-a-job-in-the-cluster-publishes-snapshots-and-alone-may-write-them.md) | A job in the cluster publishes snapshots, and alone may write them | Proposed |
| [0029](0029-delete-the-branches-of-deleted-runs-while-no-run-can-write.md) | Delete the branches of deleted runs while no run can write | Proposed |
| [0030](0030-a-small-definition-language-of-four-kinds-and-seven-steps.md) | A small definition language of four kinds and seven steps | Proposed |
| [0031](0031-eval-cases-live-in-a-private-repository-that-tada-cannot-read.md) | Eval cases live in a private repository that tada cannot read | Proposed |
| [0032](0032-a-new-workflow-runs-pipelines-and-its-history-keeps-the-definition.md) | A new workflow runs pipelines, and its history keeps the definition | Proposed |
| [0033](0033-a-step-gets-its-inputs-when-it-begins.md) | A step gets its inputs when it begins, and can read nothing else | Proposed |
| [0034](0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md) | A gate is a check in code and a pass rule in CEL | Proposed |
| [0035](0035-api-serves-the-pages-and-keeps-the-session-in-a-cookie.md) | `api` serves the pages and keeps the session in a cookie | Proposed |
| [0036](0036-the-owner-signs-each-version-of-the-definitions.md) | The owner signs each version of the definitions | Accepted |
| [0037](0037-the-independent-reviewer-is-an-agent-on-the-code-before-the-change.md) | The independent reviewer is an agent on the code before the change | Proposed |
| [0038](0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md) | A shared backlog in Postgres, for people, their assistants and tada's agents | Accepted |
| [0039](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md) | One general pipeline: the agent chooses how to work, tada chooses the checks | Accepted |
| [0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md) | tada works unattended: a person releases the work and merges on GitHub | Accepted |
| [0041](0041-steps-hand-over-typed-artifacts-and-budgets-only-lower-limits.md) | Steps hand over typed artifacts, and the budgets of definitions only lower limits | Proposed |
| [0042](0042-a-person-can-approve-any-file-and-confirms-what-the-page-did-not-show.md) | A person can approve any file and confirms what the page did not show | Proposed |
| [0043](0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md) | The owner sets a model for each role, and the start fixes them for the run | Proposed |
| [0044](0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md) | A gate for new packages asks deps.dev through the mirror | Proposed |
| [0045](0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md) | A gate on the tests themselves, with one exception from the plan | Proposed |
| [0046](0046-a-person-can-approve-a-change-in-spite-of-four-gates.md) | A person can approve a change in spite of four gates | Proposed |
| [0047](0047-publish-tada-under-the-functional-source-license.md) | Publish tada under the Functional Source License | Accepted |
| [0048](0048-approve-openscale-for-the-level-standard-after-its-answers.md) | Approve OpenScale for the level standard after its answers | Proposed |
| [0049](0049-which-connections-between-services-are-encrypted-and-who-may-use-temporal.md) | Which connections between services are encrypted, and who may use Temporal | Accepted |
| [0050](0050-planning-asks-models-without-a-run-with-a-budget-of-its-own.md) | Planning asks models without a run, with a budget of its own | Proposed |
<!-- adr-index-end: make adr inserts new rows above this line -->

## Status values

| Status | Meaning |
| --- | --- |
| Proposed | Under discussion; do not build on it yet |
| Accepted | Agreed by the deciders and in force |
| Superseded | Replaced by a later ADR, which is linked from the status line |
| Rejected | Considered and turned down; kept so the reasoning is not lost |

## Adding an ADR

```bash
make adr NEW="Use Temporal for workflows"
```

This creates the next numbered file from [0000-template.md](0000-template.md) with status Proposed and today's date, and adds it to the index. Fill in every section before asking for acceptance.

## Rules

- **Keep the plan in step.** An accepted ADR that changes the plan must be reflected in a new plan version or in a dated note in the current plan, in the same commit that accepts the ADR.
- **Keep the diagrams in step.** An accepted ADR that changes the architecture also updates the diagrams in [docs/architecture/](../architecture/README.md#keeping-them-current), in the same commit. A diagram inside an ADR shows the decision on its date and stays as it is.
- When the status changes, update the ADR's status and date and its index row together.
- Do not rewrite an accepted decision. Write a new ADR, then mark the old one `Superseded by ADR-NNNN`.
- Numbers are never reused, including those of rejected ADRs.
- ADRs live here, not in Backlog.md's own `backlog decision` records, so there is one place to look.

## Phase 0 decisions

Phase 0 tasks that produce ADRs. Numbers are assigned when each ADR is created.

| Decision | Task |
| --- | --- |
| Migration tool (goose or atlas) | TASK-1.3 |
| Inner-loop tooling (Tilt, Skaffold or Make) | TASK-1.11 |
| Adopt, wrap or build the agent runtime layer | TASK-1.18 |
| MCP gateway choice | TASK-1.20 |
| Provider terms, credentials and data handling | TASK-1.21 |
| Release, deploy and incident scope | TASK-1.22 |
| Supported and refused task types for the MVP | TASK-1.23 |
| Authentication and identity | TASK-1.24 |
| Protected paths and dogfooding rules | TASK-1.25 |
| Sandbox isolation and egress control on the pilot server | TASK-1.29 |
| Decisions already made during planning (several ADRs) | TASK-1.26 |
| Pilot repository | TASK-1.27 |
