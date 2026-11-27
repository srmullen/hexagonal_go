package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/example/hexagonal-go/internal/adapters/driving/httpapi/gen"
	"github.com/example/hexagonal-go/internal/app"
	"github.com/example/hexagonal-go/internal/domain/task"
)

// errorStatuses is the single place where domain and application errors
// become HTTP responses. Add a row here when you add a sentinel error.
var errorStatuses = []struct {
	err    error
	status int
	detail string
}{
	{task.ErrEmptyTitle, http.StatusUnprocessableEntity, "title must not be empty"},
	{task.ErrInvalidTransition, http.StatusConflict, "the task's status does not allow this action"},
	{app.ErrNotFound, http.StatusNotFound, "task not found"},
	{app.ErrAlreadyExists, http.StatusConflict, "task already exists"},
	{app.ErrVersionConflict, http.StatusPreconditionFailed, "the task has changed; fetch it again and retry with the new ETag"},
}

// problemError is an HTTP-layer error that already knows its status.
type problemError struct {
	status int
	detail string
}

func (e *problemError) Error() string { return e.detail }

func badRequest(format string, args ...any) error {
	return &problemError{http.StatusBadRequest, fmt.Sprintf(format, args...)}
}

var errMissingIfMatch = &problemError{http.StatusPreconditionRequired, "If-Match header with the task's ETag is required"}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var pe *problemError
	if errors.As(err, &pe) {
		writeProblem(w, pe.status, pe.detail)
		return
	}
	for _, m := range errorStatuses {
		if errors.Is(err, m.err) {
			writeProblem(w, m.status, m.detail)
			return
		}
	}
	loggerFrom(r.Context()).ErrorContext(r.Context(), "unhandled error", "error", err)
	writeProblem(w, http.StatusInternalServerError, "an unexpected error occurred")
}

// writeProblem writes an RFC 9457 Problem Details response.
func writeProblem(w http.ResponseWriter, status int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(gen.Problem{
		Type:   "about:blank",
		Title:  http.StatusText(status),
		Status: status,
		Detail: &detail,
	})
}
