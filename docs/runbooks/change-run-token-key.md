# Change the key for run tokens

[Contents for administrators](../admin/README.md)

For tada (Think, Architect, Develop, Assure): how a person changes the key with which `orchestrator-worker` signs run tokens ([ADR-0019](../adr/0019-dex-for-people-and-own-credentials-for-each-run.md#runs)), while runs are active. Nothing has to be restarted and no run notices it.

`make credentials-test` runs the commands below, exactly as they are written here, while a run uses model-gateway.

**The order matters:** the services must know the new public key before a token is signed with it, and the old one until the last old token has expired.

Work in an empty directory that only you can read (`umask 077`), with the two files that are in use:

| File | Who reads it | Where it is in a cluster |
| --- | --- | --- |
| `private.pem` | `orchestrator-worker` | Secret `run-token-signing-key` |
| `public.pem` | `model-gateway`, and `mcp-gateway`, which gives it to agentgateway | ConfigMap `run-token-keys` |

## 1. Make a key, and let the services accept both

<!-- commands: add -->
```bash
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out new.pem
openssl pkey -in new.pem -pubout >> public.pem
```

Put `public.pem` in the ConfigMap. **Wait 5 minutes:** a cluster needs a while to bring the change to the pods.

## 2. Sign with the new key

<!-- commands: switch -->
```bash
mv new.pem private.pem
```

Put `private.pem` in the Secret. **Wait 2 hours and 5 minutes:** that is the longest lifetime of a token, plus the time for the change to arrive.

## 3. Forget the old key

<!-- commands: forget -->
```bash
openssl pkey -in private.pem -pubout > public.pem
```

Put `public.pem` in the ConfigMap again, and delete your copies of the files.

## If the key was stolen

Whoever has it can be any active run, so do not wait. Do steps 1, 2 and 3 at once. Runs that are active lose access to models and tools with their old token and fail; start them again.

## In the local stack

The files are in `dev/.run-token/`. Compose sees a change at once; for kind, run `make kind-app` after each step.
