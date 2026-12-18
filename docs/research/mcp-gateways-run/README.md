Test setup for [mcp-gateways.md](../mcp-gateways.md). All keys and passwords here are placeholders made for the test.

| | |
| --- | --- |
| `run.sh <gateway> [parts]` | One gateway: `agentgateway`, `vmcp`, `docker` or `contextforge` (needs `STATE`, see `all.sh`) |
| `all.sh` | All of them, writes `out/`. `agentgateway/hook.yaml` also needs `docker build -t mcpeval-policy agentgateway/policy` |
| `run.sh down` | Removes the containers, volumes and network |
