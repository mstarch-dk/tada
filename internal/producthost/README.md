# internal/producthost

A **product host** is where a product lives, and where people merge. tada (Think, Architect, Develop, Assure) delivers its work there as a pull request. All that it knows about such a host is in one provider, as [internal/language](../language/language.go) has one for each language. The [promotion](../promotion/README.md) uses only the contract. The decision is [ADR-0054](../../docs/adr/0054-a-core-that-names-no-product-host-and-a-provider-for-each.md).

| Part | Does |
| --- | --- |
| [producthost.go](producthost.go) | The contract `Host`, and the types for a pull request, a comment and a check |
| [abilities.go](abilities.go) | What a host has to hold or can do, and `Judge`, which decides what a missing ability means |
| [github](github/github.go) | GitHub, with the tokens of its app, signed commits, GitHub Actions and the rules |
| [forgejo](forgejo/forgejo.go) | Forgejo, with the stand-in for GitHub in development and tests. A real one is refused, until tada sees the rules for tags there |
| [rest](rest/rest.go) | The calls that both have in the same form |
| [hosts](hosts/hosts.go) | Reads [the file of the server administrator](../../docs/admin/repositories.md#several-product-hosts), with the name, kind and addresses of each host |
| [producthosts](producthosts/producthosts.go) | The list of providers, and `Open`, which opens the hosts of the configuration |

## What to know

- **The core names no host.** `TestCore` takes its words from the providers and searches the code. Its exceptions name the task that removes them, and the test fails when one is no longer needed.
- **No provider can merge or approve.** `TestWrites` calls everything that each provider has, and compares what it changes with a list for that provider. `TestNothingMerges` in [internal/promotion](../promotion/README.md) reads all code for such an address.
- **An ability is met, missing or unseen.** A provider reports what it found about each one for this repository now, and why. What it does not report counts as unseen, and unseen never counts as met. So a new provider begins with a refusal, and not with green.
- **`Judge` has three answers:**

  | Without it | Abilities |
  | --- | --- |
  | tada delivers nothing, also not with an approval | Its account cannot merge, cannot push to `main`, cannot push tags |
  | Each change needs an approval in tada | A branch has the newest `main` before a merge; the owner approves protected files; the rules are complete; CI reaches nothing secret |
  | It is only shown | Results of CI with a reason; signed commits; drafts |

- **The stand-in has no product,** so the minimum does not count there, and each change needs an approval. It comes only from the variable `GITHUB_TOKEN`, and only with an address on this machine or a name without a dot. The file of the hosts cannot choose it.
- **Only `integrations` may open a host,** because it alone has the credential.
- **The database has only the name of a host,** in `repositories.product_host`. Host and name together are unique. `repository_named` in Postgres finds a repository by the name that somebody gives: the one in staging first, and one on a host only if no second repository has it.
- **Each host has a keeper of its own** in `integrations`, so a host that hangs holds up no other.
- **Signing is optional.** A host with `Signer` makes the commits of tada itself. Without it, the commits are as tada pushed them.
- **The rules on the product** that the owner checks with `cmd/protection`, and the secrets of CI that `env-builder` reads, have contracts and credentials of their own.
- **Providers are protected paths,** because they hold the credential for products. No agent changes one, and the owner approves each change.

The plan for a full Forgejo and other hosts is in [the study](../../docs/research/product-hosts.md).
