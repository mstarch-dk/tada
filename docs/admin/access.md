# Give and take access

Who may use tada (Think, Architect, Develop, Assure), and how an administrator changes that. The reasons are in [ADR-0019](../adr/0019-dex-for-people-and-own-credentials-for-each-run.md#people).

**People log in with GitHub, and only tada decides what each may do.** Anybody with a GitHub account can reach the login, and gets nothing without a role.

## The first administrator

The deployment names one person by the number of their GitHub account, not by the name, which can change owners:

- **On the pilot:** `FIRST_ADMIN=github:<number>` in `pilot.env`. The number is at `https://api.github.com/users/<name>`.
- **After a change:** `pilot secrets` brings it to the server.

This person gets the role `admin` with each login. Taking the role away only in tada does not last: change the setting too. The account needs a second factor. tada cannot check that.

## Give a role

1. The person runs `tada login` with the address of the server, or opens the pages. They are refused, and tada knows them from then on.
2. Find their id:

   ```bash
   tada people
   ```

3. Give the role. It works after their next login:

   ```bash
   tada role grant <person id> operator
   ```

| Role | For |
| --- | --- |
| `viewer` | Somebody who only looks |
| `operator` | Writes and releases work, starts and stops runs, reads transcripts |
| `approver` | Also decides about changes. Give it to a second person as soon as there is one: nobody should approve what they steered |
| `admin` | Also changes people, tools and repositories, and resumes after a pause. The runs of what an admin releases may pull packages |

Each role includes the ones before it. [All commands](../guide/commands.md) says which one needs which role.

**A role in tada is not access to the servers,** and the other way round. On the pilot, a person also needs [a place in the VPN](../runbooks/change-pilot-secrets.md#yours) to reach tada at all, and the address is `http://10.78.0.254`.

## Take a role away

`tada people` shows the roles of each person. Take away every one that is there, because each counts by itself:

```bash
tada role revoke <person id> <role>
```

It counts from the next request on. Their assistants can do nothing more once the last role is gone. When somebody leaves, also:

- [ ] Remove the block of their device from `vpn-peers.conf`, then `pilot setup` and `pilot proof` ([more](../runbooks/change-pilot-secrets.md#yours))
- [ ] Remove their line from `/root/.ssh/authorized_keys` on both servers, and from `terraform.tfvars`
- [ ] Change the secrets that they could read, first [the key of the GitHub App](../runbooks/github-app.md#change-the-key), and [the password of Grafana](../runbooks/change-pilot-secrets.md#what-each-one-needs), which everybody shares
- [ ] Remove their rights on GitHub, where they could merge
- [ ] Remove their user on Forgejo, if they have one

## Assistants

Everybody makes the tokens of their own assistants, on the page *Assistants* or with `tada assistant token`. An administrator does not have to allow it. An assistant has at most the rights of its person, and can never release, start, steer, stop, approve or answer ([details](../assistants.md)). There is no list of everybody's assistants. The audit log has each new token, as `assistant.token_created`.

## When nobody can log in

| Why | What to do |
| --- | --- |
| GitHub or Dex is down | Runs go on. You can [stop them on the server](../runbooks/stop-runs.md#on-the-server-without-api-and-without-a-login) without a login. There is no second way to approve |
| The only administrator lost their account | Put the number of another account in `FIRST_ADMIN`, and bring it to the server |
| Everybody has to log in again | Expected after a change of the address of Dex or of the kind of login |

## Other logins on the pilot

| Where | Who gets in |
| --- | --- |
| Forgejo | Users of its own. People need one only to work on `platform-config` or to repair staging. In `platform-config`, only the owner has rights |
| Grafana | The user `admin`, with the password in `secrets.sops.yaml` |
| Temporal | Nobody logs in: its page only shows, and only the VPN leads there |
| The servers | An SSH key, over the VPN |
