# definitions/

JSON/YAML schemas and example agent, pipeline, gate and tool definitions. These seed the `platform-config` repository and are used by tests and `dev/seed/`.

`environments/` says for each repository which toolchain, commands, services and date it needs; see [internal/environment](../internal/environment/README.md#add-a-repository).

`refused-files/` says how the types of work that tada refuses look in a change (R1, R2, R4 and R5 of [ADR-0006](../docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md)): `common.yaml` in every repository, and a file named after an environment for more. The [gates](../internal/gates/README.md) read both lists.

`products/` says for each product on GitHub what its branch rules need to know: owner and required checks. [internal/protection](../internal/protection/README.md) makes the rules.

`protected-paths/` lists the files that no agent may change: `common.txt` in every repository, `tada.txt` also in this one. After a change, run `make codeowners`, which writes `.github/CODEOWNERS`; `make test` fails when that was forgotten. See [ADR-0016](../docs/adr/0016-protected-paths-and-dogfooding-rules.md).
