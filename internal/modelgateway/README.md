# internal/modelgateway/

The only way to a model, for the steps of runs and for [planning](../planning/README.md). The binary is `cmd/model-gateway`. Why it exists: [ADR-0003](../../docs/adr/0003-run-agents-with-the-openhands-agent-server.md), [ADR-0004](../../docs/adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md), [ADR-0017](../../docs/adr/0017-approve-mistral-for-public-and-private-code.md) and threats T07 and T09.

Agents send `POST /v1/messages` in Anthropic's Messages format, whatever the model is. With OpenHands, the model is `anthropic/<name>`, the address is that of the gateway, and the key is the run token.

## What happens to a call

1. **The run token is checked** ([internal/runtoken](../runtoken/runtoken.go), ADR-0019). Any other credential in the request is refused.
2. **The request is read into known fields.** Everything else is refused with a message and never dropped: tools of the provider, images and documents, MCP servers, beta features, streaming.
3. **The database decides,** with the run locked: are run and step active, is the model in the token, does the data level have a route, is there a key, and is there money for the most expensive outcome. That amount counts as spent until the call has ended.
4. **The call is sent** to the fixed address of the route, without following redirects. Rate limits, time-outs and failures of the provider are tried again, three times in all. All attempts together have 10 minutes, and another one begins only while the longest measured answer still fits.
5. **The result is recorded** in `model_calls`: tokens, cost, retries and the settings as they were sent. The agent gets an answer that is made from known fields.

A refusal is recorded too, unless the token was not valid.

## Calls without a run

A token can name planning work instead of a run and a step ([ADR-0050](../../docs/adr/0050-planning-asks-models-without-a-run-with-a-budget-of-its-own.md)). Then the work must be open, and the money is checked against its own limit, that of all planning in 24 hours and that of everything in 24 hours. Pauses and the data level count as for a run. Only the modes `live` and `fake` are allowed. The call is in `model_calls` with `planning_id` in place of `step_id`, and an answer is never given to a second request.

## An agent that asks again

OpenHands hangs up when it has waited too long or its connection breaks, and sends the same request again. The first call goes on, because the provider charges for it anyway. So that the run does not pay twice, the second request gets its answer ([repeat.go](repeat.go)):

- **Only an answer that nobody waits for** is given to another request, and only once. If the agent still waits for the first call, two equal requests are meant, and both are sent.
- **Only within one step,** and only if the request to the provider is the same, byte for byte. The run must still be active.
- **An answer that comes between the two requests** is kept for two minutes. A failure is not kept.
- **In `model_calls`** the second request has the status `refused`, the stop reason `repeated`, no cost, and the id of the first call in its error.
- **This is in memory,** so it does not reach over a restart: an agent that hangs up and asks again after one pays again.

[calltime.go](calltime/calltime.go) has all times that depend on each other, and `TestTimesFit` compares them. A restart waits until the running calls have ended, for at most 12 minutes; the local stack kills the gateway after 10 seconds.

## An answer that was cut off

An answer ends at `max_tokens`, thinking included. It counts as a success with the stop reason `max_tokens`, also when it was the whole conversation that became too long. The page of the run and `tada show` count such answers.

**If it ends within a call of a tool, that call does not run.** Providers leave half of a JSON text there, or an object in which something is missing, and an agent would run the latter. So the gateway replaces the input of the call by the field `tada_cut_off`, whose text says what happened ([cutoff.go](cutoff.go)). No tool has this field: the agent refuses the call, and the model reads why and makes it again in smaller steps. This is in one place for every provider and mode. Calls before it in the same answer are complete and run.

An answer that was cut off without a call of a tool ends the work of the agent, and tada lets the step fail.

## Modes

The run token names the mode of the run. Without one it is `live`.

| Mode | Who answers | Data level `none` | Provider in `model_calls` |
| --- | --- | --- | --- |
| `live` | The provider | Refused | Its name |
| `record` | The provider. Request and answer are stored | Refused | Its name |
| `fake` | A [script](../../dev/fakes/README.md) that the token names | Allowed | `fake` |
| `replay` | The recording of an earlier run that the token names | Allowed | `replay` |

- **Two settings must agree.** The deployment lists the allowed modes in `GATEWAY_MODES`, and without it only `live` is allowed. A run in another mode is refused, and so is a token that names a script or a recording without the matching mode.
- **Nobody can take a fake run for a real one:** its calls have the provider `fake` or `replay`, which no real provider can be called, and the log names the mode of each call. The [promotion](../promotion/README.md) refuses such a run, and one without any call.
- **All checks stay:** run token, active run, model, format and budget. Only the route of the data level and the provider key are not needed.
- **The cost is simulated.** It is what the call would have cost, and counts against the budget of the run, so that limits can be tested. Leave out the providers `fake` and `replay` when you add up real costs.

## Recording

The request is stored before the call is sent, and the answer before the agent gets it. If that fails, the call fails. The objects are in the bucket `recorded-activities`, under `<run>/<step>/<call>/`, and `recorded_activities` points to them. A call that failed has no answer there.

**Secrets are removed first** ([internal/redact](../redact/redact.go)), from the decoded text, so that an escape cannot hide one:

- by value: the run token, and the keys of all providers
- by pattern: private keys, signed tokens (JWT), tokens of GitHub, GitLab, Slack, Google, AWS and Stripe, keys that start with `sk-`, passwords in addresses, `Authorization` headers, and lines such as `DB_PASSWORD=...`

**What this does not catch:** a secret without a known form, such as a Forgejo token or a password in a sentence; one that is encoded (base64) or split over several texts; names and e-mail addresses. The agent itself and the provider still see everything. [ADR-0027](../../docs/adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md#what-redaction-does-not-catch) says what else of a run is stored as it is, who may read a recording, and when it is deleted.

## Replay

**Two requests are the same if they are equal after the secrets are removed, apart from what changes when the same work is done again:**

| Ignored | Not ignored |
| --- | --- |
| Dates and times, also as `ls`, `git` and `date` write them | Model, settings, tools, system prompt |
| Durations, such as `0.012s` | Commit hashes |
| UUIDs | Sizes, counts, ports, process ids |
| Generated names in `/tmp` | All other paths |

The gateway compares a hash of this form, and looks only in the named run, which must be of the same repository. A request that is not found fails with status 400 and is never sent to a provider. The error has the hash.

- **The list is short on purpose** (`volatile` in match.go). If something is missing, a replay fails and shows it. If it had too much, the replay could answer another question. Add to it, and to `TestMatch`, when a replay fails for a reason that does not matter.
- **The ids of tool calls need no rule:** they come from the recorded answers.
- **The same request twice** gets the last answer, because the recorded run went on with that one.
- **A replay gives the stored answer, without its secrets.** If the model itself wrote a secret in a command, the command differs in the replay.
- A change of the agent's version, its prompt or its tools needs a new recording.

## The version of a model

At some providers the model behind a name changes, and their answers still have the old name. OpenScale moves `deepseek/deepseek-v4.1-flash` to each new version by itself. So `model_calls.model_version` says which one it was:

- **From the public list of the provider,** which the gateway reads every 10 minutes ([versions.go](versions.go)). It sends no key and nothing about a run, and asks only providers for which it has a key.
- **Never during a call.** A call in the minutes after a change can get the version before.
- **If the list cannot be read,** the last known version stays, and calls go on. After a restart, and until the list was read, it is empty.
- **Empty** also means that the provider has no such list. For Anthropic, Hetzner and Mistral the name is all that tada knows.

## Budget

- **An answer is paid for, a failed attempt is not,** also if the provider charges for it. The exception is a call that reaches the limit of 10 minutes: it counts with its highest cost. The spending limit at the provider is the backstop.
- **A step can have lower limits than its run,** from the budget of its agent (`steps.cost_limit_microeuro` and `call_limit`). The gateway takes the lower one of each. The stop `over_step_budget` means that this try has spent its share.
- **The highest cost** is the longest answer that the request allows, and an estimate of the input: one token per 2.5 characters. If that is too low, the last call of a run can go a little over the limit.
- **Near the end, a call can be refused although money is left,** because it could cost more. A lower `max_tokens` helps.
- **If the cost is unknown, the highest cost stays:** after an answer without usage, after 10 minutes without an answer, or when the gateway stops during a call.
- **An agent that hangs up still pays.** The call to the provider goes on, and its answer waits [for the same request](#an-agent-that-asks-again).

## Add a provider

Write one file like [hetzner.go](hetzner.go), and change nothing else. It registers the provider with:

- its models: name, highest `max_tokens`, default thinking level
- the routes of each model: address, data levels and prices, with the date of the last check
- how the key is sent, and how requests and answers are translated; [messages.go](messages.go) is for providers with Anthropic's format, and [chat.go](chat.go) has what chat completions have in common
- the words in its error when a conversation is too long
- the list that names the versions of its models, if it has one

**Another model of a provider that is there** is one more entry in its list, and its family in [internal/definition/catalog.go](../definition/catalog.go). The family is that of the maker: GLM from two providers is one family.

**A route without a data level is closed:** no repository can use it, also if there is a key. OpenScale is in this state until [ADR-0048](../../docs/adr/0048-approve-openscale-for-the-level-standard-after-its-answers.md) is accepted. Its approval is `Levels: []string{levelStandard}` at the route.

An approved provider needs an ADR first. Its key goes in `<provider>.key` in the directory `PROVIDER_KEYS`. Add the provider to `TestProviders`, `TestRefusedRequest`, `TestCanary` and `TestSameRun`, and to `cutOff` how it answers when a call of a tool is cut off.

Prices are in euros without VAT. Those of Anthropic and OpenScale are in dollars, and [provider.go](provider.go) converts them with a fixed rate of the ECB. Update the rate with the prices.

## Tests

`make test` uses stand-ins for the providers and no database. `make gateway-test` repeats this and adds the SQL, on a throwaway Postgres. `make agentrun-test` lets OpenHands fix a fixture through the real gateway in the modes fake, record (with a stand-in for Anthropic) and replay, without internet. None of them needs a key.

## Not here yet

A recording stays in the environment that made it; there is no export yet.
