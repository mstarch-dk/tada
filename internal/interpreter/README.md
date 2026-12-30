# internal/interpreter

Does the steps of a pipeline definition in their order, inside a Temporal workflow of tada (Think, Architect, Develop, Assure). Why it is built this way is in [ADR-0032](../../docs/adr/0032-a-new-workflow-runs-pipelines-and-its-history-keeps-the-definition.md), and the language in [ADR-0030](../../docs/adr/0030-a-small-definition-language.md).

It knows only the order. What a step does is a `Handler` for its kind; [internal/pipeline](../pipeline/README.md) has those of the bug-fix flow.

| Kind | The interpreter | The handler |
| --- | --- | --- |
| `agent`, `gate`, `human_approval`, `promote` | Calls the handler once | Does the work. `Again` ends the round, `End` the pipeline |
| `loop_until` | Begins the next round after `Again`, at most `max_rounds`, and the same round after `Restart` | None |
| `await_input` | After `Again`, calls the agent before it again and then asks again, at most `max_rounds` | Waits for answers. `Continue` if there was nothing to wait for. After the last round the handler has to end the run or go on |
| `pr_followup` | Does its steps after `Continue`, and then asks again, at most `max_rounds` | Waits for feedback. `End` when the pull request is closed. [internal/pipeline](../pipeline/README.md#a-follow-up-on-a-pull-request) does not use it: it does the steps inside in a run of their own |

`Again` outside a `loop_until`, or after the last round, becomes a `Problem`: a person takes over.

**`Restart` is for work that somebody else has changed.** The round begins again and does not count. After a loop, for example from an approval, it leads back into the last round of the loop before. `Exhausted` is asked after the last round, and can let it begin again too.

## What to know

- **Handlers run in the workflow,** so they must be deterministic: no clock, no random numbers, and no loop over a map.
- **It never sees contents.** What steps hand to each other are artifacts in the database, and the handlers do not pass them on ([ADR-0032](../../docs/adr/0032-a-new-workflow-runs-pipelines-and-its-history-keeps-the-definition.md)).
- **It continues as new only at the start of a round,** after `Rounds` rounds in one execution. `Run` then returns a `Position`, and the caller starts the next execution with it and its own state.
- **A change of the order of calls can break runs under way.** `TestReplay` in `internal/pipeline` finds out.

## Add a kind of step

1. Write its handler, and name it in `interpret` in [pipeline.go](../pipeline/pipeline.go).
2. Allow the kind in `supported` in the same file.
3. Record new histories: [testdata](../pipeline/testdata/README.md).

```bash
go test ./internal/interpreter
```
