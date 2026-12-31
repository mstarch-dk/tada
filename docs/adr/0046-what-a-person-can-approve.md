# ADR-0046: What a person can approve

- **Status:** Accepted
- **Date:** 2026-12-25
- **Changed:** 2026-12-31, TASK-63.7
- **Deciders:** Martin Starch

## Context

A run costs money, and a gate can be wrong about a change that is right. On the replay set, `test_integrity` stopped 2 of 8 right patches when there was no plan, and none of the 5 wrong ones. The owner said on 2026-12-25 that gates should generally not have a veto, because it is hard to foresee what a task needs.

A change can also contain files that tada cannot show. A game has textures, a data project has models, and a lock file can be larger than a page. None of this is a mistake of the agent. But git shows nothing of a file with one zero byte, so an agent could hide a script there ([T26](../threat-model.md#t26-careless-or-deceived-approval)).

## Decision

**A gate blocks for good only if a yes would be unsafe, or if nothing could be judged without it. In spite of the others, and of the reviewer, a person can approve after the last try, with a reason. The type of a file is never a reason to refuse: the person confirms what tada could not show.**

### In spite of a check

| Check | After the last try | Why |
| --- | --- | --- |
| `changed_files` | Blocks | Protected files decide how work is judged. All other gates need it |
| `secrets` | Blocks | A pull request makes a secret public, and nothing takes that back |
| `dependencies` | Blocks | The code of a package runs in CI on GitHub before anybody merges |
| `build`, `tests` | Block | Without them, nothing else says anything. An unstable test can go on the quarantine list |
| `lint` | A person can approve | Mostly a matter of style, and visible in the difference |
| `test_integrity`, `unchanged_tests` | A person can approve | A tool cannot tell a better test from a weaker one. Where tests cannot be told apart, `test_integrity` only warns, and a person always decides ([ADR-0045](0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md)) |
| `existing_tests` | A person can approve | The old behaviour may be what had to change |
| `reproduction` | A person can approve | Some faults cannot be shown by a test that fails each time |
| The reviewer blocks, or a review that was due is missing | A person can approve | It is a model, and can be wrong or fail |

1. **The agent repairs first.** The last try runs all gates that still can run, so that the person knows what else is wrong.
2. **The approval names each open check and needs a reason.** Another list than the current one is refused. A change for which no review was due needs no reason. The page and the pull request say that nobody reviewed it.
3. **Only an approver can do it.** An agent has no way to ask for it, and is not told. An assistant can show the page and not decide.
4. **It counts for one tree,** and is no example for the next change.
5. **The result stays `failed`.** The approval, the audit log and the pull request have the gates and the reason. The pull request can be public, so tada refuses a reason with a known form of a secret, and shows findings of the reviewer only as cleaned and scanned text ([ADR-0037](0037-the-independent-reviewer-is-an-agent-on-the-code-before-the-change.md)).

### Any file

1. **One limit, applied early:** at most 2000 files, 10 MB for each and 32 MB together. The gate `changed_files` has it, so the agent can try again. What passes can be approved.
2. **tada decides itself what is text,** and not git. A file that people can mostly read, or that begins with `#!`, is shown, with its odd bytes written out.
3. **The page shows up to 1 MB of differences, the shortest first,** so that a long generated file hides no other.
4. **For every other new or changed file, the person gets** the path, what its first bytes look like, both sizes, and whether it can run. `tada file` saves it as a copy that cannot run.
5. **The approval contains the number of these files,** and of the criteria that no test shows. The server refuses another number. The pull request says that not everything was shown.

## Consequences

- Work that is right and unusual is not lost after three tries.
- **A change can reach the product although a test was weakened,** or with content that nobody looked at. A person has said so, and the merge on GitHub is a second look.
- The last try can take longer, because the slow gates also run after another one failed.
- CI on GitHub can still fail for the same linter. An approval in tada does not change that.
- **A package with a known vulnerability has no exception,** also when the fault does not matter here.
- **A person who uses only the pages must install the command line** to look at a file that is not shown. The page has no download, because that would come from the address of tada ([T12](../threat-model.md#t12-output-of-an-agent-attacks-the-reader)).
- A change whose patch is above 20 MB ends the run, and a person takes over.
- `tada outcomes` counts for each gate how often it was open, approved and rejected.

## Alternatives considered

- **Show images on the page.** Useful, and possible later without a change of this rule. It needs a separate origin for content of an agent.
- **These gates only warn.** The least to build. But the agent would not repair what it can, and a weakened test would go on like a long change.
- **A person can approve in spite of every gate.** One careless click could publish a secret, or let an agent change its own checks.
- **A new outcome, such as `overridden`.** Results are facts about a tree, and would then depend on a later decision.
- **A model decides about the exception.** It can be talked round (T01), and would judge its own kind of work.
- **Only text, or a list of allowed file types.** Whole types of projects could not use tada, or each would need its own list, and the first bytes of a file can lie.
- **Only a remark about files that were not shown.** Then a hidden file is easy to overlook.

## Revisit trigger

- A gate was approved in more than half of at least ten cases in which it was open. Then it should only warn, or its rule is wrong.
- A change that was approved in spite of a gate is reverted for the reason that the gate gave.
- People often take over work that one of the five blocking gates stopped, and it was right.
- A defect reached a product in a file that was confirmed and not looked at.
