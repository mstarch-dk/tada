# An agent run in tada (Think, Architect, Develop, Assure)

**How does one agent run start, work, recover and end?** This is one step of the [pipeline](pipeline.md), for example `implementer`. Nothing here is built yet. [How to read the diagrams](README.md#how-to-read-them).

```mermaid
sequenceDiagram
  autonumber
  participant W as orchestrator-worker
  participant S as Store (Postgres, objects)
  box Sandbox, one per run
    participant R as agent-runner
    participant O as OpenHands
  end
  participant F as forgejo
  participant M as model-gateway
  participant T as agentgateway
  participant P as mcp-gateway

  W->>R: create sandbox, prepare (files, run tokens, gateway addresses)
  R->>F: fetch the repository
  W->>R: start (run id)
  R->>O: start the agent
  loop until finished, interrupted, over a limit or failed
    O->>M: model call with model token
    M->>M: check token, budget and data level, add provider key
    M->>S: record call and cost
    M-->>O: answer
    opt tool call, from phase 2
      O->>T: tool call with tool token
      T->>P: allowed? (no answer means no)
      P->>S: record decision
      P-->>T: yes or no
      T-->>O: result, checked by mcp-gateway
    end
    W->>R: read events from the last position
    R-->>W: events
    W->>S: store events and position in one transaction
  end
  opt a person steers
    W->>R: send a message or an interrupt
  end
  O->>F: push to the branch of the run
  W->>R: ask for the result
  R-->>W: why it stopped, artifacts, versions
  W->>S: store artifacts and run manifest
  W->>R: remove sandbox
  Note over W: gates decide whether the work is right
```

## What to know

- **`SandboxProvider`** creates and removes the sandbox. It is part of `orchestrator-worker`, with one implementation for Docker and one for Kubernetes.
- **Events are claims, not evidence.** The agent can change its own history. Cost and model calls come from `model-gateway`, and gates judge the result.
- **The sandbox holds only run tokens:** one for models and, from phase 2, a separate one for tools. It never opens a pull request.
- **Tools built into the agent,** such as the shell and the editor, do not pass a gateway.

## When something fails

| What happens | What tada does |
| --- | --- |
| The worker stops or a step is retried | Starting the same run id again attaches to the running agent |
| The connection is lost | Reading continues from the last stored position |
| The sandbox is lost | A new attempt in a new sandbox, from the last pushed commit |
| `mcp-gateway` does not answer | The tool call is refused |
| The agent needs information | The run waits without a sandbox, see [pipeline.md](pipeline.md#work-item-states) |

**Not decided yet:** how the worker reaches the agent server in its isolated network (ADR-0005), who issues run tokens (TASK-1.24), and how a request and its result are matched in `tool_calls` (ADR-0015).

Sources: plan sections [7](../../plans/01-platform-plan-v3.md#7-execution-environments-and-sandboxing), 8 and 12, [ADR-0003](../adr/0003-run-agents-with-the-openhands-agent-server.md), [ADR-0005](../adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md), [ADR-0015](../adr/0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md).
