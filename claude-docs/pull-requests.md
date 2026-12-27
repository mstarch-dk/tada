CI runs only the secret scan and the unit tests. Merge `main`, commit, and run this before you open a pull request, and again before you push more changes of your own to one:

```bash
make check
```

- It runs the quick checks and the slow ones that the branch requires: those whose own code changed (RUN). Shared files such as `go.mod`, `deploy/Dockerfile`, `images/` or a variable of the `Makefile` only recommend a suite (MAYBE). `make check-plan` shows both and why, without running them. Run it in the background: it can take several minutes.
- **In a sub-task of an epic, leave the broad testing to the end of the epic.** One passed `make check` for each pull request is enough: the required suites, and a recommended one only if the change is likely to break what it tests. List the recommended suites that you skipped in the pull request. When the last sub-task is merged, remind the user of one consolidated test on `main`: `make e2e-full`, and each suite that the pull requests skipped, by its own target. The user decides when it runs.
- Decide on each recommended suite from the meaning and risk of the change: does it change what the suite tests, or only touch a shared file next to it? Take into consideration that each epic will be followed by a full test run. Run the tests you need with `make check WITH=dev-e2e,pilot-test`, or `WITH=all`. A required suite is never skipped, and the security boundaries in `pinned` of the rules are always required.
- All the suites that ran must pass. Fix a failure first; if you cannot, ask the user before you open the pull request.
- Do not run other slow suites to be safe, and do not repeat one that `make check` skips as passed. If you think that a rule is missing, say so and change [dev/affected/rules.go](../dev/affected/rules.go) in the same pull request. While you work, run the single test that you need.
- **Do not repeat checks after a merge of `main`.** When `make check` passed on the branch and the only news is a merge of `main`, push without another run, and name the commit on which it passed in the pull request. If the merge breaks something, or you resolve a conflict in code, run only the tests for that.
- When only `docs/`, `backlog/`, `plans/` or Markdown files changed, `make check` has no slow checks and takes seconds.
- When you add a file, a service or a slow test, the unit tests of `dev/affected` fail until it has a rule.
- When a dependency changed (an image, a Go module or a tool), [docs/supply-chain.md](../docs/supply-chain.md) says what else to test. Write images as `name:tag@sha256:digest`.
- Start a suite with its make target, also for a single test (`make promotion-test RUN=TestStops`), so that [its time is recorded](../dev/README.md#time-of-the-checks).
- Worktrees share one compose stack and one kind cluster. The make targets wait for each other, up to 30 minutes. Of the suites on throwaway containers, three run at the same time on this machine and the others wait, up to 60 minutes, so starting more of them at once saves no time. Do not ask other sessions whether the stack is free.
