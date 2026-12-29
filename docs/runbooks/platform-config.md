# Release definitions, and change the key

[Contents for administrators](../admin/README.md)

For tada (Think, Architect, Develop, Assure): how the owner releases a version of the agents, pipelines, gates, prompts and guides in the repository `platform-config` on Forgejo, and what to do when the key changes or a version is refused. Why it works this way is in [ADR-0036](../adr/0036-the-owner-signs-each-version-of-the-definitions.md).

**On the pilot since 2026-12-28,** when the owner signed version 1: [the first time](update-pilot.md#definitions-and-tools-for-the-first-time).

## Release a version

1. **Merge the change** into `main` of `platform-config` in Forgejo. For the proposal of somebody else, approve it first. Nobody can approve their own, so an administrator of Forgejo can merge without an approval.
2. **Sign it,** in a clone of `platform-config`, with your login for Forgejo. On the pilot, the clone is of `http://10.78.0.1:3000/tada/platform-config.git`, with the VPN on:

   ```bash
   tada definitions sign --key ~/.ssh/tada-definitions <directory of the clone>
   ```

   It checks the definitions, shows everything that changed since the last version, and asks. **Read the difference: your signature is the approval that counts.** Then it makes the tag `v<number>` and pushes it.
3. **Look whether it arrived.** `orchestrator-worker` looks once a minute. Its log says `definitions: stored version 7`, or `definitions: refused v7:` with the reason. The next run follows it.

On the pilot, a refused version also [sends a mail](../admin/alerts.md#definitionsrefused).

**What a version changes for the runs:**

- **A run that begins follows the newest version,** and keeps it to its end, also after a restart of tada. The manifest of the run names it.
- **Runs that have begun do not change.** To bring one to the new version, stop it and start it again.
- **A run that waits to begin is checked against the version of that moment.** If that version no longer allows its model or its type of work, the run ends and says so.
- **Without a version that can be used, no run begins.** `tada start` says why, and so does the release of an item. Released items stay in the queue.

**After an update of tada that changed `definitions/`,** copy the folders `agents`, `gates`, `guides`, `pipelines` and `prompts` of that version of tada into your clone, open a pull request, and go through the same steps. Until you sign, runs follow the version from before.

**The update and the version can come in either order.** A tada that is too old for a version refuses it, goes on with the one before, and stores it by itself after the update. A tada that is too new for the version in force begins no run until you sign one that fits.

**To go back to an old version,** bring its content into `main` again, and sign that with the next number. Nothing else can go back.

## Make a key

On your own machine. With a security key, each signature needs a touch:

```bash
ssh-keygen -t ed25519-sk -C "tada definitions" -f ~/.ssh/tada-definitions
```

Without one, use `-t ed25519` with a passphrase. Do not add the key to an SSH agent, because every program on your machine could then sign with it. Do not use it for anything else.

The file that `DEFINITION_SIGNERS` names has one line for each key: a name, the versions that it may sign, and the public key.

```text
martin 1- ssh-ed25519 AAAA...
```

`orchestrator-worker` and `api` read the file when they start. **On the pilot,** the file is `definition-signers` in your private directory, and this brings it to the server and restarts both:

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot secrets
```

## Change the key, or replace a lost one

1. Make a new key.
2. End the old line at the last version that you signed, and add the new key from the next number on:

   ```text
   martin 1-41 ssh-ed25519 AAAA...
   martin 42- ssh-ed25519 AAAA...
   ```

3. Deploy the file, and restart `orchestrator-worker` and `api`. On the pilot, `pilot secrets` does all of it.

**Keep the old line.** Without it, tada no longer trusts the versions that the old key signed. Runs that follow one of them stop, and none begins if it is the newest.

## The key was stolen

1. [Stop all runs](stop-runs.md).
2. Change the key as above. The old line ends at the last version that **you** signed.
3. Compare the versions in Postgres with yours: `SELECT version, commit_sha, sha256, created_at FROM definition_versions ORDER BY version`.
4. If there is a version that you did not sign, delete its row as the administrator of the database, and its tag in Forgejo. Find out how the thief got into Forgejo or Postgres.

## A version was refused

| The log says | Do |
| --- | --- |
| `it has no signature`, `no SSH signature` | Somebody made the tag by hand. Delete it and sign with the command |
| `the key … may not sign version …` | It is not in the file, or not for this number. If you do not know the key, somebody else can push tags: compare the rules with [protection check](protected-paths.md) |
| `its commit is not on main` | Merge it first, then sign again |
| `the definitions have the SHA-256 …` | The commit has another content than what was signed. Use the command, which computes it |
| `this version of tada cannot use it` | The lines below it say what is wrong. If the version needs something that this tada does not have, such as a check or a step, update tada: it then stores the version by itself |
| `version … exists already` | A version never changes. Sign the next number |

## No run begins

| tada says | Do |
| --- | --- |
| `there is no such version of the definitions` | Nobody signed one yet, or `orchestrator-worker` could not copy it: its log says why. [Release a version](#release-a-version) |
| `nobody can sign the definitions here` | The service has no file with the keys. [Bring it there](#make-a-key), also to `api` |
| `this tada cannot follow the definitions of version …` | tada was updated and no longer knows something in that version. Sign a version with the definitions of this tada, or go back to the tada from before |
| `a version of the definitions in Postgres is not what the owner signed` | [Go on here](#a-run-says-that-a-version-is-not-what-the-owner-signed) |

## A run says that a version is not what the owner signed

`a version of the definitions in Postgres is not what the owner signed`: somebody changed or added a row without the key, or a line is missing in the file of `DEFINITION_SIGNERS`. If it is the newest version, no run begins until this is repaired. If it is an older one, only the runs that follow it stop.

1. Look at the file first: was a line removed or shortened?
2. If not, this is an incident ([threat T17](../threat-model.md#t17-tampering-with-definitions-gates-or-eval-cases)). [Stop all runs](stop-runs.md), and find out who wrote the row.
3. Delete the row as the administrator of the database. If its tag is still in Forgejo, `orchestrator-worker` stores the right version again within a minute.
