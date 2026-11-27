# Hexagonal Go

A starting point for Go services built with hexagonal (ports and adapters) architecture. It ships one small example domain, **Task**, wired through every layer: a spec-first HTTP API, an application service, a domain model with real rules, and both in-memory and Postgres storage.

Stdlib first, wired by hand, no framework.

## Start a project from it

```sh
go run golang.org/x/tools/cmd/gonew@latest github.com/example/hexagonal-go example.com/yourapp
```

(If you publish this template under your own path, replace `github.com/example/hexagonal-go` in `go.mod` first.)

## Run it

Requirements: Go 1.26+, [Task](https://taskfile.dev), Docker, and [Dagger](https://dagger.io) for the CI targets.

```sh
task run                 # API on :8080 with in-memory storage, zero dependencies
task run:postgres        # starts Postgres (compose), migrates, serves
task                     # list every Taskfile target
```

Try it:

```sh
curl -s -XPOST localhost:8080/v1/tasks -d '{"title":"Try the template"}' -i
curl -s -XPOST localhost:8080/v1/tasks/<id>/complete -H 'If-Match: "1"'
```

Changes require the Task's current `ETag` in `If-Match`. The full contract is in [`api/openapi.yaml`](api/openapi.yaml).

## What's inside

| Path | What |
|---|---|
| `internal/domain/task` | The Task aggregate and its lifecycle rules |
| `internal/app` | Application service, driven ports, contract test suites |
| `internal/adapters/driving/httpapi` | HTTP adapter generated from the OpenAPI spec, RFC 9457 errors, ETags |
| `internal/adapters/driven/{memory,postgres}` | Storage adapters; Postgres uses pgx, sqlc, and embedded goose migrations |
| `cmd/server` | Composition root; `serve` and `migrate` subcommands, env-var config |
| `dagger/` | CI pipeline: lint, generated-code check, tests with Postgres, image build and publish |

Also included: a distroless non-root `Dockerfile`, `compose.yaml` for local Postgres, health (`/healthz`) and readiness (`/readyz`) endpoints, structured JSON logs with request IDs, graceful shutdown, and a GitHub Actions workflow that runs `task ci` and publishes tagged releases to GHCR.

## Configuration

Environment variables only; run `go run ./cmd/server` for the list. The default, `STORAGE=memory`, needs nothing else.

## Testing

```sh
task test:unit           # fast; Postgres tests skip
task test:integration    # everything, against local Postgres
task ci                  # exactly what CI runs, via Dagger
```

## Make it yours

The Task domain is meant to be replaced. To remove it, delete `internal/domain/task`, the Task parts of `internal/app` and its `apptest` suite, the adapters' task files, the Task paths in `api/openapi.yaml`, the migration, and the queries; then `task generate`. `AGENTS.md` has step-by-step recipes for adding your own aggregates and adapters.

## Docs

- [`GLOSSARY.md`](GLOSSARY.md): the example domain's language
- [`docs/adr/`](docs/adr): why things are the way they are
- [`AGENTS.md`](AGENTS.md): conventions and recipes for coding agents

## Deliberately not included

Authentication and authorization (add middleware in the HTTP adapter), OpenTelemetry, and a DI framework.
