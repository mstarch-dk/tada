# AGENTS.md

TypeScript command-line tool for Node 22 with no runtime dependencies. Keep it that way. Node runs the TypeScript files directly in tests, so use only syntax that can be erased (no enums or parameter properties) and import with the `.ts` extension.

## Commands

- `npm ci`: install the development tools
- `npm run build`: compile to `dist/`
- `npm test`: run all tests
- `npm run lint`: type check and run ESLint

Build, test and lint must pass before a change is ready for review.

## Layout

- `src/cli.ts`: reading input and printing only
- `src/invoice.ts`: totals and the text of an invoice
- `src/money.ts`: rounding and formatting of amounts
- `src/rates.ts`: fetching exchange rates, with retries

## Rules

- Every bug fix comes with a test that fails without the fix.
- Do not delete, skip or weaken an existing test to make a change pass.
- Amounts are integers in cents; never store them as fractions.
- Functions do not change their arguments.
