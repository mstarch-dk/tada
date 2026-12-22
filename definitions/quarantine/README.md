# definitions/quarantine/

Tests of each repository that sometimes fail for no reason of the change. When one of them fails, tada (Think, Architect, Develop, Assure) lets the change go on and tells the approver. Why: [ADR-0034](../../docs/adr/0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md#quarantine).

One file for each repository, named after its [environment](../environments), such as `market-radar.yaml`:

```yaml
- test: example.com/shop/internal/cart.TestTotals
  reason: Compares two times, and fails about once in 50 runs when the clock is slow.
  since: 2026-12-22
```

- **Only a person adds or removes an entry,** with a reviewed pull request. No agent may change this directory.
- `test` is the exact name as in the report of the gate, without patterns.
- `reason` is shown to every approver whose change hits this test. Say what is unstable, and never paste a secret.
- **A listed test must still run.** A change that skips, renames or removes it fails its gate.
- **While a test is on the list, nothing stops a change that breaks what it covers.** Repair the test and remove the entry.

`make test` refuses a file with a mistake or without an environment.
