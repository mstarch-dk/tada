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
3. **Look whether it arrived.** `orchestrator-worker` looks once a minute. Its log says `definitions: stored version 7`, or `definitions: refused v7:` with the reason.

On the pilot, a refused version also [sends a mail](../admin/alerts.md#definitionsrefused).

Runs do not use these versions yet. They use the definitions in the binary of tada, and their manifest names the versions with the same text.

**After an update of tada that changed `definitions/`,** copy the folders `agents`, `gates`, `guides`, `pipelines` and `prompts` of that version of tada into your clone, open a pull request, and go through the same steps.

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

`orchestrator-worker` reads the file when it starts. **On the pilot,** the file is `definition-signers` in your private directory, and this brings it to the server and restarts the worker:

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

3. Deploy the file, and restart `orchestrator-worker`. On the pilot, `pilot secrets` does both.

**Keep the old line.** Without it, tada no longer trusts the versions that the old key signed, and stops the runs.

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
| `this version of tada cannot use it` | The lines below it say what is wrong. If the language is newer than tada, update tada: it then stores the version by itself |
| `version … exists already` | A version never changes. Sign the next number |

## A run says that a version is not what the owner signed

`a version of the definitions in Postgres is not what the owner signed`: somebody changed or added a row without the key, or a line is missing in the file of `DEFINITION_SIGNERS`. No run begins until this is repaired.

1. Look at the file first: was a line removed or shortened?
2. If not, this is an incident ([threat T17](../threat-model.md#t17-tampering-with-definitions-gates-or-eval-cases)). [Stop all runs](stop-runs.md), and find out who wrote the row.
3. Delete the row as the administrator of the database. If its tag is still in Forgejo, `orchestrator-worker` stores the right version again within a minute.
