# What each test tier proves

A green local run is not proof that something works in production. This document says per tier what a passing test proves, and what it leaves open. The tiers come from [plan v3](../plans/01-platform-plan-v3.md), section 15.1.

| Tier | Runs on | Command | State, 2026-12-18 |
| --- | --- | --- | --- |
| T0 | `go test` | `make test` | exists |
| T1 | Docker Compose | `make dev-up`, `make dev-e2e` | exists |
| T2 | kind | `make kind-up`, `make kind-test`, `make kind-policies`, `make kind-deps`, `make kind-deps-check`, `make kind-sandbox-test`, `make kind-e2e` | exists |
| T3 | Hetzner staging | none | **does not exist**; nothing in the T3 column below is proven today |

T1 and T2 test the hello path (one request, one workflow, one activity that uses Postgres, MinIO and Forgejo), the protected paths in Forgejo, sandboxes, and the bug-fix flow with a script in place of the model. They also test the approval and the promotion with the stand-in for GitHub. In the tables, *planned* marks a proof that the tier will give once the feature and its test exist.

## Summary

**Yes**: proven by a test today. **Planned**: this tier can prove it, but there is no test yet. **No**: this tier cannot prove it, whatever the test says.

| | T0 | T1 | T2 | T3 |
| --- | --- | --- | --- | --- |
| Workflow logic, and replay of a recorded history | Yes | No: it runs workflows, but does not replay old ones | No: as T1 | No: as T1 |
| tada's services work with real Postgres, Temporal, Forgejo and S3 storage | No | Yes, for the hello path | Yes, for the hello path | Planned |
| The Helm charts install, and services find each other in a cluster | No | No | Yes | Planned |
| Network policies are enforced | No | No | Yes | Planned |
| Temporal refuses callers without a certificate, and each service has only its own rights in Postgres, object storage and Forgejo | No | Yes | Yes | Planned |
| Sandbox lifecycle, limits and ways out | No | Yes, with Docker containers | Yes, with pods and the same test | Planned |
| **gVisor** runs the workload and isolates it | No | Only by hand: `SANDBOX_RUNTIME=runsc` with `make sandbox-test` or `make agentrun-test`, on the kernel of WSL2 | No | Planned |
| **Hetzner storage**: volumes and Object Storage | No | No | No | Planned |
| **Hetzner load balancers**, public DNS and TLS | No | No | No | Planned |
| **GitHub rate limits** and GitHub's own behaviour | No | No | No | Planned |
| **Real model behaviour**, cost and provider limits | No | No | No | Planned |
| Repositories that need **Docker-in-Docker** | No | No | No | Not supported, see [below](#docker-in-docker) |
| Behaviour under load, and loss of a server | No | No | No | Planned |

## T0: `go test`

| Proven | Not proven |
| --- | --- |
| The workflow retries a failed activity | That the activity works against the real services; they are replaced by mocks and a test HTTP server |
| The current workflow code still replays the recorded history in `internal/hello/testdata/`, so a deploy does not break a run like that one | Replay of histories with other paths; only what was recorded is checked |
| The API rejects bad input, and Forgejo's status codes lead to the right retry decision | SQL, migrations, configuration and startup |
| The gates compare results, read commits that hide files, and find protected paths and refused types | That the commands run and report as expected in a sandbox |
| *Planned:* validation of definitions | Timing, concurrency and network faults |

## T1: Docker Compose

| Proven | Not proven |
| --- | --- |
| A request leads to a row, an object and a branch in real Postgres, MinIO and Forgejo, through a real Temporal server | Anything specific to Kubernetes: charts, probes, Secrets, scheduling, network policies. Compose does not use Helm |
| People log in through a real Dex, with the release build of `api` and the command line, and only with a role in tada | Login with GitHub itself, which only `make github-login-test` shows, by hand |
| Migrations apply to a real database, and the seed gives working tokens | The production image. Compose compiles the mounted source with air, in a development image that runs as root |
| `make mirror-test`: the package mirror refuses a Go module on an unknown host without contacting it, installs the dependencies of the fixtures, and cannot be changed by a run | The same on the pilot servers, and from a sandbox with its forwarder. There, only the health page of the mirror is tested |
| `make sandbox-test` and `make dev-e2e`: from a sandbox only the permitted services answer, and not the internet, DNS, the metadata address, the host or another run. A fork bomb, a full disk and too much memory stay in their sandbox. Nothing is left after a worker was killed | The firewalls of both servers, and the real metadata address of Hetzner, which does not exist here. An attack on the kernel, Docker or gVisor itself |
| `SSH=1 make sandbox-test`: the same with another Docker daemon, over SSH | The delay and failures of a real network, and the kernel of another machine. The daemon runs in a container on this one |
| `make environment-test`: snapshots of the fixtures are built through the package mirror without credentials, a run cannot change the dependencies of the next one, and the seeded flaky test is found | The same on the pilot server. A snapshot is an image of the local Docker |
| `make migrations-test`: the role of the services cannot change the audit tables or reach another database, migrations need no superuser, and a database from before the roles keeps its rows | A Postgres that somebody else hosts and that gives no superuser |
| `make audit-test` and `make dev-e2e`: events reach a bucket with object lock, and neither a service nor the administrator can delete them without the special request of the mode governance | The same with Hetzner Object Storage, and the mode compliance |
| `make gates-test`: a good fix of the fixtures passes every gate in new sandboxes, and changes that skip a test, delete one, write a false report or loosen a test fail. Results are in a real Postgres and MinIO, with the rights of the worker | The same on market-radar, whose tests are too heavy to repeat here |
| `make bugfix-test`: work items get to staging through the real worker, Forgejo and gates, also when the worker is killed in any step; an agent that obeys a malicious issue gets no secret out | OpenHands instead of a fake agent, which `make dev-e2e` and `make kind-e2e` have. A worker that is killed in a cluster |
| The stack starts from a clean checkout | Upgrades of existing data |
| The Forgejo user of a run is ended by the real worker | What happens while the worker is down: a user that a crash left behind stays until it starts again |
| Forgejo refuses a push to a protected path with an agent's token | That GitHub does the same. Its rules work differently, see [ADR-0016](adr/0016-protected-paths-and-dogfooding-rules.md#where-the-hosts-differ) |
| `make agentrun-test`: OpenHands finishes a task through the real gateway in the modes `fake`, `record` and `replay`, without internet. A fake agent and OpenHands pass the same contract in real sandboxes: one agent per run, also when the worker is replaced; nothing from the branch configures it; a message and an interrupt arrive | A recording of a real provider |
| `make dev-e2e`: the worker reaches Docker only through `docker-proxy`, and removes a sandbox that was left over | Docker over SSH from the deployed image, which `make pilot-test` shows |
| `make pilot-test`: the set-up of the pilot's servers, their firewalls, the isolation after an escape, backup and restore, in two containers | Hetzner's Cloud Firewall, network and metadata address; the [list](../deploy/pilot/README.md#tests) has the rest |
| `make dev-e2e`: a complete run from `tada run` to staging with OpenHands, a fake model, the gates and one trace | **gVisor.** Docker runs containers with runc, on the kernel of the machine. Isolation is weaker, and system calls work that gVisor may not support. `make sandbox-test` and `make agentrun-test` use gVisor only when asked to |
| `make promotion-test`: an approved change becomes a pull request on the GitHub stand-in, also when the service stops or somebody changes something at each step; the token of the service cannot merge there. `make dev-e2e` and `make kind-e2e`: a run with a fake model cannot be approved, and a rejection takes it out of staging | **GitHub.** The stand-in is a second Forgejo, with no GitHub rate limits, no apps and no signed commits; see [below](#github) |
| *Planned:* no keys in sandboxes, access to models only through the gateway | Egress rules as in production, where Cilium replaces the forwarder |
| | **Hetzner storage and load balancers.** Data is in Docker volumes and MinIO; ports are published on `localhost` without TLS |
| | **Real model behaviour.** Replayed and scripted answers are always the same; see [below](#real-models) |
| | **Docker-in-Docker.** It can work here with a privileged container, and still fail in production |

### What compose does not enforce between services

The sandbox is kept away from these services in compose too, by its own network and forwarder. But between the services themselves, compose is open:

| In a cluster | In compose |
| --- | --- |
| Network policies deny every connection that is not on the [list](architecture/services.md#allowed-connections), in both directions | **All services share one network and reach each other,** every port, and the internet. A connection that is missing from the list works in compose and fails in kind |
| A service sees only its own Secrets | tada's services mount the whole checkout at `/src`, with the certificates of all services, the key for run tokens and `dev/.env.forgejo`. `model-gateway` could read them |
| Nothing is published on the host | Every port is published on `127.0.0.1`, so each process on the machine reaches Postgres, MinIO and Forgejo, with passwords that are in this repository |
| Containers run without root, with a read-only file system | tada's services run as root in a development image |

What compose does enforce, because the service itself does it: Temporal refuses a caller without a certificate, and Postgres, MinIO and Forgejo refuse what the credentials of a service do not allow. The pilot servers run Docker too, so there these are what protects Temporal, together with the separate server for sandboxes. The first two rows do not hold there: each connection has a network of its own, and each service gets only its own secrets ([deploy/pilot](../deploy/pilot/README.md)).

## T2: kind

| Proven | Not proven |
| --- | --- |
| The charts that staging and prod will use install with `values-kind.yaml`, and every backing service answers in the cluster | The values for staging and prod. `make helm-lint` only checks that they render |
| The hello path works with the production image, as non-root with a read-only file system | An install without the seed: `make kind-app` migrates and creates a Secret from the host |
| `make kind-policies`: a pod in the place of a sandbox, on the sandbox node, reaches no port of any service, nor the Kubernetes API, a node or the internet. Each service reaches only what is on the list. Temporal refuses a caller without a certificate on each of its ports | Filtering by host name: `model-gateway` and `package-mirror` may reach every public address on port 443 |
| `make kind-sandbox-test`: the contract of `make sandbox-test` holds for pods. Only the services that a run asked for answer, and not the internet, DNS, the metadata address, a node, the Kubernetes API or another run. The limits hold, and a pod that is deleted ends its command with an error that leads to a new attempt. The worker needs only its rights in the namespace of the sandboxes, and the API refuses a pod without isolation | The same [under gVisor](#gvisor). Node drain with several nodes for sandboxes, and a node that stops to answer. The metadata address of Hetzner, which does not exist here |
| `make kind-e2e`: a work item gets to staging with OpenHands and the gates in pods and a script in place of the model, also when the pod of the agent is deleted while it works. In a sandbox, the real `model-gateway`, `forgejo` and `package-mirror` answer, and the other services do not. The deployed worker removes a pod that was left over | A registry that needs a login, and how snapshots get to a real one: here a script pushes them |
| A pod with the right selector and toleration runs on the tainted sandbox node | **gVisor.** It is not installed; pods use runc. What that leaves open is [below](#gvisor) |
| | **Hetzner volumes** (`hcloud-volumes`): attaching to another server when a pod moves, resizing, limits on size and number, speed. kind uses a directory on the node and does not enforce sizes |
| | **Hetzner Object Storage.** MinIO accepts the same S3 calls that tada makes, but that says nothing about the differences in features, consistency, limits and speed |
| | **Load balancers.** kind has none, so a Service of type `LoadBalancer` gets no address. There is also no ingress controller, DNS or TLS yet |
| | **GitHub rate limits and real models**, as at T1 |
| | **Docker-in-Docker.** Nodes use runc, so a privileged pod may work here and still fail under gVisor |
| | Failure of a machine, and separation between nodes. All nodes are containers on one computer, with one kernel and one disk |

In WSL2, the Cilium feature that closes connections to deleted pods does not work; see [dev-setup.md](dev-setup.md#run-the-kubernetes-cluster). So a test of reconnecting can behave differently there than in production.

## T3: Hetzner staging

Staging does not exist yet. These are the proofs it must give, because no other tier can.

| To be proven | Not proven, even then |
| --- | --- |
| **gVisor:** sandbox workloads, with builds and tests of the pilot repository, run under `runsc` on real nodes, and the isolation holds in a test | That no escape exists. A security review is planned for phase 6 |
| **Hetzner storage:** volumes follow a pod to another server, resizing works, a backup can be restored, and tada works with Object Storage | Durability and outages of Hetzner |
| **Hetzner load balancers:** traffic, webhooks and long streams arrive through the load balancer, with DNS and TLS | Attacks and traffic on the scale of the internet |
| **GitHub:** a GitHub App on a test repository, including the handling of rate limits | The limits that apply to the production installation, when its size or plan differs |
| **Real models:** a small number of runs with a budget; cost and traces are checked | Quality in general. A few runs are not statistics; that is the job of the evaluation suites |
| Scaling, and loss of a node | Load as high as in production, unless it is tested separately |
| **Docker-in-Docker:** that tada refuses such a repository with a clear message | That it runs: it is not supported |

## The gaps in detail

### gVisor

**No sandbox in kind has run under gVisor.** Pods use runc there; [dev-setup.md](dev-setup.md#gvisor) says why. The values for kind allow that in writing (`allowWithoutGVisor` and `handler: runc`), and those for staging and prod do not. A green `make kind-sandbox-test` therefore does not prove:

| Not proven | Why it can be different |
| --- | --- |
| **That hostile code cannot reach the kernel of the node** | With runc, the sandbox uses that kernel directly. The user namespace, seccomp and missing rights make an attack harder, but are no replacement |
| **That a workload runs at all** | gVisor does not have every system call, and is slower. Docker with `runsc` has run OpenHands and the pilot repository ([research](research/gvisor.md)), but not in a pod |
| **That a missing gVisor is noticed in a real cluster** | A unit test shows that `sandbox-launcher` refuses another kernel. That it accepts the kernel of gVisor, and can read it in a pod, was never tried |
| **The limit on processes** | `sandbox-launcher` uses `RLIMIT_NPROC`. Here the kernel of Linux counts, in a user namespace for each pod. Under gVisor there is no such namespace, and gVisor itself must count |
| **The limits on directories, and volumes of an image** | gVisor shows mounts in its own way. If it does not show the size of a directory, `sandbox-launcher` refuses every pod: safe, but then nothing starts |
| **What a limit that is reached looks like** | With Docker, gVisor ends the whole sandbox at the limit on processes, and can hide that memory was the reason. In a pod, `State` was only tried with runc |
| **The network** | gVisor has a network stack of its own inside the pod. Cilium works outside it, so the policies should hold, but that was not tried |

**Before the first sandbox on a real cluster,** run the contract test there with `handler: runsc`, and without `SANDBOX_ALLOW_WITHOUT_GVISOR`. The script for kind sets runc and has no switch for it yet.

### GitHub

The second Forgejo has repositories, pull requests, branch protection and webhooks, so it can test tada's own flow. It differs from GitHub in what matters for an integration:

- **Rate limits.** GitHub limits requests per hour, and has secondary limits for many requests in a short time. Forgejo has neither, so code that polls too often passes locally.
- **API.** Forgejo has its own REST API, similar to GitHub's but not the same. GitHub Apps, installation tokens and check runs do not exist there.
- **Webhooks.** Contents, signatures, delays and redelivery differ.

Plan v3 has contract tests against the real GitHub every night. They do not exist yet. Until then, nothing in this repository has been tested against GitHub's API.

### Real models

By default, tests will use recorded or scripted answers. These prove that tada handles *those* answers. They do not show that a prompt works, that a new model version behaves the same, what a run costs, or how tada reacts to the rate limits and outages of a provider. A recording also keeps passing when the real model has changed. So live smoke tests and evaluation suites stay necessary, also when every local tier is green.

### Docker-in-Docker

Some repositories start containers in their tests, for example with Testcontainers or `docker compose`. Plan v3, section 7, does not support this under gVisor and marks such repositories as unsupported, unless another runtime (Sysbox or Kata) is approved. A repository that only needs a database or a cache can use declared service sidecars instead.

Locally, both compose and kind use runc, where Docker-in-Docker can work in a privileged container. **A local pass is therefore no reason to call a repository supported.**

## Rules

1. Say which tier a claim comes from: "works at T2", not "works".
2. A change that touches a bold row of the [summary](#summary) is not proven until T3. While T3 does not exist, write that down in the task.
3. Every feature must work at T1, and features that touch Kubernetes also at T2.
4. When a test is added that proves something new, update the table of its tier here.
