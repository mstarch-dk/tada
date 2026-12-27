# Change the certificates for Temporal

[Contents for administrators](../admin/README.md)

For tada (Think, Architect, Develop, Assure): how a person makes, renews and withdraws the certificates with which Temporal and its clients know each other (threat [T24](../threat-model.md#t24-misuse-of-internal-services)).

Temporal has no logins of its own in our set-up. Instead, **every one of its ports refuses a caller without a certificate of our own CA**, also where no network policy exists, such as on the pilot servers with Docker. [deploy/temporal-certs.sh](../../deploy/temporal-certs.sh) makes one directory for each service, with `ca.crt`, `tls.crt` and `tls.key`:

| Name | Used by | In a cluster |
| --- | --- | --- |
| `temporal` | the server, also between its own parts | Secret `temporal-certificate-temporal` |
| `orchestrator-worker` | the only one of tada's services that uses Temporal | Secret `temporal-certificate-orchestrator-worker` |
| `temporal-ui` | the UI, which can only show | the same |
| `temporal-namespace` | the set-up job, and a person with the `temporal` command | the same |

**A certificate gives all rights in Temporal:** which service it belongs to is not checked. So give one only to a service that needs Temporal, and never to a sandbox, `api` or `model-gateway` ([ADR-0049](../adr/0049-which-connections-between-services-are-encrypted-and-who-may-use-temporal.md)).

## Make them

In a directory on the machine of the server administrator:

```bash
deploy/temporal-certs.sh temporal-certificates orchestrator-worker temporal-namespace temporal-ui
```

Each service gets only its own directory. **`ca.key` goes to no server:** whoever has it can make a certificate. Keep the directory encrypted.

## Renew them

A certificate is valid for one year, and the CA for ten. Run the same command again: it replaces what ends within 30 days and keeps the rest. Then bring the new files to the services.

- Temporal reads its files again every minute, and `orchestrator-worker` at each new connection. They need no restart.
- Restart `temporal-ui`.

## Withdraw one, or replace the CA

There is no list of withdrawn certificates. When a key was stolen, or a service may no longer use Temporal, replace the CA: move the old directory away, run the command again, bring all files to the services, and restart Temporal and its clients together. Workflows wait in the meantime and go on afterwards.

## In the local stack

`make dev-up` and `make kind-deps` make the files in `dev/.temporal-tls/`, which git ignores. To replace the CA, delete that directory and run the command again; in kind, `make kind-app` then gives the services new pods, and in compose `make dev-down` and `make dev-app-up` do.
