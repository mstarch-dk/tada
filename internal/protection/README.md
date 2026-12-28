# internal/protection

For tada (Think, Architect, Develop, Assure): the git hosts stop an agent that changes a protected path, not tada's own code ([ADR-0016](../../docs/adr/0016-protected-paths-and-dogfooding-rules.md)). This package makes their rules from [the list](../../definitions/protected-paths/), and tells when a rule is no longer what it should be. `cmd/protection` is its command.

| You want to | Run |
| --- | --- |
| Compare GitHub with the list, with everything that only the owner can see | `make protection-check` |
| Compare every repository on a Forgejo, and write metrics | `protection check -forgejo-all -metrics -`, as the timer on the pilot does ([runbook](../../docs/runbooks/protected-paths.md)) |
| Protect a repository on Forgejo | `FORGEJO_URL=... FORGEJO_TOKEN=... go run ./cmd/protection apply-forgejo <owner>/<name>` |
| Set the rules of a product on GitHub. **Only the owner does this** | `GITHUB_TOKEN=$(gh auth token) go run ./cmd/protection apply-github <product>` |
| Print `.github/CODEOWNERS` for a product | `go run ./cmd/protection codeowners <product>` |
| Protect `platform-config` | The same, with `FORGEJO_OWNER=<user>`: the person who approves and merges definitions |
| Add a product | A file in [definitions/products](../../definitions/products/) |

## The rules on GitHub

GitHub applies every ruleset. The owner can complete a pull request against all of them, but not push to `main`. The last one is for tags, the others for the default branch:

| Ruleset | What it demands | Exception |
| --- | --- | --- |
| `main` | A pull request, the checks, no force push, no deletion | The owner, for pull requests: a check can fail because GitHub has no machine to run it |
| `tada: only people change main` | Nobody updates `main`. This stops a merge by tada's app, also after an approval ([ADR-0025](../../docs/adr/0025-a-small-private-github-app-is-tadas-only-credential-for-github.md)) | The owner, for pull requests |
| `tada: pull requests` | One approval, by a code owner and after the last push; signed commits; an up-to-date branch | The owner, for pull requests, because nobody can approve their own |
| `tada: only people push tags` | Nobody makes, moves or deletes a tag. A tag can start a workflow that publishes, and the right of tada's app to push a branch would cover it ([T11](../../docs/threat-model.md#t11-agent-code-runs-in-github-ci)) | The owner, always |

**On tada's own repository the exceptions hold always** (`owner_pushes` in its product file), because changes to `backlog/` go to `main` without a pull request.

A workflow has no exception either: one that makes a tag or a release with a new tag itself stops working. The owner pushes the tag, and the workflow starts from it.

## The rules on platform-config

A repository with this name holds the definitions, and gets other rules on Forgejo ([ADR-0036](../../docs/adr/0036-the-owner-signs-each-version-of-the-definitions.md)): nobody pushes to `main`, only the owner approves, merges, and makes branches and tags, and `tada-bot` can only read. The check needs `FORGEJO_OWNER` as soon as there is such a repository; without it, that is a difference.

## What the check cannot see

- **Who has an exception, without a login of an administrator.** GitHub hides it. The time of the last change of each ruleset is visible, and is in the metrics, so that a change raises an alert. `make protection-check` shows the exceptions, and so does the timer on the pilot, whose token can read them. With a token that cannot, that is a difference.
- **Forgejo's setting `diff.renames`,** which no API shows. Only [protected-paths-test.sh](../../dev/seed/protected-paths-test.sh) does, by moving a protected file.
- A rule that somebody lifts and sets again between two checks. On GitHub, the time of the last change shows it.

If it cannot ask one of the hosts, it fails and writes no metrics. No answer never counts as "no difference".

`make protection-test` changes each rule on a throwaway Forgejo and expects the check to notice. The unit tests do the same with answers in the form of GitHub's.
