# An agent run in tada (Think, Architect, Develop, Assure)

**How does one agent run start, work, recover and end?** This is one step of the [pipeline](pipeline.md), for example `implementer`. Built are the sandbox, `agent-runner`, OpenHands and a fake agent, `model-gateway`, and the code in `orchestrator-worker` that follows an agent ([internal/agentrun](../../internal/agentrun/README.md)). The [bug-fix flow](../../internal/pipeline/README.md) starts it, gives it the credentials of the run, and pushes its branch; `make agentrun-test` and `make bugfix-test` test it. Its tools go through `agentgateway` and `mcp-gateway` ([internal/mcpgateway](../../internal/mcpgateway/README.md)). The first ones are those of the shared backlog, for `implementer`, `planner` and `reworker`. The pilot does not have them yet. [How to read the diagrams](README.md#how-to-read-them).

## From start to end

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
sequenceDiagram
  autonumber
  participant A as api
  participant S as Stores
  participant W as orchestrator-worker
  participant R as Sandbox
  participant F as forgejo

  A->>S: start: the item, and what the backlog says around it
  W->>S: fix the inputs, read them and the item for the prompt
  W->>F: make the run's branch, user and token
  W->>R: create and prepare, with run tokens
  R->>F: fetch the repository
  R-->>W: versions
  W->>S: manifest
  W->>R: start (id of the step)
  loop while the agent works
    W->>R: read new events
    R-->>W: events
    W->>S: events and position
    W->>R: read the plan now and then
    W->>S: each new version of the plan
  end
  opt a person sends a message, interrupts, pauses or takes over
    A->>S: message, or a request to stop
    S-->>W: read at each round of the loop
    W->>R: message or interrupt
    W->>S: message delivered
  end
  W->>R: ask for the result
  R-->>W: reason, patch, plan
  W->>S: artifacts diff and plan, patch, outcome
  W->>R: remove
  W->>F: take access from the run's user, block it
  W->>F: push the patch to the run's branch
```

Inside the sandbox, `agent-runner` is the main process. It starts the server of OpenHands and prepares the workspace: the commit, and the context files from `main` of the product instead of those of the branch. "Stores" are Postgres and object storage; events and the new position are stored in one transaction. The loop ends when the agent is finished, interrupted, over a limit or has failed. `api` cannot reach a sandbox, so it only stores what a person tells an agent (`run_messages`) and the request to stop. The worker gives the agent the messages in their order and marks them delivered; an agent that has ended or was told to stop gets none. **After a pause or a [takeover](pipeline.md#when-a-person-takes-a-run-over) the same happens, and the run does not end:** the worker pushes the patch so far to the branch of the run, and a later agent goes on with it ([pipeline.md](pipeline.md#when-a-person-pauses-a-run)). A message counts as steering, so its sender may not approve the change while somebody else could ([ADR-0019](../adr/0019-dex-for-people-and-own-credentials-for-each-run.md)).

**What an agent knows at the start.** When a run begins, `api` or, for a released item, `orchestrator-worker` stores a text with the item, its criteria, its parent, the results of the items that blocked it, the numbers and titles of the other items that it is linked to, the answers to its requests and questions, and what became of earlier runs of the item. The agent can read the linked items with its tools, and follow their links to earlier notes. Every step of every try gets this same text, inside one mark that says it is data; later changes of the backlog do not reach it. Only what a person answers to [a run that waits](pipeline.md#when-a-run-waits-for-a-person) comes later, as an input of its own with its own mark. A closing note of an earlier agent is part of the results only after a person approved its change or merged a pull request that showed the note, and it is marked as a claim that nobody has checked ([what agents may write](../../internal/backlog/README.md#what-agents-may-write)).

**About earlier runs** it gets fixed sentences of tada: how the last one ended, which gates failed at its last checks, and that a finding of the reviewer stood. The only free text is the reason of the person who last rejected a change of the item in tada. It is marked if the item had another text then, and stays out where agents may read only public items. For a pull request that was closed on GitHub, it gets only that. No text of an agent and no output of a check arrives, because an earlier run can have been misled ([ADR-0038](../adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md#what-tadas-agents-get)). The page of the release shows this text ([earlier.go](../../internal/backlog/earlier.go)).

## While the agent works

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
sequenceDiagram
  autonumber
  participant O as OpenHands
  participant M as model-gateway
  participant T as agentgateway
  participant P as mcp-gateway
  participant B as backlog-tools

  O->>M: model call
  Note over M: checks token, run, model,<br/>data level, budget
  Note over M: asks the provider, or the<br/>script or recording of the run
  Note over M: replaces a tool call that<br/>the limit of the answer cut off
  M-->>O: answer
  O->>T: tool call, such as backlog_read
  Note over T: checks token and allowlist
  T->>P: allowed?
  Note over P: checks run, allowlist, approved<br/>definition, arguments and limits,<br/>writes tool_calls
  P-->>T: yes or no, with the id of the call
  T->>B: call, with run, step and repository from the token
  Note over B: checks its key and the run,<br/>uses only this repository
  B-->>T: result
  T->>P: result, with the id
  Note over P: cuts a long result and says so
  P-->>T: checked result
  Note over T: passes on only this, no error,<br/>notification or request of a server
  T-->>O: result
```

`model-gateway` holds back the highest cost of the call from the budget before it sends it, adds the provider key, and records the call, its real cost and the settings as they were sent. It refuses what it does not know, such as tools that run at the provider; [its README](../../internal/modelgateway/README.md) has the details.

The run token names one of four modes: `live`; `record`, which also stores the redacted request and answer in object storage; `fake`, where a script answers; and `replay`, where the recording of an earlier run answers. The last two reach no provider. The deployment must allow the mode too. `mcp-gateway` records its decision before the call is passed on. It limits the size of a result, tells the agent if it gets only the beginning, and marks a result that a stranger can have written; [its README](../../internal/mcpgateway/README.md) has the details. `backlog-tools` finds only released and finished items of the repository of the run, and no drafts or notes that nobody approved ([its README](../../internal/backlogtools/README.md)).

## What to know

- **`SandboxProvider`** creates and removes the sandbox. It is part of `orchestrator-worker`, with one implementation for Docker, and one for Kubernetes, which the pilot does not use. Both are [built](../../internal/sandbox/README.md). A run names the services it needs, and cannot choose an address.
- **The sandbox starts from a snapshot** of the repository's environment, made by `env-builder` from its default branch. The run unpacks its own copy of the dependencies, so it cannot change what a later run gets ([internal/environment](../../internal/environment/README.md)).
- **The worker reaches the agent through `SandboxProvider`,** which runs `agent-runner` in the sandbox, and that sends the request to the server of OpenHands. With Docker this is `docker exec`, and the sandbox opens no port. Requests go through standard input, because others can see the arguments of a command.
- **The worker has no Docker socket.** Locally it reaches the daemon through [`docker-proxy`](../../internal/dockerproxy/README.md), which reads every request and refuses, for example, a privileged container.
- **tada judges the end itself.** An agent that says it has finished has failed if it changed nothing and its plan does not say why, or if the last answer of the model was cut off. `model-gateway` knows the latter; OpenHands does not report it. If an earlier answer ended within a tool call, that call does not run, and the agent is told so.
- **A planner or a reworker leaves no change.** Its result is the drafts that it stored with the tools for plans, and what it changed in the sandbox is thrown away.
- **A reviewer gets less than an implementer.** Its sandbox has the version before the change as the only commit, the change as a file, and `model-gateway` as the only service. It gets no Forgejo token. Its result is a file with findings, which the worker checks and stores as the artifact `review-findings`; what it changes in the checkout is thrown away ([internal/review](../../internal/review/README.md), [ADR-0037](../adr/0037-the-independent-reviewer-is-an-agent-on-the-code-before-the-change.md)). Only `tada eval` runs it so far.
- **Events are claims, not evidence.** The agent can change its own history. Cost and model calls come from `model-gateway`, and gates judge the result.
- **The sandbox holds only credentials of its run:** a signed token per service (models, artifacts and tools) and a Forgejo token for one repository, which can push only to the branch `run/<run id>`, and for a planner or a reworker can only read. `orchestrator-worker` issues them all ([`internal/runcreds`](../../internal/runcreds/runcreds.go)). Today, the tokens for models and for tools reach the sandbox: no service serves artifacts yet. An agent without tools gets no token for them.
- **A step reads only its inputs.** When it begins, tada fixes which artifacts it gets: the newest of each kind that its definition names. A step that reads something untrusted marks what it writes as untrusted too. [`internal/artifact`](../../internal/artifact/README.md) does this ([ADR-0033](../adr/0033-a-step-gets-its-inputs-when-it-begins.md)); see [below](#what-steps-hand-to-each-other). A run hands over the change (`diff`), the plan of its agent (`plan`) and the results of its gates (`gate-results`) this way, and the prompt has the text of the inputs.
- **They end with the run.** Services refuse the tokens of a run that is not active. The run's Forgejo user loses the repository, which also ends a push that is under way, and is blocked. A check every 15 seconds does this for users that a crash left behind, and deletes the users of deleted runs ([ADR-0019](../adr/0019-dex-for-people-and-own-credentials-for-each-run.md)).
- **The branches go with the run,** 180 days after its last use: see [below](#when-the-run-is-deleted).
- **After a [wait for a person](pipeline.md#when-a-run-waits-for-a-person), a run gets new ones:** another Forgejo user, with the same branch. While it waits it has none, and nobody but tada can push to the branch.
- **Tools built into the agent,** such as the shell and the editor, do not pass a gateway.

## When something fails

| What happens | What tada does |
| --- | --- |
| The worker stops or a step is retried | Starting the same run id again attaches to the running agent. The id of the step is the id of the sandbox, so there is never a second one |
| The connection is lost | Reading continues from the last stored position |
| The change is above 20 MB | The largest files stay behind. The rest is kept as a patch, the reason names what is missing, and a person gets the work item |
| The sandbox is lost | The attempt ends as `sandbox_lost` and is never repeated under the same id. A new attempt is a new step in a new sandbox, from the last pushed commit |
| The agent changes its own history | The attempt fails. Events are not read again from the start |
| The time of the try or of the whole run is over, or the agent has shown no progress for 20 minutes | The agent is interrupted, and the attempt ends as `over_limit`. What it changed is kept, also when it does not listen. A person gets the work item ([ADR-0026](../adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md)) |
| The step has spent the budget of its agent | `model-gateway` refuses its calls, and the attempt ends as `over_limit`. The budget of the run can have money left |
| The agent makes more calls than its limit on steps | It stops itself. If it does not, `model-gateway` refuses its calls after a quarter more |
| A person stops the run, its repository or everything | The database says so first, so `model-gateway` refuses the next call. The worker, or the command on the server without it, removes the sandbox and blocks the Forgejo user within 30 seconds ([runbook](../runbooks/stop-runs.md)) |
| Nothing of a run shows a sign of life for 90 minutes | The worker ends the run, and a person gets the work item |
| The sandbox reaches its limit on processes or memory | gVisor ends the sandbox. `SandboxProvider` says which limit it was, and the run reports that instead of a failure of the agent |
| A new sandbox does not fit into the memory of the server beside the others | It waits until one of them is removed, for at most an hour. One that can never fit goes to a person at once |
| The server has no memory left | The kernel ends the sandbox. The attempt ends as `sandbox_lost` and says that it was the server, and a new attempt follows |
| The worker stops and never comes back to a run | A check every 15 seconds removes sandboxes of runs that are not active or past their lifetime. While the end-to-end tests run, this check and the one for users run every 2 seconds (`CLEAN_UP_INTERVAL`), so that the tests do not wait |
| The provider is busy or does not answer | `model-gateway` tries up to three times, within 10 minutes for the whole call. A failure costs nothing; a call that reaches the 10 minutes counts with its highest cost, because the provider may charge for it |
| OpenHands gives up on a model call and asks again | It waits 12 minutes, longer than a call may take, so this needs a lost connection. The first call goes on, because it is paid for, and the second request gets its answer |
| `model-gateway` is restarted during a call | It takes no new calls, and ends when the running ones have their answer. A call that is lost in a crash counts with its highest cost |
| In replay, a request was not recorded | The call fails, and nothing is sent |
| The budget does not allow the next model call | The call is refused, and nothing is sent |
| `mcp-gateway` does not answer | The tool call is refused |
| A tool server answers with an error of the protocol or of HTTP | The agent gets a text of tada with the number of the error, and none of the words of the server. The call stays `pending` in `tool_calls` |
| `agentgateway` does not answer when the agent starts | OpenHands works without the tools |
| The environment has no `agentgateway` | The agent works without tools, and the worker says so in its log |
| The agent needs information | The run ends with its question. If it may wait, it does so without a sandbox, see [pipeline.md](pipeline.md#when-a-run-waits-for-a-person) |

Sources: plan sections [7](../../plans/01-platform-plan-v3.md#7-execution-environments-and-sandboxing), 8 and 12, [ADR-0003](../adr/0003-run-agents-with-the-openhands-agent-server.md), [ADR-0005](../adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md), [ADR-0015](../adr/0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md).

## What steps hand to each other

Built and tested. The steps of a run use it for `diff`, `plan`, `gate-results` and `review-findings`, and `tada eval` for the reviewer.

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
sequenceDiagram
  autonumber
  participant W as orchestrator-worker
  participant P as Postgres
  participant O as Object storage

  W->>P: begin the step, with the inputs of its definition
  Note over P: keeps the newest artifact of each kind,<br/>and whether the step is untrusted
  P-->>W: references
  W->>P: may this step of this run read it?
  W->>O: read, and compare the hash
  Note over W: the step does its work
  W->>W: check the output against its schema
  W->>O: content, under its hash
  W->>P: artifact, with the mark of the step
```

Nothing changes an artifact later, and a step writes one of each kind. A sandbox could ask the same question with its run token, but no service offers that yet.

## When the run is deleted

```mermaid
%%{init: {"theme":"base","look":"classic","themeVariables":{"fontFamily":"arial","fontSize":"15px","primaryColor":"#e3edfb","primaryTextColor":"#1f2a3a","primaryBorderColor":"#4a7fc1","lineColor":"#7a8699","textColor":"#1f2a3a","titleColor":"#1f2a3a","clusterBkg":"#f6f8fb","clusterBorder":"#c3ccd8","edgeLabelBackground":"#eef1f5","signalColor":"#7a8699","signalTextColor":"#738298","loopTextColor":"#738298","actorLineColor":"#a9b3c1","labelBoxBkgColor":"#eef1f5","labelBoxBorderColor":"#c3ccd8","labelTextColor":"#1f2a3a","sequenceNumberColor":"#ffffff","noteBkgColor":"#fff3d6","noteBorderColor":"#d19a1d","noteTextColor":"#1f2a3a"},"flowchart":{"curve":"basis","nodeSpacing":40,"rankSpacing":50}}}%%
sequenceDiagram
  autonumber
  participant S as Postgres
  participant W as orchestrator-worker
  participant F as forgejo

  W->>S: delete the run, which writes run.deleted
  W->>F: branches run/… and conflict/…
  W->>S: which of their runs are deleted?
  S-->>W: those with run.deleted and no row
  W->>F: delete their pull requests and the rules of the runs
  W->>S: lock the repository
  W->>F: can anybody whom ** restrains write?
  alt nobody
    W->>F: delete the rule **
    W->>F: delete the branches
    W->>S: branch.deleted for each
    W->>F: put ** back
  else somebody, such as an active run
    Note over W: wait for the next round
  end
  W->>S: unlock
```

[ADR-0029](../adr/0029-delete-the-branches-of-deleted-runs-while-no-run-can-write.md) explains it. Forgejo deletes no branch that a rule matches, and the rule `**` matches all, so it goes away for a moment. **No run can write in that moment:** the worker checks every user first, and a run gets its access only under the same lock, after it has put `**` back if a crash left it away. Forgejo's nightly `git gc` removes the commits at most about 15 days later.
