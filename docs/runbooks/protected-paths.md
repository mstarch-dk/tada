# When the rules of a git host differ from the list

[Contents for administrators](../admin/README.md)

For tada (Think, Architect, Develop, Assure): what the owner does when an alert says that the rules on the pilot's Forgejo or on GitHub are not those of the [list of protected paths](../../definitions/protected-paths/) ([ADR-0016](../adr/0016-protected-paths-and-dogfooding-rules.md)). The rules, not tada's own code, stop an agent that changes a protected path. So a difference is a hole until somebody closes it.

On the platform server, the timer `tada-protection` runs `protection check` every 15 minutes ([protection.sh](../../deploy/pilot/platform/protection.sh)). It checks every repository on Forgejo and every product in [definitions/products](../../definitions/products/) on GitHub. It writes metrics, and three alerts read them:

| Alert | Means |
| --- | --- |
| `ProtectionDiffers` | One rule is not as the list says. The mail names the host, the repository and what differs, one alert for each difference |
| `RulesetChanged` | Somebody changed a ruleset on GitHub in the last 24 hours. It also fires when nothing differs any more, because a rule may have been lifted and set again between two checks |
| `ProtectionUnknown` | No check has passed for an hour. Nobody knows whether the rules hold |

## First: stop the runs

If a rule on a repository with runs is missing, **stop the runs on that repository** ([stop-runs.md](stop-runs.md)) before you look further. An agent could otherwise push a protected path or a workflow while you look.

## See what differs

The same check from your machine, with your own login at GitHub. It shows the exceptions too:

```bash
make protection-check
```

What the timer saw, with the reason when it failed:

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot ssh platform journalctl --unit tada-protection --since -2h --no-pager
```

Check again now, without waiting for the timer:

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot ssh platform systemctl start tada-protection.service
```

## Set the rules again

Find out first who changed the rule and why: on GitHub in **Settings → Rules → Rulesets → History** of the ruleset; on Forgejo in the log of the server. A change that nobody made on purpose is an incident: [threat model, T17](../threat-model.md#t17-tampering-with-definitions-gates-or-eval-cases).

- **GitHub.** Only the owner, with the owner's own login: `GITHUB_TOKEN=$(gh auth token) go run ./cmd/protection apply-github market-radar`. A missing or wrong `.github/CODEOWNERS` goes back through a pull request with the output of `go run ./cmd/protection codeowners market-radar`.
- **Forgejo.** With the token of `tada-run-admin`, which can write rules. The check's own token cannot:

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot ssh platform 'cd /opt/tada/deploy/pilot/platform && set -a && . /etc/tada/pilot.env && . /etc/tada/images.env && set +a && docker compose run --rm --no-deps --no-TTY --env FORGEJO_TOKEN=$(sed -n "s/^FORGEJO_RUN_ADMIN_TOKEN=//p" /run/tada/env/orchestrator-worker.env) protection protection apply-forgejo <owner>/<name>'
```

For `platform-config`, only the owner may approve and merge definitions. On the pilot, the command takes their user from `FORGEJO_OWNER` in `pilot.env`; elsewhere, add `--env FORGEJO_OWNER=<your user>`.

If the check still says `tada-bot is not on the list of who …` after that, `tada-bot` may not write to the repository: Forgejo then leaves it out of the rule and gives no error. Give it the right in Forgejo under **Settings → Collaborators** of the repository (*Write*, never *Administrator*), and run the command again.

A rule that should not be there stays after `apply-forgejo`, because only a person can say why it is there. Remove it in Forgejo. Then check again. The alert ends with the next check that finds no difference.

A repository on Forgejo that nobody needs, such as one made for a test, can be deleted instead.

## When `ProtectionUnknown` fires

The journal says why the check failed:

| Message | Do |
| --- | --- |
| `secrets.sops.yaml has no protection/…` | Add the token: [change-pilot-secrets.md](change-pilot-secrets.md#the-tokens-of-the-check) |
| `status 401` from `api.github.com` | The GitHub token has expired or was revoked. Make a new one, as above |
| `status 401` or `403` from `forgejo` | `pilot forgejo-tokens` |
| `the token may not see who has an exception` | The GitHub token lacks *Administration: read* |
| Anything else | Forgejo or GitHub did not answer. If it lasts, look at `ServiceDown` and the firewall |

The check never counts a host that does not answer as "no difference": it then writes no metrics, and the old ones age until this alert fires.
