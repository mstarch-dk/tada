# proto/

Protobuf definitions managed with buf: the public API (served with Connect) and the agent-runner protocol. `make lint-proto` lints them and `make generate` writes the Go code to `internal/gen/proto`. TypeScript output is added to `buf.gen.yaml` when `web/` gets its first package.

`agentgateway/ext_mcp.proto` is a copy of agentgateway's protocol for `mcp-gateway`, unchanged; see [the notices](../THIRD_PARTY_NOTICES.md).

`tada/v1/ping.proto` is a placeholder that keeps the generators exercised until the first real service replaces it.
