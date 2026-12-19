# Security

tada is in early development and has no release. There is no supported version and no hosted service. What can attack it, and which controls are still missing, is in the [threat model](docs/threat-model.md).

## Report a vulnerability

Use **Report a vulnerability** on the repository's Security tab. Please do not open a public issue or pull request. If the button is missing, open an issue that asks for a private contact, without details.

## Not a vulnerability

- **Passwords in `dev/` and `deploy/helm/values-kind.yaml`.** They are for the local stack only. The compose stack listens on `127.0.0.1`.
- **Defects in `dev/fixtures/`**, among them an SQL injection. They are seeded on purpose, to test agents and gates.
- **Keys and tokens in `docs/research/`.** They are placeholders made for the tests.
