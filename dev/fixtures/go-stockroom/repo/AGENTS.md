# AGENTS.md

Go command-line tool with no dependencies outside the standard library. Keep it that way.

## Commands

- `make build`: build `bin/stockroom`
- `make test`: run all tests
- `make lint`: run golangci-lint, which also checks formatting

All three must pass before a change is ready for review.

## Layout

- `cmd/stockroom/`: flags and output only
- `internal/inventory/`: the stock list and its CSV format
- `internal/page/`: splitting a report into pages
- `internal/supplier/`: fetching supplier price lists, with retries

## Rules

- Every bug fix comes with a test that fails without the fix.
- Do not delete, skip or weaken an existing test to make a change pass.
- Return errors with context; never discard them.
- Quantities are never negative.
