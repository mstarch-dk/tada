# cmd/

One directory per binary; each holds only a little code that wires packages from `internal/`. `tada` also has its commands here.

Planned binaries (plan v3 section 1): `api`, `orchestrator-worker`, `agent-runner`, `model-gateway`, `forwarder`, `sandbox-launcher`, `docker-proxy`, `mcp-gateway`, `backlog-tools`, `integrations`, `env-builder` and the `tada` CLI. `agent-runner`, `api`, `audit-copier`, `backlog-tools`, `docker-proxy`, `env-builder`, `forwarder`, `integrations`, `mcp-gateway`, `model-gateway`, `orchestrator-worker`, `protection`, `sandbox-launcher` and `tada` exist so far; the others are added by the tasks that need them.
