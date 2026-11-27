// CI pipeline for the hexagonal-go template.
//
// This module owns all pipeline logic (ADR 0005). The Taskfile's CI-shaped
// targets and the GitHub Actions workflow only call these functions, so CI
// and local runs behave identically.
package main

import (
	"context"
	"dagger/ci/internal/dagger"
)

const (
	goImage       = "golang:1.26"
	lintImage     = "golangci/golangci-lint:v2.15.0"
	postgresImage = "postgres:17-alpine"
)

type Ci struct {
	// +private
	Source *dagger.Directory
}

func New(
	// Repository root.
	// +defaultPath="/"
	// +ignore=[".git", "dagger", ".dagger", "**/.DS_Store"]
	source *dagger.Directory,
) *Ci {
	return &Ci{Source: source}
}

// goEnv is a Go toolchain container with the source mounted and module and
// build caches shared across runs.
func (m *Ci) goEnv(image string) *dagger.Container {
	return dag.Container().From(image).
		WithMountedCache("/go/pkg/mod", dag.CacheVolume("go-mod")).
		WithEnvVariable("GOMODCACHE", "/go/pkg/mod").
		WithMountedCache("/root/.cache/go-build", dag.CacheVolume("go-build")).
		WithEnvVariable("GOCACHE", "/root/.cache/go-build").
		WithDirectory("/src", m.Source).
		WithWorkdir("/src")
}

// Lint runs golangci-lint.
func (m *Ci) Lint(ctx context.Context) (string, error) {
	return m.goEnv(lintImage).
		WithMountedCache("/root/.cache/golangci-lint", dag.CacheVolume("golangci-lint")).
		WithExec([]string{"golangci-lint", "run", "./..."}).
		Stdout(ctx)
}

// GenerateCheck fails if generated code (oapi-codegen, sqlc) is stale
// relative to api/openapi.yaml, sqlc.yaml, the queries, or the migrations.
func (m *Ci) GenerateCheck(ctx context.Context) (string, error) {
	return m.goEnv(goImage).
		WithExec([]string{"sh", "-c", `
set -eu
cp -r /src /pristine
go generate ./...
if ! diff -ru /pristine /src; then
  echo >&2 "generated code is stale: run 'task generate' and commit the result"
  exit 1
fi
echo "generated code is up to date"`}).
		Stdout(ctx)
}

// Test runs every test, including Postgres integration tests against a
// throwaway database bound as a service (ADR 0003).
func (m *Ci) Test(ctx context.Context) (string, error) {
	db := dag.Container().From(postgresImage).
		WithEnvVariable("POSTGRES_USER", "app").
		WithEnvVariable("POSTGRES_PASSWORD", "app").
		WithEnvVariable("POSTGRES_DB", "app").
		WithExposedPort(5432).
		AsService(dagger.ContainerAsServiceOpts{UseEntrypoint: true})

	return m.goEnv(goImage).
		WithServiceBinding("db", db).
		WithEnvVariable("DATABASE_URL", "postgres://app:app@db:5432/app?sslmode=disable").
		WithEnvVariable("REQUIRE_DATABASE", "1").
		WithExec([]string{"go", "test", "-race", "-count=1", "./..."}).
		Stdout(ctx)
}

// Build builds the production image from the repository's Dockerfile, so
// `docker build` and CI produce the same image.
func (m *Ci) Build() *dagger.Container {
	return m.Source.DockerBuild()
}

// Publish builds the image and pushes it to address (e.g.
// ghcr.io/acme/app:1.2.3), returning the pushed reference with its digest.
func (m *Ci) Publish(
	ctx context.Context,
	address string,
	// Registry username; omit if the engine is already authenticated.
	// +optional
	username string,
	// Registry password or token.
	// +optional
	password *dagger.Secret,
) (string, error) {
	ctr := m.Build()
	if username != "" && password != nil {
		ctr = ctr.WithRegistryAuth(address, username, password)
	}
	return ctr.Publish(ctx, address)
}
