# Stdlib-first, manual wiring, no DI framework

The template prefers the Go standard library wherever it is sufficient (`net/http` routing, `log/slog`, env-var config parsed into a struct) and wires adapters to application services by hand in `cmd/`. Third-party dependencies are admitted only where the stdlib has no equivalent (`pgx`, `sqlc`, `goose`, `oapi-codegen`, `google/uuid`). Explicit wiring in `main` is the clearest demonstration of hexagonal composition: every port-to-adapter binding is visible in one place. Don't "improve" this by adding chi/gin, viper, or wire/fx/dig.
