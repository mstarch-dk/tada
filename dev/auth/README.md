# dev/auth/

`make github-login-test` logs you in to tada (Think, Architect, Develop, Assure) with your real GitHub account, through Dex, as on the pilot. Everything else about the login is tested without GitHub, in `make auth-test` and `make dev-e2e`.

It starts a Postgres, Dex and `api` of its own, prints an address for your browser, and stops when you are logged in. It removes all of them afterwards.

## Once, before the first time

1. Open [github.com/settings/applications/new](https://github.com/settings/applications/new) and register an OAuth app:

   | Field | Value |
   | --- | --- |
   | Application name | `tada local login test` |
   | Homepage URL | `http://localhost:5557` |
   | Authorization callback URL | `http://localhost:5557/dex/callback` |
   | Enable Device Flow | leave it off: the device flow is between tada and Dex |

2. On the page of the app, choose **Generate a new client secret**.
3. Put both in `dev/.env.github-login`, which git ignores, with the id of your account. `https://api.github.com/users/<name>` shows the id:

   ```text
   GITHUB_CLIENT_ID=...
   GITHUB_CLIENT_SECRET=...
   GITHUB_USER_ID=...
   ```

   `chmod 600 dev/.env.github-login` keeps it from other users of the machine.

The app of the pilot is another one, with the address of its own Dex.
