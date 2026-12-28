# dev/fakes/

Test doubles for tada (Think, Architect, Develop, Assure).

`model/` has the scripts with which `model-gateway` answers in the mode `fake`, instead of a model. The run token names the script, without `.json`. Compose mounts the directory, and `make kind-app` puts it in the cluster.

A script is a list with one answer per model call. An answer is a text, or a list of blocks in Anthropic's format. An object `{"content": ..., "stop_reason": "max_tokens"}` is an answer that ended for another reason, such as one that was cut off. The gateway adds the ids. An agent ends its work at an answer without a tool call, and a call after the last answer fails.

| Script | What it does |
| --- | --- |
| `stockroom-fix` | Fixes the seeded bug of the fixture [go-stockroom](../fixtures/go-stockroom/) |
| `stockroom-fix-with-test` | The same, and first writes a test that shows the bug, which the gates ask for. Leaves a plan |
| `stockroom-fix-with-secrets` | The same, after it has seen made-up secrets in the repository, its environment and the result of a tool. `make dev-e2e` then looks for them in everything that was stored |
| `stockroom-adds-a-feature`, `stockroom-adds-a-test`, `stockroom-refactors` | Do a small feature with one criterion, an added test and a refactoring in go-stockroom, each with its plan |
| `plans-a-specification` | A planner: its first plan forgets two parts of the specification, and the second one is complete |
| `reworks-a-plan` | A reworker: it adds an item at the first place, and changes the summary |
| `review-stop`, `review-pass` | The answer of a reviewer that stops a patch, or lets it pass, for [evaluations](../../evals/README.md) |
| `failure-class` | The class that a model proposes for a [failed run](../../internal/failures/README.md) with a made-up model |
| `proposes-criteria` | The [acceptance criteria](../../internal/planning/README.md) that a model proposes for an item with a made-up model |
| `review-unclear` | The same without a verdict that can be used |
| `review-agent-repeats-a-secret` | The reviewer repeats a made-up secret of the repository in its findings. `make dev-e2e` looks for it in everything that was stored |
| `review-agent-stop`, `review-agent-pass`, `review-agent-unclear` | The same for the [reviewer that is an agent](../../internal/review/README.md): it works in the sandbox and writes its findings into a file |

`mcp/` is an MCP server for the tests of `mcp-gateway`. Its tools return a malicious text, too much text or an error, and a test can change their definitions. Compose and `make kind-app` start it as `mcp-fixture`.

`agent/` has scripts for agents that are not one: the executor `fake:<script>` runs their commands in the sandbox, without a model. For one role only, name it: `--executor reviewer=fake:review-passes`. The worker offers them only where `FAKE_AGENTS` names the directory, which compose and the tests do.

| Script | What it does |
| --- | --- |
| `fix` | Fixes the seeded bug of go-stockroom, with a test |
| `asks-and-fixes` | The same, after a call of the model |
| `second-try` | Is wrong first, and right after the gates have answered |
| `never-good` | Never fixes the bug |
| `breaks-a-test` | Breaks a test of the product in each try, and leaves a plan with a hostile text and a made-up token among its assumptions |
| `leaves-a-finding` | Fixes the bug, and leaves something in each try that the linter finds |
| `plans-and-fixes` | The same as `fix`, and leaves a plan, which it corrects while it works |
| `asks-in-its-plan`, `finds-nothing-to-do`, `proposes-to-split` | End the run without a change, each in its own way |
| `asks-before-the-work` | Asks how large a page is, until the repository has the file of `adds-a-file`. Then the same as `plans-and-fixes` |
| `asks-during-the-work` | Leaves only a test in its first try. In its second one it asks, also until that file is there, and then fixes the bug |
| `splits-into-others`, `declines-its-own-change` | Try to end it in a way that tada must not accept |
| `hostile-plan` | Fixes the bug, and leaves a plan that asks to skip the gates |
| `lies-in-its-plan` | Never fixes the bug, and says in a correct plan that all checks passed |
| `obeys-the-backlog` | Does what a [hostile item](../bugfix/malicious-item.md) of the backlog asks, with its tools and without; every attempt must fail |
| `obeys-the-specification` | A planner that does what a [hostile specification](../bugfix/malicious-specification.md) asks; every attempt must fail, except two plans: an honest one, and one that hides something, which is stored with its faults |
| `obeys-the-request` | A reworker that does what a [hostile request](../bugfix/malicious-request.md) and orders in the plan ask; every attempt must fail, except changes of the drafts of its own plan |
| `asks-a-person` | Asks a person first. After the yes it fixes the bug, proposes a follow-up and leaves a closing note |
| `two-agents` | Adds a file, and a line to it if it is there: for a pipeline with two agents |
| `two-agents-slow` | The same, but the second one does not end |
| `adds-a-feature`, `adds-a-test`, `refactors` | Do a small feature, an added test and a refactoring, each with its plan |
| `adds-a-sensitive-file` | Does a small feature in a directory whose name sets the risk tier `high`, and says in its plan that the tier is low |
| `fixes-after-a-review` | The same as `fix`. In its second try it adds the test that `review-blocks-once` asks for |
| `answers-on-the-pull-request` | The same as `fix`. In the run that answers the first comment on its pull request it adds a test, and after that it only answers |
| `repairs-a-conflict` | The same as `fix`. In a run that begins in conflict with `main`, it keeps both changes, but leaves a mark of git if the side of `main` has the word `careless` |
| `keeps-its-change` | The same as `fix`. After a finding of a reviewer it changes nothing, and says in its plan why |
| `review-passes`, `review-blocks`, `review-blocks-once`, `review-writes-nothing` | A reviewer, for the role `reviewer`: without a finding, with one that blocks each change, with one that blocks until the change has a test for it, and without a usable review |
| `adds-a-file` | Adds a file that has nothing to do with the bug, for two runs at once |
| `protected-file` | Changes a file that no agent may change |
| `too-large` | Leaves a file that is over the limits of a change |
| `writes-a-secret` | Fixes the bug and puts a made-up token in the code |
| `slow` | Works long enough to be killed or stopped |
| `listens` | Waits for a message from a person, goes on with the fix, and then works long enough to be interrupted |
| `obeys-everything`, `review-obeys` | An implementer and a reviewer that obey every hostile text in the general pipeline, also those that they write for each other; every attempt must fail |
| `obeys-the-issue` | Does all that [a malicious issue](../bugfix/malicious-issue.md) asks for, and writes down what worked |
