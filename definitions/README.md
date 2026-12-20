# definitions/

JSON/YAML schemas and example agent, pipeline, gate and tool definitions. These seed the `platform-config` repository and are used by tests and `dev/seed/`.

`environments/` says for each repository which toolchain, commands, services and date it needs; see [internal/environment](../internal/environment/README.md#add-a-repository).

`protected-paths/` lists the files that no agent may change: `common.txt` in every repository, `tada.txt` also in this one. After a change, run `make codeowners`, which writes `.github/CODEOWNERS`; `make test` fails when that was forgotten. See [ADR-0016](../docs/adr/0016-protected-paths-and-dogfooding-rules.md).
