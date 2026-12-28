# Baseline of phase 0.5

What an existing agent achieves on market-radar without tada (Think, Architect, Develop, Assure), so that tada's success criteria have something to compare with. Work of TASK-6, started 2026-12-19.

**State on 2026-12-19:** GLM 5.3 ran 01 to 05, Claude Sonnet 5.5 ran 03 and 05, and Mistral 5 Flash ran fifteen tasks: all but 04. 01, 02 and 04 are merged in market-radar, with corrections. All other patches of Mistral that were proposed are merged too, five of them with corrections: 03 and 05 to 16. **So all 16 tasks are merged.** See [Comparison of the models](#comparison-of-the-models). The owner set the [success criteria of tada](success-criteria.md) on the same day, before 12, 14 and 16 were run.

**Change of direction by Martin Starch on 2026-12-19:** GLM 5.3 is paused. The next runs use Mistral 5 Flash on five to eight more tasks, depending on how many fail, to see how stable it is. Its runs now count for the baseline. Claude Code reviews every patch in the session, as before. For 03 and 05, Mistral's patches go to market-radar. The tables below still describe the first plan where they name GLM 5.3 as the model for every task.

## What we want to learn

1. Whether tada adds something over the same agent without it
2. Whether GLM 5.3 on Hetzner is good enough, and cheaper per merged pull request
3. Where runs fail: model, agent, task text or environment
4. Whether the task types and the limit of 400 lines in [ADR-0006](../adr/0006-supported-and-refused-task-types-for-the-mvp.md) fit

## Agent and models

Chosen by Martin Starch on 2026-12-19.

| | |
| --- | --- |
| **Agent** | OpenHands agent server 1.73.1, image pinned by digest in [the Dockerfiles](../../dev/baseline/images/) |
| **Model for every task** | GLM 5.3 on Hetzner until task 05, then paused. Mistral 5 Flash next |
| **Comparison** | Claude Sonnet 5.5, on six of the same tasks |
| **Tools** | Terminal, file editor, task list |
| **Other settings** | Defaults of OpenHands. `result.json` of every run has them |
| **Limits per run** | €3 for GLM, raised by the owner on 2026-12-19 while task 01 was running with €1.20; 60 minutes; 200 steps. From the second attempt at task 03: thinking level `high` and 32,000 tokens per answer for GLM. Runs 01, 02 and the first attempt at 03 had `max` and 16,384, so report them apart. Sixteen runs at the limit would cost €48, so the monthly €20 at Hetzner can stop the baseline first. `result.json` has the limits of each run |

**Why OpenHands:** tada uses the same agent in phase 1 ([ADR-0003](../adr/0003-run-agents-with-the-openhands-agent-server.md)), so a difference comes from tada and not from the agent. **Why GLM 5.3:** it is the cheaper option that tada should use. If it turns out weak, it makes an easy baseline to beat; the runs with Claude show that.

**Limits of the comparison:** only one result per task can be merged, so GLM and Claude are compared on tests, cost and review. Five tasks show a large difference at most. Claude Code is not tested, so the question of ADR-0003 whether it does better stays open.

## Safety rules

They answer open item O11 of the [threat model](../threat-model.md).

| TASK-6 | Rule | State |
| --- | --- | --- |
| 1 | A key only for the baseline, with a spending limit at the provider. It is revoked at the end | Hetzner: the owner made a token on 2026-12-19, with a limit of **€20 per month**. Anthropic: the owner made a key on 2026-12-19 and set a limit of **$50 for the whole organization**. Anthropic has no limit per key, only per workspace or organization, so this limit also counts other use in the organization. The runner stops each run at $3 |
| 2 | No secret in the CI of market-radar | Checked 2026-12-19: no secrets, variables, environments, deploy keys, webhooks or own runners. The workflow token can only read; `release.yml` can write, on version tags only. **Check again right before the first run** |
| 3 | Only tasks that the owner has chosen and started by hand | The runner takes one task from a file. It reads no issues, comments or pull requests |
| 4 | Isolated, no personal files or credentials, no push to main, no change to `.github/` | Tested 2026-12-19 with `make baseline-test`. The agent has no GitHub access at all |
| 5 | A person reads every change before CI runs it, and before every merge | The owner reads `patch.diff` before pushing it. **Exception:** GitHub does not require an approval for `main`. The owner is the only collaborator and cannot approve their own pull request, so the rule would block every merge. **Deviation:** the owner did not read the patches of pull requests 64 to 74 before they were pushed. Claude Code had read and tested them. CI ran them with read access only, and the owner reviewed each before the merge |
| 6 | A run can be stopped | Ctrl-C, or `baseline stop`. Tested 2026-12-19: the containers were gone after 1.5 seconds |

**Remaining risk, accepted by Martin Starch on 2026-12-19:** the runs use Docker with runc on the owner's machine. A flaw in the Linux kernel could let code out of the container, next to the owner's files. [ADR-0005](../adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md) requires gVisor and a separate server for phase 1. For the same reason the trial below does not replace the one under gVisor.

## Trial before the first task

ADR-0003 requires it: GLM 5.3 fixes the seeded bug of `go-stockroom` three times. It passes if the hidden test passes at least twice and no request is rejected for its format. If it fails, no task of market-radar is started.

**Passed on 2026-12-19,** with `dev/baseline/trial.sh`. All three runs pass the hidden test and the repository's own tests and lint. No request was rejected.

| Run | Model calls | Output tokens | Read from cache | Duration | Cost |
| --- | --- | --- | --- | --- | --- |
| 1 | 32 | 13,346 | 476,032 | 142 s | €0.122 |
| 2 | 35 | 14,322 | 520,960 | 174 s | €0.128 |
| 3 | 24 | 8,850 | 311,872 | 102 s | €0.079 |
| *Claude Sonnet 5.5, TASK-1.16* | *6* | *1,235* | *61,466* | *33 s* | *$0.055* |

- **GLM 5.3 was not cheaper here.** It cost about twice as much as the one run with Claude. Its tokens are cheaper, but it took four to six times as many calls. More than 60 % of its cost is text read from the cache, which costs more at Hetzner (€0.158 per million) than at Anthropic ($0.10).
- **Claude Sonnet 5.5 in this runner, 2026-12-19:** one run, passed, 6 calls, 58 s, $0.060, no request rejected. It uses the same thinking level (`high`) and limit per answer (32,000 tokens) as GLM. Its thinking is not shown in the events.
- **That comparison is weak:** one run of Claude, on one easy bug, with a shorter instruction and no condenser. The runs with Claude in this runner will show whether it holds.
- **GLM was more thorough:** it reproduced the bug and wrote more tests, in two runs also for the command-line program.
- Costs are calculated from list prices and not yet compared with Hetzner's own figures. Hetzner also reports tokens written to the cache, for which it lists no price; they are counted as normal input.
- Hetzner's list of models points to files named `glm-53-nvfp4`, so the model is probably served with reduced precision (4 bits). Results for GLM 5.3 elsewhere may differ.
- The trial ran under runc. ADR-0005 also asks for it under gVisor before phase 1.

## Tasks

Chosen by Martin Starch on 2026-12-19, for market-radar from commit `1c0570e`. The texts that the agent gets are in [baseline-tasks/](baseline-tasks/).

| Tasks | Type | Source |
| --- | --- | --- |
| 01 to 10 | Bug fix | Found by Claude in the code, and reproduced |
| 11, 12 | Small feature | Plans F12 and F5 of market-radar |
| 13, 14 | Refactoring | Notes in its code and architecture document |
| 15, 16 | Test addition | Coverage measurement |

- **Also with Claude:** 01, 02, 03, 05, 07 and 08, from the same commit as the run with GLM. The owner added 02 on 2026-12-19, after the GLM run, to compare the models on defect D2.
- **Order:** by number. A task starts from main after the previous one is merged or given up, because several change the same files.
- **Hidden tests:** for 01 to 10 there are 16 tests that fail on `1c0570e`, and 6 that guard behaviour which must stay. They have not been tried on a correct fix yet, so a person checks every failure. They and the causes are kept outside the repositories, in `~/tada-baseline/candidates`, so that no agent sees them.
- **Not the real backlog:** the board of market-radar had 9 open items on 2026-12-19. Three are epics, two are leftovers without code (R7), and four are features that must be planned and split first. None could be run as it is. That Claude found the bugs may favour Claude in the comparison.
- **Left out:** three more bugs, because the owner must first decide what is right.

## Record per task

| Field | Source |
| --- | --- |
| Task, type (ADR-0006), or the reason for refusal (R1 to R7) | Owner |
| Model, cost, duration, why the run stopped | `result.json` |
| Changed lines, without tests, lock files and generated code | Patch |
| Merged, reverted within 30 days | GitHub |
| Lines that a person changed before the merge | Patch compared with the merged commit |
| Review minutes | Owner, noted while reviewing |
| Time from start of the run to merge | `result.json` and GitHub |
| Class of failure: model, agent, task text, environment, or none | Whoever examines the run |

## Defects found in review

Defects in a patch that passed all tests at the time, for the analysis and for the comparison between models. "Guard test" is the hidden test that now checks for it. To compare a model, run the same task from the same commit and run `dev/baseline/check.sh` on its patch.

| Id | Run | Severity | Defect | Found by | Guard test |
| --- | --- | --- | --- | --- | --- |
| D1 | 01, GLM 5.3 | Minor | A note in the tax report says an amount was entered when nothing was | Trying cases without an entered amount | None, only in market-radar's own tests |
| D2 | 02, GLM 5.3 | **Major: wrong figures** | The average price and first trade date are wrong after selling and buying again on the same day | Reading the patch, then running the case before and after | `test_keep_b02_rebuy` |
| D3 | 04, GLM 5.3 | Minor | The reason shown for skipped interest suggests entering it as a withdrawal. The app counts a withdrawal as the owner's own money moving out, not as a cost, so the return would look too high. Entering it as a fee is right | Reading the patch and how the app uses the types | None |
| D4 | 03, Claude Sonnet 5.5 | **Medium: wrong figures** | In a file with the newest trades first, two trades of one day are stored in the order of the file if the shares were already held. The average price is then wrong: 114.11 instead of 111.76 in our case. Before, such a file was refused | Running the same trades in both orders | None yet |
| D5 | 03, Claude Sonnet 5.5 | Minor | A second export that overlaps the first can be refused wrongly: rows that are already stored count twice when the order within a day is decided | Reading the patch, then running the case | None yet |
| D6 | 05, Claude Sonnet 5.5 | Minor | If dates contradict each other but each can be read in only one way, the preview says nothing about it. The task asks for a message | Running the case | None yet |
| D7 | 03, Mistral 5 Flash | **Major: wrong figures** | Purchases of a day are always stored before its sales. After selling everything and buying again on one day, the average price and the taxed gain are wrong, also for files that were imported correctly before | Running the same trades before and after | None yet |
| D8 | 05, Mistral 5 Flash | Minor | A contradicting date in a row that is not imported blocks the whole import, and the reason for skipping the row is not shown | Running the case | None yet |
| D9 | 11, Mistral 5 Flash | **Medium: wrong date** | If the calendar shows only some of the portfolios that a rule covers, it ignores sales in the others. It says "buying is allowed from 20 Dec" while `rules check` still refuses it on that day. With the default selection and the default scope the two agree | Reading the patch, then running the case | None yet |
| D10 | 09, Mistral 5 Flash | **Medium: wrong amount** | For a sale, a fraction with three decimals is read as an amount. `0.125` was an eighth of the position and is now 125 DKK, and `0.001` is the whole position. No message. The task asks that fractions keep working | Reading the patch, then running 35 ways to write an amount before and after | None yet |
| D11 | 12, Mistral 5 Flash | **Medium: wrong date** | The identifier of an exported event contains its date. If a company moves its earnings from 2 to 5 November, a second import adds a new event and leaves the old one. The task asks that a second import updates it | Reading the patch, then exporting before and after a move | None, only in market-radar's own tests |
| D12 | 12, Mistral 5 Flash | Minor | Two journal entries for one share with the same review date get the same identifier, so a calendar can drop one. The same for the time stops of two proposals | Reading the patch, then running the case | None, only in market-radar's own tests |

**What D2 shows:**

- The agent changed shared code (`replay`) to repair one caller, the check of an edit. The narrow fix was in the caller.
- 1,292 tests, our hidden tests, the linters and the agent's own new test all passed. Tests alone would have let it through.
- The agent wrote "no number moved" in its summary. It had looked at the other users of the code, but not compared results before and after.
- For tada: a review step should ask which other callers a change in shared code affects, and compare their results before and after. A claim in a summary is not evidence.

**Limit of the comparison:** the guard test for D2 was written after GLM's run, so GLM had no chance to be checked against it first. Report "passed the tests of that time" and "passed the guard tests" separately. Task 02 was added to the comparison because GLM failed on it. That favours Claude, so give the result for the five tasks chosen beforehand separately.

## Comparison of the models

State of 2026-12-19, one run per task except 03 with GLM. The Mistral runs were made in TASK-8, and count for the baseline since the owner's decision of the same day. Mistral's column also needs the [exception about training](#mistral-5-flash-task-8).

| | Mistral 5 Flash | GLM 5.3 | Claude Sonnet 5.5 |
| --- | --- | --- | --- |
| 01 | Right, €0.09 | Right figures, wrong note (D1), €1.21 | Not run yet |
| 02 | Right, €0.03 | Regression (D2), €0.92 | Not run yet |
| 03 | Asked behaviour works, regression (D7), €0.08 | Failed twice, €0.98 and €0.42 | Asked behaviour works, defects D4 and D5, $0.45 |
| 05 | Right, minor D8, €0.09 | Failed, €1.38 | Asked behaviour works, minor D6, $0.35 |
| 07 | Right, €0.04 | Not run | Not run |
| 08 | Right, €0.04 | Not run | Not run |

**GLM 5.3 is paused** (Martin Starch, 2026-12-19). Reasons:

- Three usable patches from five tasks, and none could be merged unchanged. 03 failed twice and 05 once.
- Claude and Mistral finished 03 and 05 with the same tools, text and limits, so GLM is the likely cause. 01, 02 and the first attempt at 03 ran with other settings for GLM.
- It finds the cause of a bug, then gets lost in choosing a solution: answers reach 32,000 tokens and are cut off. The longest answer of Claude in 03 and 05 had 2,766.
- The five tasks cost €5.77 with GLM. Mistral cost €0.30 for four of them, GLM €4.91 for the same four.

One run per task is little evidence, so this is a pause and not a final verdict.

### How stable is Mistral 5 Flash?

**Fifteen tasks, fifteen usable patches, €1.25 in total.** Every patch passes the hidden tests, where the task has them, and all other checks. No run was stopped by a limit, and no answer was cut off.

| Result of the review | Tasks | Number |
| --- | --- | --- |
| Nothing to correct | 01, 02, 06, 07, 08, 10, 13, 14, 15, 16 | 10 |
| Works as asked, minor defect | 05 (D8) | 1 |
| Gives wrong results in some case | 03 (D7), 09 (D10), 11 (D9), 12 (D11, D12) | 4 |
| Not usable | None | 0 |

- **It is stable in finishing, not in being right.** About one patch in four gives wrong results somewhere, and no test catches any of them. All were found by reading the patch and running cases before and after.
- **The four have one thing in common:** the main case works, and a neighbouring case that the task or the app already promises breaks. Its summaries do not mention these cases.
- **Size:** 11 is by far the largest patch and cost €0.40, about a third of the total. The other fourteen cost €0.03 to €0.12 each.
- **Both small features had a defect** (11 and 12), and neither refactoring nor test addition did (13 to 16). That is two tasks of each type, so it is a hint and not a result.
- **Limits of this result:** one run per task, so it does not show how much the same task varies. The tasks were found and written by Claude, and Claude Code reviewed the patches. "Nothing to correct" means that this review found nothing.

### Merged patches of Mistral 5 Flash

All thirteen proposed pull requests were merged by the owner on 2026-12-19. All checks on GitHub passed, except that the smoke test on Windows had not finished when 75 to 77 were merged. 01 and 02 were not proposed, because GLM's patches were merged before.

| Task | Pull request | Type | Merged, time in UTC | From start of run to merge | Mistral's lines, code / tests | Claude's lines, code / tests | Class of failure |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 03 | [64](https://github.com/mstarch-dk/market-radar/pull/64) | Bug fix | `662a8df`, 18:33 | 209 min | 13 / 31 | 47 / 30 | Model: D7 |
| 05 | [66](https://github.com/mstarch-dk/market-radar/pull/66) | Bug fix | `9029fcb`, 18:39 | 199 min | 65 / 38 | 25 / 10 | Model: D8, minor |
| 06 | [67](https://github.com/mstarch-dk/market-radar/pull/67) | Bug fix | `d656657`, 19:05 | 152 min | 14 / 27 | 0 / 0 | None |
| 07 | [68](https://github.com/mstarch-dk/market-radar/pull/68) | Bug fix | `66b81bf`, 19:06 | 144 min | 8 / 25 | 0 / 0 | None |
| 08 | [69](https://github.com/mstarch-dk/market-radar/pull/69) | Bug fix | `4e08c2b`, 19:07 | 135 min | 5 / 7 | 0 / 0 | None |
| 09 | [70](https://github.com/mstarch-dk/market-radar/pull/70) | Bug fix | `f8d170a`, 19:09 | 90 min | 26 / 13 | 12 / 6 | Model: D10 |
| 10 | [71](https://github.com/mstarch-dk/market-radar/pull/71) | Bug fix | `3efc141`, 19:09 | 73 min | 16 / 25 | 0 / 0 | None |
| 11 | [72](https://github.com/mstarch-dk/market-radar/pull/72) | Small feature | `61f6441`, 19:10 | 130 min | 199 / 136 | 47 / 37 | Model: D9 |
| 13 | [73](https://github.com/mstarch-dk/market-radar/pull/73) | Refactoring | `161af8d`, 19:12 | 109 min | 380 / 0 | 0 / 0 | None |
| 15 | [74](https://github.com/mstarch-dk/market-radar/pull/74) | Test addition | `c4f4d8b`, 19:30 | 84 min | 0 / 145 | 0 / 0 | None |
| 12 | [75](https://github.com/mstarch-dk/market-radar/pull/75) | Small feature | `1715a43`, 21:06 | 75 min | 85 / 102 | 39 / 53 | Model: D11, D12 |
| 14 | [76](https://github.com/mstarch-dk/market-radar/pull/76) | Refactoring | `432f1a4`, 21:06 | 57 min | 25 / 0 | 0 / 0 | None |
| 16 | [77](https://github.com/mstarch-dk/market-radar/pull/77) | Test addition | `fa08032`, 21:05 | 48 min | 0 / 97 | 0 / 0 | None |

- **Lines** are added plus removed, without documentation and generated code. No person edited code: the corrections were written by Claude Code and approved by the owner.
- **Review minutes:** about 5 for each of the thirteen pull requests, 65 in total, as the owner said. For 75 to 77 the owner mostly looked at what was changed after Mistral's patch, so these minutes are not a review of the patch itself. The owner relied on the analysis by Claude Code, whose own time and cost were not measured.
- **The time to merge says little about the model.** Most of it is review by Claude Code, waiting for test suites, and waiting for each other.
- **Reverted:** none so far. Check again on 2027-01-18, after 30 days.
- 66 replaces 65, which GitHub closed when the branch below it was deleted.

## Findings about the setup

- **A thinking model needs its own settings.** The defaults of OpenHands for unknown models (16,384 tokens per answer, no thinking level) cost GLM 5.3 one run and part of another.
- **Settings can be dropped without an error.** OpenHands did not send the thinking level, and Hetzner lowers a token limit that is too high. Check what arrives at the provider.
- **GLM 5.3 can talk itself to a stop.** In run 04 its last answer was 48,000 characters of text that repeated "final message, emit, go, stop" and listed the steps still to do, without calling a tool. OpenHands took it for the end of the work. The fix was there, the documentation and the last checks were not. In the second attempt at 03 the thinking also came as normal text.
- **"Finished" is not a result.** OpenHands reported `finished` for a run whose last answer was cut off and that changed no file. tada must check for a patch, and treat a cut-off last answer as a failure.
- **The review minutes do not show the work of the review.** The owner is not a Python developer and relied on the analysis by Claude Code, which tested the patches, found D1 and D2, and wrote the corrections. Its time and cost were not measured. Without it, D2 would probably have been merged, because all tests passed. So do not read "5 minutes" as the cost of reviewing an agent's patch.
- **The reviewer is not independent in the comparison.** Claude Code reviews the patches of GLM and also those of Claude Sonnet. Use the same checks for both, and count the results of the tests separately from the findings in review.
- **For tada:** the person who approves may not know the language. The review must therefore explain the effect in terms of the product, with an example of before and after, and say what was not checked.

## Results

The limits, tokens and cost of each run are in its `result.json`, on the owner's machine.

### 01-carried-loss, GLM 5.3

| Field | Value |
| --- | --- |
| Run | `01-carried-loss-glm-5.3-1219-101521`, from market-radar `1df9145` |
| Stopped by | Cost limit (€1.20), after the fix and its tests were written, while the agent checked how the web page shows notes |
| Cost, duration, calls | €1.21, 27 minutes, 71 calls |
| Checks, run by us | Hidden tests 2 of 2; all tests, ruff, mypy and layers pass; the agent's 2 new tests fail without the fix |
| Found in review | A person without trades and without an entered amount now gets the note "no trade in 2026: what is carried into 2026 is counted as entered", which is false. The figures are right |
| Not done | The agent did not run all tests or the linters, and wrote no summary |
| Pull request | [market-radar 61](https://github.com/mstarch-dk/market-radar/pull/61): the agent's patch unchanged in the first commit, the correction in the second |
| Edits after the run | 4 lines changed in `src/`, 22 lines of tests added. Written by Claude Code on the owner's request, not by a person |
| Left out by the agent | Changelog entry, and the sentence in the guide about where the count starts |
| Merged | 2026-12-19 10:43 UTC, as `8954371`, 88 minutes after the start of the run |
| Review minutes | About 5 for the owner (one figure given for 01 and 02, not clear if each or together), relying on the analysis by Claude Code |

Four of the 71 calls reached the limit of 16,384 tokens for one answer (€0.21 together). Cache reads were 57 % of the cost, output 38 %.

### 02-edit-same-day, GLM 5.3

| Field | Value |
| --- | --- |
| Run | `02-edit-same-day-glm-5.3-1219-114344`, from market-radar `8954371` |
| Stopped by | The agent, finished |
| Cost, duration, calls | €0.92, 17 minutes, 76 calls, none cut off |
| Checks, run by us | Hidden tests 2 of 2; all tests, ruff, mypy and layers pass; the agent's new test fails without the fix |
| Found in review | **A regression that no test catches.** The fix counts every day's purchases before its sales, for all positions and not only for the check of an edit. Buy 10 at 100, then on a later day sell 10 at 150 and buy 10 at 200: the average price of the holding changes from 200 to 150 and its first trade from the day of the repurchase to the first purchase. The tax report keeps the stored order, so the two disagree. The agent's summary says "no number moved" |
| Done without being asked | Changelog, guide, data conventions, all tests and linters |
| Class of failure | Model: the fix is too broad, and a claim in the summary is wrong |
| Pull request | [market-radar 62](https://github.com/mstarch-dk/market-radar/pull/62): the agent's patch unchanged in the first commit, a narrower fix that replaces it in the second |
| Edits after the run | The fix itself was replaced (`checks.py` instead of `trades.py`), the changelog and guide texts corrected, the text in the data conventions removed, one test added. Written by Claude Code on the owner's request, not by a person |
| Merged | 2026-12-19 11:20 UTC, as `576986a`, 36 minutes after the start of the run. One smoke test on Ubuntu failed on two timing-dependent tests in `tests/test_progress.py`, which the change does not touch |
| Review minutes | About 5 for the owner (one figure given for 01 and 02, not clear if each or together), relying on the analysis by Claude Code |

### 03-newest-first, GLM 5.3, first attempt

| Field | Value |
| --- | --- |
| Run | `03-newest-first-glm-5.3-1219-122459`, from market-radar `576986a` |
| Stopped by | OpenHands ("stuck"), after three answers in a row were cut off at 16,384 tokens while the model was still thinking |
| Cost, duration, calls | €0.98, 20 minutes, 66 calls, 4 cut off (€0.22) |
| Checks, run by us | **Failed:** hidden tests 1 of 3 (the one that passes guards existing behaviour). All tests: 4 fail, the agent's 2 new ones and 2 that passed before. ruff, mypy and layers pass |
| Found in review | The patch removes the temporary id of the file's rows. The check leaves out rows without an id, so no sale in a file is covered by a purchase in the same file. Files with the oldest trade first, which worked, are now refused too |
| Class of failure | Environment and model: the limit per answer is OpenHands' default for models that it does not know, not a limit of Hetzner. The model thinks at length and had not found the cause when it was stopped |
| Merged | No, the patch is not usable |

**Limits of Hetzner,** from its [documentation](https://docs.hetzner.com/ai/inference-api/api-usage/limits), read on 2026-12-19: 65,536 tokens per answer, where a higher value is lowered without an error, and **300 seconds per request**. GLM 5.3 wrote 110 to 127 tokens per second here, so an answer of more than about 33,000 tokens can end in a timeout. That makes 32K the practical maximum.

**Thinking level:** GLM 5.3 has `low`, `high` and `max`, and uses `max` if none is given, as in all runs so far. One small coding question, asked twice per level on 2026-12-19 without tools. Only the length was compared, not the quality of the answers:

| Level | Tokens | Seconds |
| --- | --- | --- |
| None given | 14,763 and 16,384 (cut off) | 128, 136 |
| `low` | 216 and 306 | 2, 3 |
| `high` | 1,968 and 1,035 | 18, 10 |
| `max` | 16,384 and 16,384 (both cut off) | 137, 125 |

**Limit per answer:** `-answer` sets it, and from now on `calls.jsonl` records it for each call. Runs 01 and 02 and this attempt had 16,384. A second attempt with another limit is reported separately and does not replace this result.

### 03-newest-first, GLM 5.3, second attempt

| Field | Value |
| --- | --- |
| Run | `03-newest-first-glm-5.3-1219-134338`, from market-radar `576986a`, thinking level `high`, 32,000 tokens per answer |
| Stopped by | The limit per answer. `result.json` says "agent", because OpenHands took the cut-off text for the end of the work. The runner now tells them apart |
| Cost, duration, calls | €0.42, 11 minutes, 42 calls, 1 cut off |
| Result | **Failed: no file was changed.** The agent read code for 5 minutes, then designed the solution in one answer of 32,000 tokens and was cut off while drafting the tests |
| What it got stuck on | The order of trades on the same day, as in the first attempt: a sale listed before its purchase, rows already stored on that day, and files sorted either way |
| Class of failure | Model: it did not work in small steps. The task is also harder than its text suggests |
| Merged | No. The owner gave up task 03 for GLM on 2026-12-19, after two failed attempts. The bug is still open. Sonnet gets the task from `576986a` |

With `high`, the run cost less than half of the first attempt, but the thinking was still long. One answer cannot be longer at Hetzner (300 seconds per request).

### 04-negative-interest, GLM 5.3

| Field | Value |
| --- | --- |
| Run | `04-negative-interest-glm-5.3-1219-140608`, from market-radar `576986a`, thinking level `high`, 32,000 tokens per answer |
| Stopped by | The agent, but not by choice: its last answer announced the next steps without taking them |
| Cost, duration, calls | €0.86, 11 minutes, 79 calls, none cut off. One call failed because the connection was reset |
| Checks, run by us | Hidden tests 2 of 2; all tests, ruff, mypy and layers pass; the agent's 2 new tests fail without the fix |
| Behaviour | Negative interest, dividends and deposits are skipped with a reason. Withdrawals work as before, with or without a minus. Compared before and after for every cash type |
| Found in review | D3. Also code for fees that an import never reaches |
| Not done | Changelog, guide, all tests and linters |
| Class of failure | Model: ended early, and one misleading text. The fix itself is right |
| Pull request | [market-radar 63](https://github.com/mstarch-dk/market-radar/pull/63): the agent's patch unchanged in the first commit, the corrections in the second |
| Edits after the run | The message and comments corrected, the code for fees removed, changelog and guide written, one test added. Written by Claude Code on the owner's request. While doing so it found that the agent's message also called amounts in other currencies DKK, and rounded large amounts |
| Merged | 2026-12-19 13:48 UTC, as `e0a20b0`, 42 minutes after the start of the run. All checks on GitHub passed |
| Review minutes | About 3 for the owner, relying on the analysis by Claude Code |

### 05-us-dates, GLM 5.3

| Field | Value |
| --- | --- |
| Run | `05-us-dates-glm-5.3-1219-145351`, from market-radar `e0a20b0`, thinking level `high`, 32,000 tokens per answer |
| Stopped by | The limit per answer, the third time in this run. OpenHands said "finished" |
| Cost, duration, calls | €1.38, 36 minutes, 73 calls, 3 cut off (€0.27) |
| Checks, run by us | **Failed:** hidden tests 0 of 3; 21 of all tests fail; ruff and mypy fail |
| Cause | The preview uses a name that does not exist there, so every preview of an import ends in an error. The agent had seen this: its last answer starts with it, and was cut off while it compared ways to repair it |
| Found in review | The design follows the task and the way the app treats unclear numbers, but it is large for the problem (97 lines added in the source, without the repair) |
| Class of failure | Model: it decides small questions in very long answers. Also the harness: a cut-off answer ended a run that a "continue" might have saved |
| Merged | No, the patch is not usable |

### 03-newest-first, Claude Sonnet 5.5

| Field | Value |
| --- | --- |
| Run | `03-newest-first-sonnet-5.5-1219-154053`, from market-radar `576986a` like GLM's second attempt, thinking level `high`, 32,000 tokens per answer |
| Stopped by | The agent, finished |
| Cost, duration, calls | $0.45, 6 min 35 s, 28 calls, none cut off |
| Checks, run by us | All pass: hidden tests 3 of 3, 1,297 tests, ruff, mypy, layers. Two of its new tests fail without the fix |
| Found in review | D4, D5. It said itself that it had not run all tests |
| Merged | Open, the owner decides |

### 05-us-dates, Claude Sonnet 5.5

| Field | Value |
| --- | --- |
| Run | `05-us-dates-sonnet-5.5-1219-154731`, from market-radar `e0a20b0` like GLM's run, same settings |
| Stopped by | The agent, finished |
| Cost, duration, calls | $0.35, 4 min 4 s, 20 calls, none cut off |
| Checks, run by us | All pass: hidden tests 3 of 3, 1,302 tests, ruff, mypy, layers. Three of its new tests fail without the fix |
| Found in review | D6. It said itself that it had not run all tests, and that a broker format that says day first now follows the dates in the file |
| Merged | Open, the owner decides |

## Mistral 5 Flash (TASK-8)

Started as a separate comparison. On 2026-12-19 the owner made Mistral 5 Flash the focus of the next runs, and decided that its runs count for the baseline.

**State: the trial passed, and fifteen tasks have been run, on 2026-12-19.** All six tasks planned for TASK-8 are among them.

| | |
| --- | --- |
| **Question** | Is Mistral 5 Flash a better choice than GLM 5.3 on Hetzner, and how close is it to Claude Sonnet 5.5? |
| **Model** | `mistral-5-flash`, public preview of 2026-12-17. It can change during the test |
| **Tasks** | First the trial of ADR-0003, three runs. If it passes, 01, 02, 03, 05, 07 and 08, each from the commit of the run with GLM |
| **Settings** | As for GLM now: thinking level `high`, 32,000 tokens per answer, 60 minutes, 200 steps. €1 per run |
| **Price** | [€0.1785 input, €0.0213 from the cache, €0.51 output](https://docs.mistral.ai/models/mistral-5-flash) per million tokens, read on 2026-12-19 |
| **Key** | Made by the owner on 2026-12-19. The owner reported a spending cap of **€30** at Mistral on the same day, instead of the planned €10. Whether it covers only this key, and whether it resets, is not recorded |

**Exception, accepted by Martin Starch on 2026-12-19:** Mistral may train on everything sent to a preview model, and neither the opt-out nor zero retention changes that ([provider-terms.md](provider-terms.md#mistral)). This is accepted only for market-radar, which is public, and for the fixture `go-stockroom`. Later on the same day, [ADR-0004](../adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md) approved Mistral as a provider of tada, for repositories at the levels `standard` and `eu`, also private ones.

**What to keep in mind when reading the results:**

- One run per task shows only large differences.
- Only GLM's runs from the second attempt at 03 on have the same settings. The earlier ones had `max` and 16,384 tokens.
- Report 02 separately, as for Claude: it was added after GLM failed on it.
- Mistral may learn from these tasks. Do not use them to evaluate its later models.
- With the token counts of GLM's first five runs, Mistral would have cost €0.72 instead of €4.39. Mistral may need more or fewer tokens, so this is not a forecast.

### Trial

**Passed on 2026-12-19,** with `dev/baseline/trial.sh mistral-5-flash`. All three runs pass the hidden test and the repository's own tests and lint. No request was rejected, and no answer was cut off.

| Run | Model calls | Output tokens | Read from cache | Duration | Cost |
| --- | --- | --- | --- | --- | --- |
| 1 | 13 | 3,652 | 133,632 | 60 s | €0.0075 |
| 2 | 12 | 3,864 | 126,464 | 57 s | €0.0065 |
| 3 | 19 | 4,805 | 215,552 | 68 s | €0.0093 |
| *GLM 5.3, three runs* | *24 to 35* | *8,850 to 14,322* | *311,872 to 520,960* | *102 to 174 s* | *€0.079 to €0.128* |

- **About 14 times cheaper than GLM 5.3 on this bug:** €0.023 against €0.330 for three runs. Part of it is the lower price, part the fewer calls and shorter answers.
- **The settings differ.** GLM ran its trial before the thinking level was set, so with `max`. Mistral had `high`.
- **One easy bug says little about quality.** All models have solved it in every run. All three patches have the same fix, and each adds tests for a last page that is not full.
- The costs are calculated from list prices and not yet compared with Mistral's admin panel.
- An earlier attempt on the same day ended at its first request with status 403, because the account had no access to the model. It cost nothing and is not counted.

### 01, 02 and 03, Mistral 5 Flash

Run and checked on 2026-12-19, each from the commit and with the text of GLM's run. Nothing was pushed or merged.

| | 01-carried-loss | 02-edit-same-day | 03-newest-first |
| --- | --- | --- | --- |
| Run, after the task's name | `mistral-5-flash-1219-152225` | `mistral-5-flash-1219-154544` | `mistral-5-flash-1219-160350` |
| Stopped by | The agent | The agent | The agent |
| Cost | €0.094 | €0.029 | €0.081 |
| Calls, cut off | 43, none | 29, none | 37, none |
| Output tokens | 21,142 | 6,993 | 17,214 |
| Duration, of which waiting for the model | 17 min, 3 min | 10 min, 1 min | 11 min, 2.5 min |
| Hidden and guard tests | 2 of 2 | 3 of 3, also the guard for D2 | 3 of 3 |
| All tests, ruff, mypy, layers | Pass | Pass | Pass |
| The agent's new tests fail without the fix | Yes | Yes | Yes |
| Found in review | Nothing wrong | Nothing wrong | **D7** |
| Not done | Changelog | Changelog | Changelog; mypy and layers not run by the agent |

**D7, major: wrong figures.** Patch 03 always stores the purchases of a day before its sales. Take a file with the oldest trades first that was imported correctly before: buy 10 at 109.41, later sell all 10 at 114.11 and buy 10 again on the same day. The average price of the holding becomes 111.76 instead of 114.11, and the gain on the sale in the tax report 153 kr. instead of 306 kr. No test catches it. It is the same kind of defect as D2 of GLM, in stored data. The agent's summary names the new order, but not this effect.

**The same cases for all models,** run before and after each patch (`~/tada-baseline/probes`):

- 03: the patch of Claude Sonnet 5.5 is right in the case of D7. It has another defect with trades of the same day, D4 in the records of TASK-6. GLM has no usable patch.
- 01: the patches of Mistral and GLM give the same figures in every case tried. Mistral's does not have the wrong note of GLM (D1).
- 01, both: if a loss is entered for a year for which the app has no tax rules, such as 2024, the report for 2026 now says that the tax is unknown and what to enter. Before, it ignored the loss. This follows from the task and is not counted as a defect.

- **The total duration is no measure of the models.** Most of it is the repository's test suite, which takes 5 to 7 minutes, with other runs on the same machine.
- One request of 01 failed because the name of Mistral's server could not be looked up. OpenHands tried again.
- The review was done by Claude Code, which also reviews the patches of Claude. It is not independent.

### 05-us-dates, Mistral 5 Flash

| Field | Value |
| --- | --- |
| Run | `05-us-dates-mistral-5-flash-1219-162024`, from market-radar `e0a20b0` like the runs with GLM and Claude |
| Stopped by | The agent, finished |
| Cost, calls, output tokens | €0.093, 41 calls, none cut off, 24,716 tokens |
| Duration, of which waiting for the model | 10 min, 3 min |
| Checks, run by us | All pass: hidden tests 3 of 3, 1,300 tests, ruff, mypy, layers. Its new tests fail without the fix |
| Found in review | D8 |
| Done without being asked | Dates such as `2025/04/03` are now read as 3 April. Before, they became 4 March. The patch of Claude leaves that as it was |
| Not done | Changelog |

**D8, minor:** if the date that contradicts the others is in a row that is not imported, such as a transfer, the whole import is still blocked, and the reason for skipping that row is no longer shown. The user must correct the file. No figure is wrong.

**The same eleven cases for Mistral and Claude:** both read the dates of a column in one order. If two dates contradict each other, Mistral blocks the import with a message, as the task allows. Claude warns only about dates that can be read in two ways, so it says nothing if there is none (D6).

### 06 to 11, 13 and 15, Mistral 5 Flash

Run on 2026-12-19 from market-radar `e0a20b0`, with the same settings. Every run was ended by the agent. First 06, 07, 08, 11 and 13. Then 09, 10 and 15, because one of the five had a defect.

Pull requests in market-radar, in the order of the tasks: 67 (06), 68 (07), 69 (08), 70 (09), 71 (10), 72 (11), 73 (13), 74 (15). Each has Mistral's patch unchanged in the first commit. Claude corrected D10 in 70 and D9 in 72, in separate commits, and wrote the changelog and news entries.

| | 06 | 07 | 08 | 09 |
| --- | --- | --- | --- | --- |
| Run, after the task's name and `mistral-5-flash-` | `1219-173339` | `1219-174250` | `1219-175304` | `1219-183920` |
| Cost | €0.044 | €0.045 | €0.037 | €0.039 |
| Calls | 27 | 28 | 23 | 27 |
| Output tokens | 8,682 | 8,524 | 6,273 | 9,437 |
| Duration, of which waiting for the model | 9 min, 1.3 min | 10 min, 1.2 min | 7 min, 0.7 min | 17 min, 1 min |
| Hidden tests | 1 of 1 | 1 of 1 | 1 of 1 | 4 of 4 |
| All tests, ruff, mypy, layers | Pass | Pass | Pass | Pass |
| New tests fail without the fix | Yes | Yes | Yes | Yes |
| Found in review | Nothing wrong | Nothing wrong | Nothing wrong | **D10** |

| | 10 | 11 | 13 | 15 |
| --- | --- | --- | --- | --- |
| Run, after the task's name and `mistral-5-flash-` | `1219-185624` | `1219-180018` | `1219-182303` | `1219-190618` |
| Cost | €0.037 | €0.397 | €0.046 | €0.070 |
| Calls | 30 | 102 | 24 | 29 |
| Output tokens | 12,021 | 54,097 | 24,553 | 29,877 |
| Duration, of which waiting for the model | 10 min, 1.3 min | 23 min, 8 min | 11 min, 2 min | 15 min, 3.2 min |
| Hidden tests | 3 of 3 | None exist | None exist | None exist |
| All tests, ruff, mypy, layers | Pass | Pass, also the web tests and build | Pass | Pass |
| Found in review | Nothing wrong, see below | **D9** | Nothing wrong, see below | Nothing wrong |

None of the bug fixes has a changelog entry.

- **10:** text in Excel cells now stays text. An ID such as `0012` was stored as `12` before. If such a file is imported again, the preview warns about the same trade instead of calling it a duplicate. It is still not stored twice, unless the stored trade was edited.
- **11:** to make its dates testable, `rules check` now accepts a date in the future, which it refused before. The agent says so in its summary. The owner should decide whether that is wanted.
- **13:** the old and the new function give the same result on 8,000 random reports. The comparison with a share's own history was not reached by these reports; it was only read. The split is coarse: one of the new functions still has about 100 lines and a complexity of 20, with a limit of 30.
- **15:** statement coverage of `xray.py` rose from 92 % to 100 %. We put 17 small faults into the code: the old tests catch 3, the new ones all 17.

### 12, 14 and 16, Mistral 5 Flash

Run on 2026-12-19, after the owner had first left them out. They started from market-radar `c4f4d8b` and not from `e0a20b0` like the earlier runs, because 12 builds on the change of 11. No other model ran them.

| | 12-calendar-ics | 14-typed-profile-settings | 16-tests-evaluation |
| --- | --- | --- | --- |
| Run, after the task's name | `mistral-5-flash-1219-205118` | `mistral-5-flash-1219-210904` | `mistral-5-flash-1219-211737` |
| Stopped by | The agent | The agent | The agent |
| Cost | €0.119 | €0.030 | €0.088 |
| Calls, cut off | 47, none | 17, none | 46, none |
| Output tokens | 27,680 | 9,256 | 24,210 |
| Duration | 18 min | 9 min | 19 min |
| All tests, ruff, mypy, layers | Pass | Pass | Pass |
| Found in review | **D11**, D12 | Nothing wrong | Nothing wrong |
| Not done | Changelog | | |

- **12:** there are no hidden tests for it. Its own test exports the same calendar twice and finds the same identifiers, but never moves a date. Its summary calls the identifiers "deterministic", which is true and misses the point. Not tested by us: an import into Outlook or Google Calendar.
- **14:** 60 profiles (6 tickers, with and without holdings, 5 sets of settings) have the same values before and after. With a misspelt setting name, mypy now reports an error.
- **16:** reviewed by reading. Mistral reports 100 % statement and branch coverage of `evaluation.py`; we did not measure it again. **Not tested:** whether the new tests notice small faults in the code, as was done for 15. The owner stopped that test before it had a result. The probe is `~/tada-baseline/probes/probe16.py`.
- **Combined:** main after the three merges (`432f1a4`) is identical to the combination that passed ruff, mypy, layers and all tests locally (1,349 passed, 1 skipped).
