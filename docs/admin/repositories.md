# Connect a repository

What an administrator does so that tada (Think, Architect, Develop, Assure) can work on a product. It takes work by hand in several places, and there is no single command for it.

*Steps 1 to 7 were followed with `tada-rehearsal` on the pilot on 2026-12-26.*

## Does it fit?

- [ ] **It is public on GitHub.** A private one does not work yet: nothing can clone it.
- [ ] **Its tests run without a person,** pass, and can write their results as JSON of Go, as TRX of .NET or as JUnit.
- [ ] **tada knows its languages well enough.** [What it can check in each](../languages.md#capabilities). A project can have several, and the weakest one decides how often a person has to look.
- [ ] **CI cannot reach a secret** in a pull request. Otherwise the report says "blocked".
- [ ] **There is work of a [type that tada supports](../adr/0006-supported-and-refused-task-types-for-the-mvp.md#supported).** The general pipeline takes [four types](../guide/runs.md#which-pipeline), and the older `bugfix` only bugs that a test can show.

## 1. Describe its environment

Write `definitions/environments/<name>.yaml`, [as described here](../../internal/environment/README.md#add-a-repository): the image to start from, how to install, build, lint and test, and which files are tests.

**A project with several parts or languages has one file for all of them,** such as [sharpquill](../../definitions/environments/sharpquill.yaml) with C#, two web applications and Postgres:

- **Name every toolchain,** and give each part its own line under `install`, `build`, `lint` and `tests`. Every line runs for each change, also for one that touches only another part.
- **Each line under `tests` has its own format of results.** List the test files of all parts under `test_files`, also those of code that the parts share.
- **Databases and the like go under `services`.** Their memory counts too: [two runs at once must fit](../../deploy/pilot/memory_test.go) on the sandbox server, or the second one waits. Add the project to that test.

Write `definitions/refused-files/<name>.yaml` too, [as described here](../../internal/gates/README.md#the-lists), if the project keeps its login, its migrations or its deployment in places that [the common list](../../definitions/refused-files/common.yaml) does not know. Look in every part. A change to such a file ends a run.

Then make the report:

```bash
GITHUB_TOKEN=$(gh auth token) make environment NAME=<name>
```

Say there too [what the required checks on GitHub do and tada does not](../../internal/environment/README.md#what-github-checks-and-tada-does-not), so that whoever approves a change knows what can still fail.

Read the [verdict](../../internal/environment/README.md#the-readiness-report) in `docs/readiness/<name>.md`. Go on only with "ready", or with known failures that you accept. Commit both files.

## 2. Set the rules on GitHub

**First look at the workflows of the product.** Two things stop a pull request of tada there, and you can repair both before the rules are on:

- **A required check that does not always report.** In a project with several parts, CI often runs only what a change touches. GitHub takes a job that is skipped for passed, but a skipped job with a matrix reports under its raw name, such as `Frontend ${{ matrix.app }}`. Then the check `Frontend web` never comes, and GitHub waits for ever. Let a small job report for the parts that a change does not touch, as [sharpquill](https://github.com/mstarch-dk/sharpquill/pull/2) does.
- **A check that refuses commits by tada's app,** such as one that allows only some addresses of authors. The app's address has `[bot]` in it. Do not merge past such a check with your exception: if it reads the whole history, it then fails on `main` and on every later pull request.

Add `definitions/products/<name>.yaml` with the repository, its owner and the checks that must pass, like [market-radar](../../definitions/products/market-radar.yaml). Then, as the owner of the product:

1. Commit `.github/CODEOWNERS` to the product. This prints it:

   ```bash
   go run ./cmd/protection codeowners <name>
   ```

2. Set the rules:

   ```bash
   GITHUB_TOKEN=$(gh auth token) go run ./cmd/protection apply-github <name>
   ```

3. Compare them. It must find no difference:

   ```bash
   make protection-check
   ```

4. **Does the default branch have an older branch protection?** GitHub applies it beside the rulesets, and tada does not look at it. Remove it after step 3, if the rulesets demand all that it does: *Settings → Branches*. Otherwise a check that is renamed later has to be changed in two places.

**Without two of these rules, tada delivers nothing to the product:** [the hard minimum](unattended.md#where-tada-delivers-nothing-at-all).

What each rule does is in [internal/protection](../../internal/protection/README.md#the-rules-on-github). On a free account, GitHub has these rules only for public repositories.

## 3. Let the GitHub App in

On GitHub: *Settings → Applications → Installed GitHub Apps → Configure → Only select repositories*, and add the product. Then [show that the app can do nothing else](../runbooks/github-app.md#4-show-that-it-can-do-nothing-else) there. That opens and closes a pull request which everybody can see, and starts no CI. So look at the checks of the first real pull request too.

Add the product to [the token of the check](../runbooks/change-pilot-secrets.md#the-tokens-of-the-check) as well. Without it, the pilot cannot see who has an exception there, and an alert fires.

## 4. Make its place on Forgejo

Make an empty repository on Forgejo with the same owner and name as on GitHub, and protect it before anything can write to it. The owner there is an organisation that belongs to `tada-run-admin`, and `tada-bot` may only *write*: as an owner it could change the rules. `integrations` then copies `main` of the product there.

**On the pilot,** this makes the repository. The token that tada has there may not do it, so the command makes one that may, for a few seconds, and deletes it at the end, also after a failure. It must print `201`, `204` and `tokens left: 0`:

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot ssh platform 'owner=<owner> repository=<name> bash -s' <<'EOF'
set -euo pipefail
name=new-repository-$(date +%s)
sql() { docker exec tada-postgres-1 psql -U postgres -d forgejo -tAqc "$1" </dev/null; }
trap 'sql "DELETE FROM access_token WHERE name = '"'$name'"'"; echo "tokens left: $(sql "SELECT count(*) FROM access_token WHERE name = '"'$name'"'")"' EXIT
token=$(docker exec --user git tada-forgejo-1 forgejo admin user generate-access-token --username tada-run-admin --token-name "$name" --scopes write:organization,write:repository --raw </dev/null)
api() {
  docker exec -i tada-forgejo-1 curl -sS --fail-with-body -o /dev/null -w '%{http_code}\n' -X "$1" -H 'Content-Type: application/json' --data "$3" \
    --config - "http://localhost:3000/api/v1$2" <<<"header = \"Authorization: token $token\""
}
api POST "/orgs/$owner/repos" "{\"name\": \"$repository\", \"private\": true, \"default_branch\": \"main\"}"
api PUT "/repos/$owner/$repository/collaborators/tada-bot" '{"permission": "write"}'
EOF
```

Then set its rules at once, with `apply-forgejo` from [this runbook](../runbooks/protected-paths.md#set-the-rules-again).

## 5. Tell tada about it

```bash
tada repositories add <owner/name on the product host>
```

It needs the role `admin`, and refuses a name that tada knows already. **Check the spelling:** there is no command to correct a name. It makes nothing on Forgejo or GitHub. If the repository of step 4 has another name than on the product host, add `--forgejo <owner/name>`; the other commands then use that name.

A few minutes later, `tada repositories checks <owner/name>` shows [what tada can check there](../guide/runs.md#what-tada-can-check). The readiness report of step 1 says the same before you connect it.

### Several product hosts

The **product host** is where the product is and where people merge: today, GitHub. **With one host, there is nothing to set up.** Each repository has the host `github`, and `integrations` takes its address and credential from the variables `GITHUB_*`.

For several, the server administrator writes a file, and gives its path to `api` and `integrations` as `PRODUCT_HOSTS`. Then the variables `GITHUB_*` do not count any more:

```yaml
hosts:
  - name: github          # keep this name: the repositories of before have it
    kind: github
    api: https://api.github.com
    git: https://github.com
    app: {id: <client ID>, installation: <number>, key: /run/github-app/private.pem}
  - name: git.example     # you choose it; small letters, digits, dots and hyphens
    kind: forgejo
    api: https://git.example/api/v1
    git: https://git.example
    token_file: /run/git.example/token
```

- **tada delivers nothing to a real Forgejo yet.** Its account cannot see there whether it could push tags, and [what tada cannot see is refused](unattended.md#where-tada-delivers-nothing-at-all). That comes with 68.5 [Forgejo provider]. The pilot and the Helm chart do not pass the file on yet either: 68.6 [Several hosts on the pilot].
- **The file has no secret,** only the paths of them. Only `integrations` gets those files. `api` reads the names.
- **No page, command or call can set an address.** The database has only the name of the host. `tada repositories add --host <name>` refuses one that is not in the file.
- **The same name can be on two hosts.** Then give one of them another name in Forgejo, with `--forgejo`. That name is unique, so use it in all commands: a name that two hosts have means neither.
- **A host that does not answer holds up only its own repositories.** `integrations check` names it, and also each repository whose host is missing in the file.
- **In `definitions/environments`,** a product that is not on GitHub needs the line `host: <name>`.
- After a change of the file, restart both services.

## 6. Decide who may see its code

The data level is `none` at first, and then no model gets the code, so no run works. **Raise it only after [the proof](../runbooks/set-up-pilot.md#7-the-proof-before-any-real-repository) has passed.**

| Level | Who may see the code |
| --- | --- |
| `none` | Nobody |
| `eu`, `standard` | The providers in [ADR-0004](../adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md#decision). **At both, Mistral may train on it** ([terms](../research/provider-terms.md#mistral)) |

```bash
tada repositories level <owner/name> eu "<why>"
```

- **It needs the role `admin` and a reason,** and shows the level before and the providers that may see the code now. `tada repositories` shows this for each repository, with who set it and when.
- **It counts from the next call of a model,** also in a run that is active. What a provider has already stays there until its storage period ends.
- **The audit log records this command and the one of step 5,** as `repository.data_level_changed` and `repository.added`. Without its entry, nothing changes.

### A real model in the general pipeline

The pipeline [`work`](../guide/runs.md#which-pipeline) needs one more decision for each repository, because it was [reviewed on its own](security-review.md#the-general-pipeline). Without it, tada refuses a real model there, and only bug fixes with the pipeline `bugfix` can use one. **This opens access, so only the owner decides it:**

```bash
tada repositories real-model <owner/name> allow "<why>"
```

- **It needs the role `admin` and a reason.** No agent and no assistant can do it. `tada repositories` shows who decided, when and why, and the audit log has each decision as `repository.real_model_changed`.
- **The data level, the limits and the two model families count as before.** This decision does not replace them.
- **Take it back** with `refuse` instead of `allow`. Then no new run begins with a real model in `work`, also not one of a released item, and none that answers a comment on a pull request. Runs that were started before go on, also those that still wait in the queue: `tada stop repository` ends them, and the data level `none` cuts off every model at once.

The provider needs [a key](../runbooks/change-pilot-secrets.md#what-each-one-needs) too, with a spending limit at the provider.

## 7. Bring the environment to the servers

The files of an environment and a product are part of tada, so [update the servers](../runbooks/update-pilot.md). Then build the snapshot on your own machine, with the local stack running, and bring it to the sandbox server. That server has no internet, so it cannot build one itself. This prints the image, whose name is `tada-environment:<name>-<first 12 characters of the commit>`:

```bash
SANDBOX_RUNTIME=runsc dev/environment/snapshot.sh <name>
```

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot ship tada-environment:<name>-<commit>
```

Run it only after the proof has passed. **Tried with `tada-rehearsal` on 2026-12-26.**

## 8. Choose the settings

- [ ] **Agents can read the backlog:** [approve the tools](../../internal/backlogtools/README.md#a-new-environment). This counts for all repositories, so it is needed only once.
- [ ] **How long data is kept, and who may read transcripts:** [change the period or the role](../runbooks/recorded-data.md#change-a-period-or-the-role), if the default of 30 days does not fit.
- [ ] **Which models work on it:** [the models of the roles](models.md), if those for all repositories do not fit its data level.
- [ ] **When a reviewer looks at changes:** [the review policies](#choose-when-the-reviewer-works).
- [ ] **What a run may cost:** [the limits](../runbooks/stop-runs.md#change-a-limit).
- [ ] **Whether released items begin by themselves:** [switch it on](../runbooks/stop-runs.md#let-tada-start-released-items). Leave it off until the first runs went well. The same command chooses the pipeline, and with it the types of work that people can release.
- [ ] **Whether it may work without an approval in tada:** [the permission](unattended.md).
- [ ] **How old a new version of a package must be:** 7 days, or [another number for this repository](../../internal/gates/README.md#the-age-of-a-version). It is part of tada, like the environment of step 7.
- [ ] **The numbers of its items:** `tada item settings --prefix <letters> --repo <owner/name>`.

### Choose when the reviewer works

On the page *Reviews* of the backlog, or with a command. It needs the role `admin`. A new repository has the default `never` and no rules. [What each policy means](../guide/runs.md#choose-who-reviews-the-change).

```bash
tada item settings --repo <owner/name> --review always --review-rule test_addition=never --review-rule label:payment=always
```

- **The default counts if no rule matches.** Choose `always` or `high_risk` for a stable product, and `never` for an experiment.
- **A rule is for a type of work or a label.** If several match, the strictest counts, also if the default is stricter than all of them. `--review-rule` replaces all rules that are there, and `--clear-review-rules` removes them.
- **It counts for what is released or started from then on.** A released item and a run keep theirs.
- **The reviewer needs a model** of another family than the implementer, which [the data level](#6-decide-who-may-see-its-code) allows: `tada models set reviewer <model> <owner/name>`. With `never`, it needs none.
- **It works only in the pipeline `work`.** If released items use `bugfix`, a release with another policy than `never` or `by_hand` is refused.
- **An operator can choose another policy for an item,** also a weaker one. The audit log has each change of an item as `work_item.review_changed`.

**Who may ask for a review** is a setting of its own. At first only a person may, and no assistant. [What it covers, and which setting counts first](../guide/runs.md#choose-who-may-ask-for-a-review).

```bash
tada item settings --repo <owner/name> --review-askers person --review-asker-rule refactoring=assistant
```

- **For a repository and its types of work,** use this command or the page *Reviews*. `--review-askers installation` takes the choice back. `--review-asker-rule` replaces all rules for types, and `--clear-review-asker-rules` removes them.
- **For the whole installation,** use the page **Limits**.
- **The type is the one that a person confirmed** when they released or started the work. Before that, an assistant may ask only if it may for every type.
- **The audit log has each change:** `review_askers.changed`, `repository.review_askers_changed` and `work_item.review_askers_changed`.

## 9. Try it

Start one small bug, follow it, and look at the change with the approver. Then look whether `make protection-check` still finds no difference.

## Take a repository out

1. End its runs and let nothing begin: `tada stop repository <owner/name> "why"`
2. Close its code: `tada repositories level <owner/name> none "why"`
3. Take the product out of the GitHub App.

tada still lists it, because its items, runs and audit log refer to it.
