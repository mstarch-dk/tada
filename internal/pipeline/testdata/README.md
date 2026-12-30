# Recorded histories

Histories of real runs, with which `TestReplay` checks that a changed workflow still understands runs that began before the change. They come from the fixture `go-stockroom` and a fake agent, so they have no secrets and no text of a person.

| File | What happened |
| --- | --- |
| `v1-fix.json` | The first try was good |
| `v1-second-try.json` | The gates refused the first try |
| `v1-never-good.json` | All tries failed, and a person got the run |
| `v2-*.json` | The same three with the workflow `Pipeline` |
| `v2-fix-implement.json` | The workflow `AgentStep` of the first one |
| `v3-*.json` | The same four, with typed artifacts and budgets (`Plan.Typed`) |
| `v4-*.json` | The same four, with the step `ask`, at which they do not wait |
| `v4-waits.json` | A run that waited for a yes to its plan |
| `v5-*.json` | The same as version 4, with `ReviewStep` in the worker |
| `v5-review-passes.json` | The pipeline `work`: the reviewer had no finding |
| `v5-review-blocks-once.json` | A finding blocked the first try, and the second one passed |
| `v5-review-stands.json` | The agent did not accept the finding, which stood after the last try |
| `v5-review-missing.json` | No usable review; `v5-review-missing-review.json` is its workflow `ReviewStep` |
| `v6-review-twice.json` | The tier of the change asked for a second review, and both reviewers had no finding |
| `v7-*.json` | The same as version 5 and 6, with `ReviewDue` before the reviewer (`Flow.OptionalReview`) |
| `v7-review-not-due.json` | The review policy asked for no review |
| `row-passes.json` | The workflow `RowGates`: a state of the prepared row passed. Record it with `RUN=TestRowHistory` |

Those of version 1 are from the workflow `BugFix`, which new runs no longer use.

Keep the old files. After a change of the order, add new ones with the next number:

```bash
make bugfix-test RUN=TestHistory HISTORIES=$PWD/internal/pipeline/testdata HISTORY_VERSION=v7
```

## Texts of the implementer

`implementer-first-try.txt` and `implementer-next-try.txt` are what the agent gets, first made by the code of phase 1, before the prompt came from [its definition](../../../definitions/prompts/implementer.yaml). `TestTaskIsTheSame` compares them. Change them together with the prompt.
