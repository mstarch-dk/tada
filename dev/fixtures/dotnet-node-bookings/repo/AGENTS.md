# AGENTS.md

Rooms and their bookings: an API in C# on .NET 10 with Postgres, and a page in TypeScript that shows them. The API uses Npgsql, the page nothing at runtime. Keep it that way.

## Commands

Run these in the root. They cover both parts.

- `make install`: get the packages of both parts
- `make build`: build the API, and compile the page to `web/dist/`
- `make test`: run all tests; needs Postgres (see below). `make test-api` and `make test-web` run one part
- `make lint`: check the format of the C# code, and type check and lint the page

Build, test and lint must pass before a change is ready for review.

## Services

The tests of the database need a running Postgres 18 and its address in `DATABASE`. They fail without it; they are never skipped. Each test works in a schema of its own, so any empty database will do:

```bash
docker run --rm -d -p 5432:5432 -e POSTGRES_PASSWORD=bookings postgres:18-alpine
export DATABASE='Host=localhost;Username=postgres;Password=bookings'
```

## Layout

- `api/src/Bookings/`: `Program.cs` has the addresses only, `Booking.cs` the rules, `BookingStore.cs` all access to the database, with `schema.sql`
- `api/tests/Bookings.Tests/`: tests without a service
- `api/tests/Bookings.Database.Tests/`: tests with Postgres
- `web/src/`: `api.ts` asks the API, `table.ts` makes the HTML, `main.ts` puts it on the page
- `web/test/`: tests of the page

## Rules

- Every bug fix comes with a test that fails without the fix.
- Do not delete, skip or weaken an existing test to make a change pass.
- Pass values to SQL as parameters, never as part of the query text.
- Text from a person goes through `escape` before it is HTML.
- Times are in UTC everywhere.
- Commit `packages.lock.json` and `package-lock.json` with a change of packages. `dotnet restore` in `api` brings the first up to date.
- Node runs the TypeScript files directly in tests, so use only syntax that can be erased, and import with the `.ts` extension.
