# Make, change and revoke tada's GitHub App

[Contents for administrators](../admin/README.md)

For tada (Think, Architect, Develop, Assure): how the owner gives `integrations` its credential for GitHub ([ADR-0025](../adr/0025-a-small-private-github-app-is-tadas-only-credential-for-github.md)), and takes it away again. Only a person can do this, because GitHub has no API for it.

Steps 1 to 4 were followed on 2026-12-21 with a test repository, and the test passed. Step 4 passed again on 2026-12-26, also with the update of an open pull request. `make pilot-test` rehearses step 5 on the pilot and changing the key, with a stand-in that checks the signatures. With the real GitHub, neither has been tried yet, and nor has revoking.

## 1. A test repository

1. Make a repository with the name `tada-promotion-test`. It must be **public**: a free account has no rulesets on private ones. It must hold nothing of value.
2. Add a `README.md` to `main`, and the file `.github/workflows/check.yml`:

   ```yaml
   name: check
   on: [push, pull_request]
   permissions: {}
   jobs:
     check:
       runs-on: ubuntu-latest
       steps:
         - run: "true"
   ```

3. Wait until this workflow has run once, under *Actions*. Only then can a rule name its check.

## 2. The rules, before the app

*Settings → Rules → Rulesets → New branch ruleset*, twice. Both: enforcement *Active*, target *Include default branch*.

| Ruleset | Rules | Bypass list |
| --- | --- | --- |
| `tada: only people change main` | *Restrict updates*, and nothing else | Repository admin, *For pull requests only* |
| `tada: pull requests` | *Restrict deletions*; *Block force pushes*; *Require signed commits*; *Require a pull request* with 1 approval, *Dismiss stale approvals*, *Require review from Code Owners* and *Require approval of the most recent push*; *Require status checks* with `check` from GitHub Actions **and** *Require branches to be up to date* | Empty |

On a product, do not make the rules by hand: `cmd/protection` makes them from the list of protected paths, with an exception for the owner's own pull requests, as [internal/protection](../../internal/protection/README.md#the-rules-on-github) describes. The test repository does not need that exception.

The rule for tags is not made by hand: the test in step 4 sets it, as `cmd/protection` does on a product.

In *Require status checks*, search for `check` with *Add checks* and choose the one from GitHub Actions. Without a named check, *Require branches to be up to date* does nothing.

GitHub switches on one more setting by itself: *Require an additional approval for unattributed Copilot pull requests* (`require_extra_approval_for_unattributed_changes` in the API). Leave it on. [GitHub's documentation](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets) (read 2026-12-21, public preview) describes it only for pull requests that **Copilot** opens without a person: they need one approval more. It says nothing about other apps. In the test, one approval was enough for tada's app; the test in step 4 fails if that changes.

## 3. The app

*Settings of your account → Developer settings → GitHub Apps → New GitHub App*:

1. Name: any that is free, such as `tada-` and your account. Homepage: the address of the tada repository.
2. *Webhook → Active*: **off**.
3. *Repository permissions*: *Contents* **Read and write**, *Pull requests* **Read and write**. *Checks*, *Actions* and *Commit statuses* **Read-only**, so that tada can [answer a failed check](../guide/decide.md#ask-for-a-change). *Metadata* is set to read by itself. Everything else stays *No access*, above all *Workflows* and *Administration*.
4. *Where can this GitHub App be installed?* **Only on this account**.
5. *Create*. Note the **Client ID**.
6. *Private keys → Generate a private key*. The browser downloads a `.pem` file. Never paste it into a chat or a ticket. Move it out of the downloads, to a place outside every repository that only you can read:

   ```bash
   install -d -m 700 ~/.config/tada && install -m 600 <downloaded file>.pem ~/.config/tada/github-app-test.pem && rm <downloaded file>.pem
   ```

7. *Install App → Install → Only select repositories*: the test repository, and nothing else. The address of the page that follows ends with the **installation number**. A list of repositories that was opened earlier may not show a new one: search for its name.

## 4. Show that it can do nothing else

```bash
GITHUB_TEST_REPOSITORY=<owner>/tada-promotion-test GITHUB_APP_ID=<client ID> GITHUB_APP_INSTALLATION=<number> GITHUB_APP_KEY=$HOME/.config/tada/github-app-test.pem GITHUB_OWNER_TOKEN=$(gh auth token) WAIT_FOR_APPROVAL=1 make github-contract-test
```

It opens a pull request on the test repository and waits up to 10 minutes for you to approve it. Then it shows that the app cannot merge it before or after your approval, push to `main`, add a workflow or make a rule, and that GitHub signs the commit. Before your approval, it brings the pull request up to date with `main`, as tada does after a merge. So the app has pushed last, and your approval must still be enough. `main` of the test repository needs two commits for this. It refuses a repository with another name.

A second part is about tags, and needs your own login (`GITHUB_OWNER_TOKEN`). It sets the rule `tada: only people push tags` on the test repository. Then it shows that the app cannot make, move or delete a tag, through the API or with git, nor make one with a release, and that you can. It deletes its tags. It passed on 2026-12-26 (TASK-46 [Tags on GitHub]).

Read the line `merge with an approval` in the output as well. It must say that updates of `main` are restricted. If it names a missing approval or check, the test fails, because it has not shown that *Restrict updates* works. Find the cause and run it again. If it asks for a second approval although you gave one, the setting for Copilot from step 2 also counts for tada's app. Then the owner alone cannot merge tada's pull requests, and must decide whether to switch it off.

**Install the app on a product only after this passes,** and after the rules of the product are set. Then show the same on the product:

```bash
PRODUCT=market-radar GITHUB_APP_ID=<client ID> GITHUB_APP_INSTALLATION=<number> GITHUB_APP_KEY=$HOME/.config/tada/github-app-test.pem make github-product-test
```

It stops if a rule is missing. It opens a pull request that changes no file and starts no CI, tries to merge it without an approval, to move `main` and to add a workflow, and closes it. Everybody who can read the repository sees that pull request. Run it again after a change of the app or of the rules. It passed on market-radar on 2026-12-21.

## 5. Give it to tada

| Setting of `integrations` | Value | In a cluster |
| --- | --- | --- |
| `GITHUB_APP_ID` | The client ID | `integrations.github.appID` |
| `GITHUB_APP_INSTALLATION` | The installation number | `integrations.github.installation` |
| `GITHUB_APP_KEY` | The file with the key | The Secret `github-app`, key `private.pem` |

Then set `integrations.enabled` to `true`. The client ID and the number are not secret; the key is.

**On the pilot,** the client ID and the number go into `pilot.env` in your private directory, and the key into `secrets.sops.yaml`. **Give the pilot a key of its own:** *Private keys → Generate a private key* on the page of the app. An app can have several, and then you can delete the one on your machine without stopping the pilot, and the other way round. This brings the file into the encrypted one, and shows nothing:

```bash
source dev/bind-tools.sh && jq -Rs . <downloaded file>.pem | SOPS_AGE_KEY_FILE=$PILOT_DIR/operator.age.key sops set --value-stdin $PILOT_DIR/secrets.sops.yaml '["github_app"]["private.pem"]'
```

Then delete the downloaded file: `shred -u <downloaded file>.pem`. The encrypted file is the only copy, and GitHub makes a new key at any time. [update-pilot.md](update-pilot.md#integrations-for-the-first-time) has the deployment.

## Let tada read checks, for an app from before 2026-12-28

Without these three rights, everything else works, but tada answers only comments and no failed check. `integrations check` then says `tada cannot answer failed checks`. *Nobody has done this with the real app yet.*

1. On the page of the app, under *Permissions & events → Repository permissions*, set *Checks*, *Actions* and *Commit statuses* to **Read-only**. Change nothing else, and save.
2. GitHub asks the owner of the installation to accept: *Settings of your account → Applications → Installed GitHub Apps → Review request*. Until then, the app keeps its old rights.
3. Wait ten minutes. The line is gone from `integrations check`.

**On the pilot, the end of a log is missing** in what the agent gets, because the firewall lets `integrations` reach only GitHub itself, and GitHub keeps logs elsewhere. The agent still sees the name of the check, the step that failed and the messages at the lines.

## Change the key

Once a year, and when somebody who had access leaves.

1. Generate a second key on the page of the app. Both work now.
2. Put it in the Secret `github-app`. Wait 5 minutes: a cluster needs a while to bring the change to the pod. No restart is needed.
   **On the pilot:** with the command of step 5, and `deploy/pilot/pilot secrets`. The service has the new key at once and does not restart. Then look whether GitHub takes it. It must say `GitHub answers and takes the credential`:

   ```bash
   PILOT_DIR=~/tada-pilot deploy/pilot/pilot ssh platform docker exec tada-integrations-1 integrations check
   ```

3. Wait until the log of `integrations` has shown no error for an hour, which is the longest life of a token. Then delete the old key on the page of the app, and your copies of both.

After you deleted the old key, run the check of step 2 once more. If you deleted the wrong one, it says `status 401`; make another key.

## When `GitHubUnusable` or `GitHubUnknown` fires

On the pilot, a timer asks GitHub every 5 minutes with the key of the service. `GitHubUnusable` comes after 12 minutes without success. Until it is repaired, approved changes wait; nothing is lost. The reason is in the journal:

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot ssh platform journalctl --unit tada-github --since -30min --no-pager
```

| It says | Then |
| --- | --- |
| `status 401` | GitHub does not know the key: it was deleted, or `GITHUB_APP_ID` in `pilot.env` is wrong. Or the clock of the server is wrong |
| `status 404` at `/app/installations/` | `GITHUB_APP_INSTALLATION` in `pilot.env` is wrong, or somebody removed the app |
| `suspended since` | Somebody suspended the app. If it was not you, see below |
| `status 422` or `404` for one repository | The app is not installed on it: *Configure → Only select repositories* |
| `the key of the GitHub App cannot be read` | `github_app/private.pem` is not a whole PEM file: step 5 again |
| `tada cannot answer failed checks` | No fault, and no alert: [three rights are missing](#let-tada-read-checks-for-an-app-from-before-2026-12-28) |
| `i/o timeout` or `context deadline exceeded` | GitHub is down ([githubstatus.com](https://www.githubstatus.com/)), or **it has new addresses.** The firewall lets `integrations` reach only those in [github-addresses.txt](../../deploy/pilot/platform/github-addresses.txt). Make that file again with the command in it, in a pull request. Until then, put the missing ones in `pilot.env`, such as `GITHUB_MORE_ADDRESSES=192.0.2.1,198.51.100.0/24`. Both need [`pilot setup` and the proof](update-pilot.md#3-docker-gvisor-sops) |
| `container ... is not running` | `ServiceDown` fires too: `docker logs tada-integrations-1` says why |

`GitHubUnknown` means that the check itself does not run: `systemctl list-timers tada-github.timer`.

## If the key was stolen

Do this at once, in this order:

1. *Settings of your account → Applications → Installed GitHub Apps → Configure → Suspend*. All tokens stop working.
2. Delete the key on the page of the app.
3. Look for what was done with it: branches and pull requests on the repository that no `promotion.opened` in the audit log of tada explains.
4. Make a new key, put it in the Secret or, on the pilot, in `secrets.sops.yaml` (step 5, then `pilot secrets`), and end the suspension.
