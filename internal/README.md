# internal/

Go packages shared by the binaries in `cmd/`. Not importable from outside this module.

Planned packages (plan v1 section 11 and v2 section 12): `domain`, `store` (sqlc), `pipeline`, `agents`, `models`, `gitprov`, `gates` (CEL), `sandbox`, `environments`, `mergequeue`, `steering`, `outcomes`, `telemetry`, `auth`. Each package is created by the first task that needs it.

`hello` is the hello path: a workflow that uses every backing service, to prove that an environment works. `make dev-e2e` and `make kind-e2e` run it.

`pipeline` leads a work item to a change on a branch of its own; see [its README](pipeline/README.md). `tracing` gives each run one trace through all services.

`promotion` shows a change to the person who decides, and opens the pull request on the product for exactly the tree that this person approved; see [its README](promotion/README.md).

`protection` compares the branch rules on Forgejo and GitHub with the list of protected paths, and sets them; see [its README](protection/README.md).

`modelgateway` is the only way from a run to a model; see [its README](modelgateway/README.md). `runtoken` has the signed tokens with which a run identifies itself to tada's services (ADR-0019).

`mcpgateway` decides about every tool call of a run, behind agentgateway; see [its README](mcpgateway/README.md). `backlogtools` is the MCP server behind it with which agents read the backlog; see [its README](backlogtools/README.md).

`auth` decides who may do what: login, sessions, roles, the tokens of assistants, and the rules on approvals (ADR-0019). An assistant may only what is in `assistantMay` in `assistants.go`. Every RPC of `api` needs a line in `rules` in `check.go`, and is refused without one. The same check refuses a text with a secret in it until the person confirms it (`secrets.go`). A new RPC needs nothing for that, except one that gets a stream: its handler calls `ConfirmSecrets`. Its file `dev.go` is the development login, only in builds with the tag `devauth`. `make auth-test` runs it on a real Postgres.

`backlog` has the rules of the shared backlog: who may change what, when an item can begin, and how a person answers a request (ADR-0038); see [its README](backlog/README.md). `api` serves it to the command line. `make backlog-test` runs it on a real Postgres. `integrations` uses it for the merged pull requests of people.

`backlogimport` brings a project of Backlog.md into the shared backlog, and writes the shared backlog as files that Backlog.md reads; see [its README](backlogimport/README.md). `api` serves both to people only, and `tada backlog import` and `tada backlog export` use it.

`overview` lists work items and runs for the pages, and reads the evidence of gates; see [its README](overview/README.md). `webui` serves the pages of `web/` and sets the headers that protect them.

`auditlog` copies the audit log to write-once storage and compares the two, for `audit-copier`; see [the runbook](../docs/runbooks/check-audit-log.md). `make audit-test` runs it on a real Postgres and MinIO.

`recordeddata` decides who may read the transcript of a run, and deletes what has expired ([ADR-0027](../docs/adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md)). `orchestrator-worker` runs the deletion. `make recorded-data-test` runs it on a real Postgres and MinIO.

`runcreds` issues, renews and ends the credentials of a run: such a token, and a Forgejo user that can push only to the branch of the run. `orchestrator-worker` runs its clean-up. `make credentials-test` runs it on a real Forgejo.

`temporalclient` connects a service to Temporal with the certificate of that service.

`service` has what the programs in `cmd/` do alike: read the settings that they need, serve until they are told to stop, and reach the object storage. A service that serves HTTP uses `service.Serve`, which lets requests that are under way end.

`sandbox` gives each run an isolated place with limits; see [its README](sandbox/README.md). `forwarder` is the only way out of one, and `dockerproxy` keeps the Docker socket away from the worker; see [its README](dockerproxy/README.md).

`agentrun` does one step of a run with an agent; see [its README](agentrun/README.md). `executor` is the interface to the agents, with `openhands` and `fake` behind it, and `agentrunner` is what runs inside the sandbox. The bug-fix flow uses them.

`definition` reads the definitions of agents, pipelines, gates and prompts, and refuses unsafe ones; see [its README](definition/README.md). `interpreter` does the steps of a pipeline in a workflow, and `bugfix` says what each step does; see [its README](interpreter/README.md).

`platformconfig` copies the versions of the definitions that the owner has signed into Postgres, and says which version a run used; see [its README](platformconfig/README.md). `make definitions-test` runs it on a real Forgejo and Postgres.

`artifact` keeps what steps hand to each other, and gives a step only the inputs of its definition; see [its README](artifact/README.md). `make artifacts-test` runs it on a real Postgres and MinIO. No flow uses it yet.

`changelimits` has the limits on the size of a change, for the commit and the gate.

`review` lets an agent of another model family look for faults in a change; see [its README](review/README.md). `untrusted` marks text of others in a prompt, shows it safely in a terminal, and shortens it.

`redact` removes secrets from texts before they are stored or shown; what it misses is in [the README of `modelgateway`](modelgateway/README.md). `pg` makes the values that the generated queries take, and cleans a text for Postgres. `rpc` hides an internal error from the client and writes it to the log.

`environment` gives each repository a place where it builds and its tests run: specification, snapshot and readiness report; see [its README](environment/README.md).

`language` has the providers: all that tada knows about Go, Python, Node and other ecosystems. No other package names one; see [how to add a language](../docs/languages.md).

`gates` decides, by the rules in `definitions/gates`, whether the commit of an agent is good enough for a person to look at; see [its README](gates/README.md).

`failures` says why a run failed and whose cause it was: by rules, by the proposal of a model, and by the word of a person; see [its README](failures/README.md). `orchestrator-worker` runs it, and `make failures-test` tests it on a real Postgres. `askmodel` sends one question to one model from a sandbox, for `failures` and `evals`, and over a direct connection for `planning`.

`planning` asks a model about the backlog itself, outside of runs: today for acceptance criteria that a person wants; see [its README](planning/README.md). `orchestrator-worker` runs it, `api` serves it to the pages, and `make planning-test` tests it on a real Postgres.

`scoreboard` says which models did which work, how much of it was accepted, and what that cost; see [its README](scoreboard/README.md). `make scoreboard-test` tests it on a real Postgres.

`evals` measures how many patches with known faults a reviewer or the gates stop; see [its README](evals/README.md).

`gen/` holds generated code, written by `make generate` and committed: `gen/proto` from `proto/` (buf) and `gen/db` from `db/` (sqlc). Never edit it by hand.
