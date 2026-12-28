# Checks of tada (Think, Architect, Develop, Assure)

Which checks run for a change of tada, who starts them, and what each one finds. What a passing test does not prove is in [dev-parity.md](dev-parity.md).

## CI

GitHub Actions runs [.github/workflows/ci.yml](../.github/workflows/ci.yml) on every pull request. It is one short job, `check`, to keep it quick:

| Step | Fails when |
| --- | --- |
| `make secrets` | gitleaks finds a secret anywhere in the git history, in every fetched branch. A proven false positive goes in [.gitleaksignore](../.gitleaksignore), with the reason |
| `make test` | a unit test fails, a package does not compile, an image has no digest, or a workflow no longer replays a recorded history. Skipped when only `docs/`, `backlog/`, `plans/` or Markdown files changed |

### The documentation site

[.github/workflows/docs.yml](../.github/workflows/docs.yml) runs `make docs-site` and publishes the result on <https://mstarch-dk.github.io/tada/>.

- **It publishes** after a push to `main` that changes a Markdown file outside `backlog/`, a file in `docs/`, or the tool that makes the site. To start it by hand: `gh workflow run docs.yml`.
- **A pull request that changes the tool or a workflow** only builds the site, with [docs-build.yml](../.github/workflows/docs-build.yml). The two are apart, because publishing needs rights that the code of an agent must not get.
- **It fails** when a link leads to a file that does not exist, or a diagram cannot be drawn. The published site then stays as it was.

## Before you push

**Run the other checks yourself.** CI does not run them. Commit first, and merge `main`:

```bash
make check                  # the quick checks, then the slow ones that your branch requires
make check-plan             # only show which slow ones are required or recommended, and why
make check WITH=dev-e2e     # run a recommended one too; WITH=all runs all of them
make check-times            # how long the checks took, by Backlog task, check and test
```

The quick checks are `test`, `generate-check`, `lint`, `helm-lint`, `supply-chain-due` and `secrets`, and `diagrams-check` when a document with a diagram changed. The rules for the slow ones are in [dev/affected/rules.go](../dev/affected/rules.go). A change of the code that a slow check tests makes it required. A change of a shared file, such as `go.mod`, `deploy/Dockerfile`, `images/` or a variable of the `Makefile`, only recommends it, and you decide from the meaning and risk of the change. In the `Makefile`, a changed target counts only for the checks whose target uses it. Network policies, sandbox isolation, credentials, protected paths, approvals and the release check are always required. A check that passed is not repeated until something that it tests changes. After a merge of `main`, that is only when both your branch and the merge touch it.

**The slow checks run in two lanes at the same time:** those on the shared stacks and clusters (`dev-e2e` and what begins with `kind-`), and those with throwaway stacks of their own. `pilot-test` runs alone after both. The output of a check then comes when it ends. A failed check does not stop the others.

**One passed run for each pull request is enough.** After it, a merge of `main` alone needs no second run, also when `make check` would repeat a check: push, and name the commit that passed in the pull request. If the merge breaks something, or you resolve a conflict in code, run the tests for that.

**An epic gets one consolidated test at its end.** Its pull requests run what is required, and list the recommended checks that they skipped. When the last one is merged, run `make e2e-full` and the skipped checks once on `main`, each by its own target.

| Check | Fails when |
| --- | --- |
| `make generate-check` | `internal/gen/` or the diagram of the database does not match `proto/` and `db/` |
| `make migrations-test` | a migration does not run up and down on an empty and a filled database, a rule of the schema is missing, or a role of the database may do more or less than it should |
| `make audit-test` | the copy of the audit log misses an event, can be deleted, or does not show that the database was changed. Needs Docker |
| `make recorded-data-test` | expired data of a run is not deleted, a service can delete it too early, or somebody reads a transcript without an entry in the audit log. Needs Docker |
| `make artifacts-test` | a step reads an artifact that its definition does not name or that belongs to another run, or an artifact can be changed. Needs Docker |
| `make credentials-test` | the credentials of a run reach another run or outlive their own, or the commands to [change the signing key](runbooks/change-run-token-key.md) do not work. Needs Docker |
| `make definitions-test` | a version of the definitions gets into Postgres without the owner's signature or a merge, or changes there unnoticed. Needs Docker |
| `make promotion-test` | something else than the approved tree gets to the product, or a change without an approval that lacks a condition, tada calls anything at GitHub but its own branches and pull requests, a change blocks another one, more than ten are open, the next one is not brought up to date after a merge, a person's push is lost, or the way [over from `staging/main`](runbooks/changes-side-by-side.md) does not work. Needs Docker |
| `make sandbox-test` | a sandbox reaches what it must not, a limit does not hold, or something is left after a crash. Run it with `SANDBOX_RUNTIME=runsc` and with `SANDBOX_PROXY=1` too. Needs Docker |
| `make agentrun-test` | an agent breaks the contract: it starts twice, loses events, follows files of the branch or cannot be stopped. Run it with `SANDBOX_RUNTIME=runsc` too. Needs Docker and about 4 GB of images |
| `make bugfix-test` | a malicious issue gets a secret out, failed gates do not go back to the agent, or a stop or limit leaves something running. Needs Docker, and runs in [three parts at once](../dev/README.md#suites-in-parts); `RUN=TestStart` is one test |
| `make kill-test` | a run does not survive a worker that is killed during or after a step. **By hand:** `make check` only recommends it, so run it after a change of [how a run recovers](../dev/bugfix/README.md#kill-test). Needs Docker and about 15 minutes; `RUN=TestKill/Commit` is one step |
| `make lint` | golangci-lint reports a problem, or a Go file is not formatted. [.golangci.yml](../.golangci.yml) has the linters. An exception is a comment `//nolint:<linter> // <reason>` |
| `make helm-lint` | a Helm chart does not render |
| `make supply-chain-due` | nobody did the weekly round of scan and updates for 14 days; see [supply-chain.md](supply-chain.md) |
| `make scan` | a Go module or an image of the pilot has a vulnerability to act on |
| `make diagrams-check` | a Mermaid diagram in `docs/` does not render |
| `make dev-e2e` | the services do not work together in the local stack, an agent can change a protected path, or a secret of a run is in what tada records |
| `make kind-e2e` | the same in Kubernetes, or a network policy lets through too much. Required only for a change of the charts, `dev/kind/`, the Kubernetes sandboxes or a security boundary. A change of the image, the migrations or how a service starts only recommends it |

## What the selection can miss

**The selection misses** two changes that only fail together, or a rule that is wrong. `make e2e-full` runs both end-to-end suites completely, about 15 minutes. Run it on `main` now and then. Nothing starts it for you, but `make check` reminds you when the last one is more than a day old and `main` has changed since. The reminder names the merges since then that skipped a recommended check, as far as the runs recorded on this machine show. From a clean checkout, `make dev-e2e` also runs on GitHub. The job for kind is switched off there; [e2e.yml](../.github/workflows/e2e.yml) says why:

```bash
gh workflow run e2e.yml --ref <branch>
```

Nothing runs on `main` after a merge, so bring a branch up to date with `main` before you merge it.

**The cluster is tested less often than compose.** The pilot runs on compose, and Kubernetes is where tada goes later. So a change that only `make kind-e2e` finds wrong can reach `main`, and is found by `make e2e-full` at the end of the epic.

## The rules for `main`

**GitHub protects `main`** with [the rules of ADR-0025](adr/0025-a-small-private-github-app-is-tadas-only-credential-for-github.md#the-rules-on-github): a pull request that is up to date, the check `check`, the approval of the owner, signed commits, no force push and no deletion. The owner can bypass the rules, because nobody can approve their own pull request. So for the owner a failed check is only a warning: read it before you merge. CI of a pull request from an outside contributor starts after the owner approves it.

A secret that was committed stays in the history after it is deleted from the files: revoke it first, then clean the branch.
