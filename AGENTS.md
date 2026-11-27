# AGENTS.md

A hexagonal-architecture Go service. The **Task** example domain shows every layer end to end; its language lives in `GLOSSARY.md`, and the reasons behind non-obvious choices live in `docs/adr/`. Read the ADRs before changing tooling, wiring, or the test setup.

Run `task` to list every repo action. In prose, call these **Taskfile targets**: "Task" always means the domain concept.

## The dependency rule

Imports point inward only:

| Package | Holds | May import |
|---|---|---|
| `internal/domain/<aggregate>` | Aggregates, invariants, domain errors | stdlib only |
| `internal/app` | Application services (use cases), driven ports, app errors | domain |
| `internal/adapters/driving/*` | Inbound adapters (HTTP) | app, domain |
| `internal/adapters/driven/*` | Outbound adapters (memory, Postgres) | app, domain |
| `cmd/server` | The **composition root**: picks an adapter for each port | everything |

- Driven ports are interfaces in `internal/app`, beside the service that consumes them. Driving ports are the service's exported methods.
- Rules live in the domain. Services orchestrate: load → check version → call the aggregate → save, inside `Transactor.WithinTx`.
- Wiring is explicit code in `cmd/server` (ADR 0002). New dependencies arrive as constructor parameters.

## Errors

Domain and app code return sentinel errors (`task.ErrInvalidTransition`, `app.ErrNotFound`, …). Driven adapters translate their own failures into the `app.Err*` sentinels so storage errors stay inside the adapter. The HTTP adapter turns errors into RFC 9457 Problem Details through one table, `errorStatuses` in `internal/adapters/driving/httpapi/errors.go`: every new sentinel gets a row there.

## Generated code

Generated code is committed and regenerated with `task generate`; edit the source, never the output:

- `api/openapi.yaml` → `internal/adapters/driving/httpapi/gen/` (oapi-codegen strict server, ADR 0001)
- `internal/adapters/driven/postgres/queries/*.sql` + `migrations/` → `internal/adapters/driven/postgres/db/` (sqlc)

`task generate:check` fails CI when output is stale.

## Tests

- **Contract suite**: `internal/app/apptest` defines what every implementation of a driven port must do. Each adapter's test calls it, so memory and Postgres behave identically. Behaviour changes to a port start as a failing contract test.
- Application service tests run against the memory adapters.
- Postgres tests skip without `DATABASE_URL` and fail without it when `REQUIRE_DATABASE` is set (ADR 0003). `task test:integration` runs them locally; `task test` runs everything in Dagger.
- Done means `task ci` is green.

## Recipes

### Add an action to an existing aggregate

1. Failing domain test in `internal/domain/<aggregate>/`, then the method. Successful actions call `touch` so Version increments.
2. Service method in `internal/app` built on `mutate`, with a service test.
3. Add the operation to `api/openapi.yaml`, `task generate`, implement the new `StrictServerInterface` method, add an HTTP test.
4. New sentinel errors get a row in `errorStatuses`; new terms get an entry in `GLOSSARY.md`.

### Add an aggregate

1. `internal/domain/<name>/` with `New`, `Snapshot`, `Rehydrate`, and tests.
2. Port interface in `internal/app/ports.go` and a contract suite in `internal/app/apptest/`.
3. Memory adapter passing the contract suite, then the service and its tests.
4. Postgres: a new numbered migration, queries, `task generate`, an adapter using `queries(ctx, pool)` so it joins transactions, and the contract suite.
5. API operations and handlers, then wiring in `cmd/server/main.go`.

### Add a driven adapter for an existing port

Implement the interface, assert it with `var _ app.Port = (*Impl)(nil)`, run the port's contract suite against it, then add a branch to the `STORAGE` switch in `cmd/server` and to `config.go`.

### Change the schema

Add a new migration file (`goose` numbering, `-- +goose Up` / `-- +goose Down`). Released migrations are immutable. Migrations run only via `server migrate` (ADR 0004).

## Pipeline

All CI logic lives in the Dagger module (`dagger/main.go`); Taskfile CI targets and `.github/workflows/ci.yml` only call it (ADR 0005). The `otel-go` pin in `dagger/go.mod` works around a Dagger codegen bug; its comment says when to lift it.
