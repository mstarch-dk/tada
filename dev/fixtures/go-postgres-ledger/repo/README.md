# ledger

Keeps account balances in Postgres and moves money between accounts.

```bash
make build
export DATABASE_URL='postgres://postgres:ledger@localhost:5432/postgres?sslmode=disable'
bin/ledger open alice 1000
bin/ledger open bob 0
bin/ledger transfer alice bob 250
bin/ledger find ali
```

Amounts are whole cents.
