# Get started

From no access to your first change, in tada (Think, Architect, Develop, Assure). [What tada is](../introduction.md) explains the way of the work first.

**You can do almost everything in two ways:** on the pages in a browser, or with the command line `tada`. Only on the pages: releasing items, answering requests, approving a plan. Only on the command line: starting an agent, steering a run, stopping it, and reading a transcript.

*On the pilot, the pages are at `http://10.78.0.254`, inside the VPN. The browser says "not secure", which is expected: the VPN encrypts. Open them only while the VPN is on.*

## 1. Get access

1. Ask an administrator for the address of tada, and for the command line. There is no download: somebody builds it with `make build`, and it is one file, `bin/tada`.
2. Set the address, for example in the profile of your shell:

   ```bash
   export TADA_API=http://10.78.0.254
   ```

   This is the pilot.

3. Log in with your GitHub account. The command shows an address and a code:

   ```bash
   tada login
   ```

4. **The first login is refused,** because you have no role yet. tada now knows you, so tell the administrator to [give you one](../admin/access.md#give-a-role), and log in again.
5. See what you may do:

   ```bash
   tada whoami
   ```

A session ends after 12 hours, or after 1 hour without use. An approval needs a login of the last hour. **Never confirm a login that you did not start yourself.**

In a browser, open the address of tada and log in there. The [roles](README.md#which-role-may-do-what) are the same.

## 2. Say which repository

Commands about the backlog need the repository. In a checkout, tada takes the remote `origin`. Anywhere else, set it, or add `--repo <owner/name>`:

```bash
export TADA_REPOSITORY=acme/go-stockroom
```

## 3. Write your first item

Take a small bug that a test can show:

```bash
tada item create "Totals ignore the discount" --type bug --priority high --description "An order with a discount shows the full price in the summary." --ac "The total of an order with a discount is right" --ac "A test covers it"
```

It answers with a number, such as `GS-1`. On the pages: *Backlog*, your repository, *New item*. Nothing starts yet. [The backlog](backlog.md) says what makes a good item.

## 4. Let tada do it

- **On the pages:** open the item, choose *Release to tada*, read what the agent will get, and release it. It begins by itself if an administrator has [switched that on](../runbooks/stop-runs.md#let-tada-start-released-items) for the repository.
- **On the command line:** a start needs the long id of the item, not its number. `tada item view GS-1` shows it as `Id`:

  ```bash
  tada start --pipeline bugfix <id of the item>
  ```

  Without `--pipeline bugfix`, tada takes its [general pipeline](runs.md#which-pipeline), which does not run with a real model yet.

The command follows the run until it ends. Ctrl-C ends only the following, not the run. [Runs](runs.md) says what you see and what you can do meanwhile.

## 5. Decide

When the change is finished, an approver decides. On the pages: *Runs*, the run, and then *Decision* at the end. On the command line:

```bash
tada review <run id>
```

[Decide about a change](decide.md) says what to look at. After an approval, tada opens a pull request on GitHub, and a person merges it there.

## Next

- [The backlog](backlog.md): several items, order, larger goals, and plans that an agent makes
- [Work with an assistant](../assistants.md): let Claude Code write and read items for you
- [All commands](commands.md)

To try all of this without a real model and without cost, use the [local stack](../dev-setup.md#try-tada-as-a-user).
