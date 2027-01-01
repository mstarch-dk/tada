# Glossary of tada (Think, Architect, Develop, Assure)

What the words mean in tada. A word can mean something else in another product.

## Work

| Word | Meaning |
| --- | --- |
| **Backlog** | The one list of work for a product, shared by people, their assistants and tada ([ADR-0038](adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md)) |
| **Item** | One piece of work in the backlog, with a number such as `MR-12`, a description and acceptance criteria. Also called work item |
| **Epic** | An item that holds other items, for a larger goal |
| **Draft** | An item that nobody has agreed to yet, for example a proposal of an agent. It starts nothing |
| **Blocker** | An item that has to be done before another one can begin |
| **Plan** | An epic with drafts that an agent made from a specification. A person approves it, which releases nothing ([how](guide/backlog.md#let-an-agent-plan)) |
| **Release** | A person allows tada to do an item. An assistant cannot |
| **Request** | A question that a person answers with yes or no before tada may go on |
| **Assistant** | An AI tool that works for a person, such as Claude Code, with a token of its own ([how](assistants.md)). It is not an agent of tada |

## A run

| Word | Meaning |
| --- | --- |
| **Run** | One try of tada to do an item, from start to end, with its own limits and records ([picture](architecture/agent-run.md)) |
| **Agent** | A program that uses a model to do a step of a run. It works only in the sandbox |
| **Sandbox** | The closed place where an agent works. It reaches a few services of tada and nothing else |
| **Environment** | What a product needs to build and to run its tests ([how](../internal/environment/README.md)) |
| **Snapshot** | A stored environment, from which each run gets a fresh sandbox |
| **Pipeline** | The steps of a run and their order ([picture](architecture/pipeline.md)) |
| **Transcript** | All that an agent said and did. Each reading is recorded, and it is deleted after 30 days |
| **Steering** | Sending a message to a working agent, or interrupting it. It counts when the change is approved |
| **Failure class** | Why a run failed, such as `spec_ambiguity`. Each class has one cause: model, item, tada, provider or environment ([how](guide/runs.md#why-runs-fail)) |
| **Pause** | A stop of a repository or of everything: new runs wait until an administrator resumes ([how](runbooks/stop-runs.md)) |

## The decision

| Word | Meaning |
| --- | --- |
| **Gate** | A check that a change must pass before a person looks at it ([the gates](architecture/pipeline.md#gates-of-phase-1)) |
| **Evidence** | What a gate stored to show why it passed or failed |
| **Closing note** | What the agent says at the end: what it did and decided, and what it did not check. The approval or the merge of its change passes it on to later agents |
| **Tree** | The exact content of all files, as a hash. An approval counts for one tree, and for nothing that is changed later |
| **Staging** | The copy of the product on Forgejo, where changes of agents wait for the decision ([picture](architecture/promotion.md)) |
| **Promotion** | The way of an approved change from its branch on Forgejo to a pull request on GitHub |
| **Product** | The real repository on GitHub |

## Rules and rights

| Word | Meaning |
| --- | --- |
| **Role** | What a person may do in tada: `viewer`, `operator`, `approver` or `admin`. Each includes the ones before it ([ADR-0019](adr/0019-dex-for-people-and-own-credentials-for-each-run.md#people)) |
| **Operator** | The role that releases work and starts, steers and stops runs. |
| **Server administrator** | The person who looks after the servers. This is access to machines, and not a role in tada |
| **Data level** | Which model providers may see the code of a repository: `none` (the default), `eu` or `standard` ([ADR-0004](adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md)) |
| **Protected path** | A file that no agent may change, because it controls how work is checked ([ADR-0016](adr/0016-protected-paths-and-dogfooding-rules.md)) |
| **Definition** | The text that describes an agent, a pipeline, a gate or a prompt. The owner signs each version ([how](runbooks/platform-config.md)) |
| **Limit** | A bound on money, time, size or number ([all](limits/README.md)) |
| **Audit log** | The list of who did what, which nobody can change unnoticed ([how to check it](runbooks/check-audit-log.md)) |
| **Pilot** | The two servers on which tada runs for a real product for the first time ([what they are](../deploy/pilot/README.md)) |
| **Proof** | The test that nothing gets out of a sandbox on the pilot. No sandbox starts there until it has passed |
