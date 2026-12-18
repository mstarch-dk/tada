# testdata/

`history-v1.json` is the history of a real run in the compose stack; `TestReplay` replays it. Keep it when the workflow changes, and add a new file next to it for the new version:

```bash
make dev-e2e  # prints the workflow id
docker compose -f dev/compose/compose.yaml --profile core run --rm --no-deps \
  --entrypoint temporal temporal-namespace \
  workflow show --address temporal:7233 --workflow-id <id> --output json > internal/hello/testdata/history-v2.json
```
