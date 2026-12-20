# dev/fakes/

Test doubles for tada (Think, Architect, Develop, Assure).

`model/` has the scripts with which `model-gateway` answers in the mode `fake`, instead of a model. The run token names the script, without `.json`. Compose mounts the directory, and `make kind-app` puts it in the cluster.

A script is a list with one answer per model call. An answer is a text, or a list of blocks in Anthropic's format. An object `{"content": ..., "stop_reason": "max_tokens"}` is an answer that ended for another reason, such as one that was cut off. The gateway adds the ids. An agent ends its work at an answer without a tool call, and a call after the last answer fails.

| Script | What it does |
| --- | --- |
| `stockroom-fix` | Fixes the seeded bug of the fixture [go-stockroom](../fixtures/go-stockroom/) |
