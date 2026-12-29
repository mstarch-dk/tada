# Stop a run, a repository or everything

[Contents for administrators](../admin/README.md)

For tada (Think, Architect, Develop, Assure): how to stop what runs, let it go on again, and see why something waits. The limits behind it are in [ADR-0026](../adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md), and [all limits](../limits/README.md) says which one counts when a run waits or ends.

## With the client

You need the role operator, and to resume the role admin.

| Command | What it does |
| --- | --- |
| `tada status` | Shows what is paused and why, where no run begins for [another reason](changes-side-by-side.md) (`HELD`), which runs work, why others wait, and which ones ask a person something |
| `tada interrupt <run id> "why"` | Stops only the agent that works, and keeps what it changed. The run then ends, and a person gets the work item. If the agent does not stop within 2 minutes, tada ends it |
| `tada pause run <run id> "why"` | Lets one run [stop and go on later](../guide/runs.md#pause-and-go-on). It holds no sandbox then. `tada resume run` ends this pause, and the role operator is enough for it |
| `tada takeover <run id> "why"` | Stops one run in the same way, and lets you [go on with its work yourself](../guide/runs.md#take-a-run-over) |
| `tada stop run <run id> "why"` | Ends one run, also one that [waits for a person](../guide/runs.md#answer-a-run) or that somebody has taken over. What they did not hand back stays in their clone |
| `tada stop repository <owner/name> "why"` | Ends the runs of the repository, and pauses it: new runs wait, and no released item begins |
| `tada stop all "why"` | Ends every run, and pauses everything |
| `tada resume repository <owner/name> "why"`, `tada resume all "why"` | Ends that pause. Runs that wait begin, the oldest first, and then released items. A run that was stopped does not go on: start a new one on its work item |

## On the server, without `api` and without a login

For when GitHub, Dex, `api`, Temporal or the worker does not work ([ADR-0019](../adr/0019-dex-for-people-and-own-credentials-for-each-run.md#people)). You need access to the server. Say in the text who you are: tada cannot know it. There is no such way to *approve* anything.

On the pilot (*tried there on 2026-12-26 with one run: no model answered it any more at once, and its sandbox and access to Forgejo were gone after 7 seconds*):

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot ssh platform "docker exec tada-orchestrator-worker-1 orchestrator-worker stop all 'your name, and why'"
```

In a cluster:

```bash
kubectl --namespace tada exec deployment/orchestrator-worker -- orchestrator-worker stop all "your name, and why"
```

In the local stack:

```bash
docker compose --file dev/compose/compose.yaml --profile core --profile app exec orchestrator-worker /tmp/air/service stop all "your name, and why"
```

The other commands are `stop run <id>`, `stop repository <owner/name>`, `resume`, `status`, `limits`, `auto-start`, `patch <run id>` and `attention`, from which the alerts on the pilot are made. The name in the older instructions, `stop-all-runs`, does the same as `stop all`.

**If the container of `orchestrator-worker` does not run,** start the same command in a new container of the same image, with the same network, environment and volumes. In the local stack:

```bash
docker compose --file dev/compose/compose.yaml --profile core --profile app run --rm --no-deps --entrypoint go orchestrator-worker run ./cmd/orchestrator-worker stop all "your name, and why"
```

The command does everything itself and prints when each part was done. If it says that something did not work, the runs are stopped, but do the part that it names by hand, as below.

## Let tada start released items

People [release items](../../internal/backlog/README.md) on the pages. tada starts them by itself only in a repository where an administrator has switched it on, on the server, in the same way as above:

```bash
orchestrator-worker auto-start <owner/name in staging> on "your name, and why"
```

| Argument | |
| --- | --- |
| `on` | Released items begin by themselves |
| `pipeline=` | `bugfix` (the default), for bug fixes only, or `work`, for [all four types](../guide/runs.md#which-pipeline), and with a reviewer where the [review policy](../admin/repositories.md#choose-when-the-reviewer-works) asks for one |
| `mode=` | `live` (the default) or `record`. The data level of the repository must allow it |
| `off` instead of `on` | No released item begins any more. Runs that work go on, and items stay released |

The models are those that are [set for each role](../admin/models.md). The audit log records the switch as `repository.auto_start`. The release page says when it is off. **Each item then costs money without another question,** up to the limits of `orchestrator-worker limits`.

**Before you choose `pipeline=work`:**

- It takes a real model only where an administrator [has allowed it](../admin/repositories.md#a-real-model-in-the-general-pipeline). The command refuses the rest. If the decision is taken back later, no released item begins any more, and the release page says why.
- Set a [model for the reviewer](../admin/models.md) of another family than that of the implementer, if a review can be due.
- It decides which types of work people can release in this repository. **If you go back to `bugfix`,** the releases of all other types end. The command names these items, and a person has to decide about them again.

If a released item does not begin, its page says what blocks it, the release page says what holds up everything, and the log of `orchestrator-worker` has the problem if a start failed.

## What a stop does

| | When |
| --- | --- |
| The run and its running step get the status `stopped`, with your text. The work item goes to `needs_person`. The audit log gets an entry | At once, together or not at all |
| `model-gateway` refuses further calls | With the next call. A call that is under way is finished and paid |
| The sandbox is removed, and with it what the agent changed since the last commit on the branch `run/<run id>` | Within 30 seconds |
| The Forgejo user of the run is blocked | Within 30 seconds |

A change that is finished stays as it is. An open pull request in GitHub stays open.

## When even the command does not work

1. **No model calls:** stop `model-gateway` (`docker compose … stop model-gateway`, or `kubectl … scale deployment/model-gateway --replicas=0`). No agent can cost anything then.
2. **No agents:** stop `orchestrator-worker` in the same way, so that nothing new starts. Then remove the sandboxes: in Docker the containers with the label `tada.sandbox.namespace`, in a cluster the pods in the namespace for sandboxes.
3. **"NOTHING was stopped" after 30 seconds** means that the database does not answer, or that a process holds the row that every stop needs. Stop `orchestrator-worker` and `api`, which releases it, and try again.

Afterwards run `stop all` once more, so that the database agrees and the Forgejo users are blocked.

## What a pause does to promotions

While a repository or everything is paused, tada opens no pull request on GitHub, also not for a change that a person approved. It goes on after the resume. Pull requests that are open stay open, and a person can still merge or close them. To take an approved change back, use `tada reject`.

## When tada paused a repository itself

`tada status`, `tada whoami` and `tada run` show it, with the reason. On the pilot, [a mail](../admin/alerts.md#repositorypaused) tells of it, without the reason in full: that can quote an agent. Elsewhere nobody gets a message, so look there when a run waits. tada pauses a repository when several runs in a row failed. A run whose item was only too hard does not count: its tries were used up, the gates refused the change, or it reached a limit. An unusual cost pauses nothing. It lets the run begin no other try.

1. Read the reason, and the end of the runs that it names.
2. Look at what the last agent left: `orchestrator-worker patch <run id>` on the server prints it.
3. Repair the cause, such as an environment that does not build or a model that does not work. Then `tada resume repository`. Failures from before do not count any more.

## Change a limit

**On the page Limits,** an administrator changes `day-cost`, `planning-cost`, `runs-at-once` and `open-changes`, each up to its ceiling. The audit log keeps who did it, and why.

**On the server,** all of them, and the ceilings. A change takes effect at once; what one run may cost and how long it may take counts for runs that are started later.

```bash
orchestrator-worker limits                                   # shows them
orchestrator-worker limits day-cost=20 "your name, and why"  # changes one or more
orchestrator-worker limits day-cost-ceiling=30 "your name, and why"  # lets the page go up to it
```

A value above its ceiling raises the ceiling too. Lowering a value leaves the ceiling, so lower both if the page must not raise it again. The ceiling is what somebody could spend who takes over `api` or the login of an administrator ([threat T24](../threat-model.md#t24-misuse-of-internal-services)).

`planning-cost` is for questions to a model about the backlog itself, such as [acceptance criteria](../admin/models.md#let-a-model-propose-acceptance-criteria). It is a part of `day-cost`: when it is used up, only these questions stop.

**Lowering a limit is enough here. Raising one may not be:** the cost and time of a run, and the limits of one try, also have a budget in the definitions, and the lower one counts ([ADR-0026](../adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md)). To go above it, raise it in `definitions/` too.

`make bugfix-test RUN=TestStop` tries each stop with an agent that works, with the client and with `api` and the worker down.
