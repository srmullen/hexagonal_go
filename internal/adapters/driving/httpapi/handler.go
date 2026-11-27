// Package httpapi is the HTTP driving adapter. Its routes and wire types are
// generated from api/openapi.yaml into ./gen; this package translates between
// those types and the application service, and owns HTTP-only concerns:
// ETags, Problem Details, request IDs, logging, and health checks.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/example/hexagonal-go/internal/adapters/driving/httpapi/gen"
	"github.com/example/hexagonal-go/internal/app"
)

// ReadyFunc reports whether the app's driven dependencies can serve traffic.
type ReadyFunc func(ctx context.Context) error

// NewHandler returns the complete HTTP handler: the /v1 API, /healthz, and
// /readyz, wrapped in request ID, panic recovery, and access-log middleware.
func NewHandler(svc *app.TaskService, logger *slog.Logger, ready ReadyFunc) http.Handler {
	mux := http.NewServeMux()

	strict := gen.NewStrictHandlerWithOptions(&server{svc: svc}, nil, gen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			writeError(w, r, badRequest("invalid request body: %v", err))
		},
		ResponseErrorHandlerFunc: writeError,
	})
	gen.HandlerWithOptions(strict, gen.StdHTTPServerOptions{
		BaseURL:    "/v1",
		BaseRouter: mux,
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			writeError(w, r, badRequest("%v", err))
		},
	})

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := ready(ctx); err != nil {
			loggerFrom(r.Context()).WarnContext(ctx, "not ready", "error", err)
			writeProblem(w, http.StatusServiceUnavailable, "a dependency is unavailable")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ready"}`))
	})
	// Anything unmatched gets a Problem instead of the mux's plain-text 404.
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeProblem(w, http.StatusNotFound, "no such route")
	})

	return withRequestID(logger, withRecover(withAccessLog(mux)))
}
