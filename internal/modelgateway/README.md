# internal/modelgateway/

The only way from a run to a model. The binary is `cmd/model-gateway`. Why it exists: [ADR-0003](../../docs/adr/0003-run-agents-with-the-openhands-agent-server.md), [ADR-0004](../../docs/adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md), [ADR-0017](../../docs/adr/0017-approve-mistral-for-public-and-private-code.md) and threats T07 and T09.

Agents send `POST /v1/messages` in Anthropic's Messages format, whatever the model is. With OpenHands, the model is `anthropic/<name>`, the address is that of the gateway, and the key is the run token.

## What happens to a call

1. **The run token is checked** ([internal/runtoken](../runtoken/runtoken.go), ADR-0019). Any other credential in the request is refused.
2. **The request is read into known fields.** Everything else is refused with a message and never dropped: tools of the provider, images and documents, MCP servers, beta features, streaming.
3. **The database decides,** with the run locked: are run and step active, is the model in the token, does the data level have a route, is there a key, and is there money for the most expensive outcome. That amount counts as spent until the call has ended.
4. **The call is sent** to the fixed address of the route, without following redirects. Rate limits, time-outs and failures of the provider are tried again, three times in all.
5. **The result is recorded** in `model_calls`: tokens, cost, retries and the settings as they were sent. The agent gets an answer that is made from known fields.

A refusal is recorded too, unless the token was not valid.

## Budget

- **An answer is paid for, an attempt is not.** A failed attempt costs nothing here, also if the provider charges for it. The spending limit at the provider is the backstop.
- **The highest cost** is the longest answer that the request allows, and an estimate of the input: one token per 2.5 characters. If that is too low, the last call of a run can go a little over the limit.
- **Near the end, a call can be refused although money is left,** because it could cost more. A lower `max_tokens` helps.
- **If the cost is unknown, the highest cost stays:** after an answer without usage, or when the gateway stops during a call.
- **An agent that hangs up still pays.** The call to the provider goes on.

## Add a provider

Write one file like [hetzner.go](hetzner.go), and change nothing else. It registers the provider with:

- its models: name, highest `max_tokens`, default thinking level
- the routes of each model: address, data levels and prices, with the date of the last check
- how the key is sent, and how requests and answers are translated; [messages.go](messages.go) is for providers with Anthropic's format
- the words in its error when a conversation is too long

An approved provider needs an ADR first. Its key goes in `<provider>.key` in the directory `PROVIDER_KEYS`. Add the provider to `TestProviders`, `TestRefusedRequest`, `TestCanary` and `TestSameRun`.

Prices are in euros without VAT. Anthropic's are in dollars, and [anthropic.go](anthropic.go) converts them with a fixed rate of the ECB. Update the rate with the prices.

## Tests

`make test` uses stand-ins for the providers and no database. `make gateway-test` repeats this and adds the SQL, on a throwaway Postgres. Neither needs a key.

## Not here yet

`fake`, `record` and `replay` (TASK-12.4), the issue of run tokens (TASK-10), daily limits and stop switches (TASK-12.14).
