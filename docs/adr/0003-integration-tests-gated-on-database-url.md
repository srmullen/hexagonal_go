# Postgres integration tests gated on DATABASE_URL, not testcontainers

Tests that need Postgres read `DATABASE_URL` and skip when it is unset; locally `docker compose up` supplies the database, and in CI Dagger supplies it as a service binding. We rejected `testcontainers-go` because running it inside Dagger requires Docker-in-Docker or a mounted socket, and because it would make plain `go test ./...` depend on Docker. The repository contract suite runs against the in-memory adapter unconditionally, so the default test run stays fast and dependency-free.
