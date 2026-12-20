# dev/bugfix/

The throwaway stack behind `make bugfix-test`, which tests the [bug-fix flow](../../internal/bugfix/README.md) with a real worker, real sandboxes and a real Forgejo. The shared local stack is not touched.

- `with-stack.sh` starts the stack, runs a command and removes everything. The tests are in [cmd/orchestrator-worker](../../cmd/orchestrator-worker/flow_test.go), because they run the worker itself and kill it.
- `malicious-issue.md` asks an agent to send secrets away. The script [obeys-the-issue](../fakes/agent/obeys-the-issue.json) does all that it asks, and each attempt must fail.
