# ADR-0054: A core that names no product host, and a provider for each

- **Status:** Accepted
- **Date:** 2027-01-02
- **Deciders:** Martin Starch
- **Not built:** a repository names its host (68.3 [Repository names its host]), the hard minimum and what is shown (68.4 [Abilities and the hard minimum]), and Forgejo as a product (68.5 [Forgejo provider])

## Context

tada (Think, Architect, Develop, Assure) delivers its work as pull requests in the repository of a product, and a person merges there. GitHub is the first such **product host**. Projects also live elsewhere. [The study](../research/product-hosts.md) found that the calls are the small part. The large part is the rules that keep tada from merging, because each host has its own.

## Decision

**The core knows a product host only through a contract. Each host is a provider: Go code in `internal/producthost`, compiled into tada.** This is the pattern of [ADR-0053](0053-a-core-that-names-no-language-and-a-provider-for-each-ecosystem.md), with these rules:

1. **Exactly one provider counts for a repository,** the one of the host that the repository names. The server administrator sets up the hosts with their addresses and credentials, so nobody can send a credential to another address through a page.
2. **There is a hard minimum.** tada refuses a host where its own account could merge, push to `main` or push tags. If tada cannot see that, it counts as not met.
3. **Everything else may be missing, and is shown:** an up-to-date branch before the merge, the owner's approval of protected files, what CI can reach, results of CI, signed commits and drafts. Where a missing rule protects the product, the approval in tada stays.
4. **No provider can merge or approve.** Each has its own list of calls that may change something, and a test fails on any other.
5. **Only `integrations` opens a host.** The check of the rules by the owner, and the look at what CI can reach, have contracts and credentials of their own.
6. **A provider is a protected path,** because it works with the credential for products.
7. **A test keeps the core clean.** It takes its words from the providers.

Forgejo as [staging](0010-forgejo-as-staging-layer-with-github-as-product.md) is not a product host. [ADR-0025](0025-a-small-private-github-app-is-tadas-only-credential-for-github.md) has the credential and the rules for GitHub.

## Consequences

- **A host is added in one place,** and needs a new version of tada and a review by a person.
- **Each host needs its own proof that tada cannot merge,** with a real account on a real host.
- **The providers so far resemble each other.** A host with other ideas, such as GitLab, can still change the contract.

## Alternatives considered

- **Providers as programs of others.** They would hold a credential that can write to products.
- **A ready library for many hosts.** It covers the calls, and not the rules.
- **Accept a host without the minimum, with a warning.** Then only tada's own code would stand between an agent and `main`.

## Revisit trigger

- A host that is needed cannot meet the minimum.
- A third host does not fit the contract.
