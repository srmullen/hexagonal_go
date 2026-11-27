package app

import (
	"context"
	"errors"

	"github.com/example/hexagonal-go/internal/domain/task"
)

// Errors that driven adapters must translate their own failures into.
var (
	ErrNotFound        = errors.New("app: not found")
	ErrAlreadyExists   = errors.New("app: already exists")
	ErrVersionConflict = errors.New("app: version conflict")
)

// TaskRepository is the driven port for Task persistence.
type TaskRepository interface {
	// Get returns ErrNotFound if no Task has the given ID.
	Get(ctx context.Context, id task.ID) (*task.Task, error)
	// Create returns ErrAlreadyExists if the ID is taken.
	Create(ctx context.Context, t *task.Task) error
	// Update persists t only if the stored Version equals expectedVersion,
	// returning ErrVersionConflict otherwise and ErrNotFound if t is missing.
	Update(ctx context.Context, t *task.Task, expectedVersion int) error
	// List returns Tasks ordered by ID ascending.
	List(ctx context.Context, q ListQuery) ([]*task.Task, error)
}

// ListQuery selects Tasks for TaskRepository.List.
type ListQuery struct {
	Statuses []task.Status // required, non-empty
	After    task.ID       // exclusive cursor; empty means from the start
	Limit    int           // maximum number of Tasks to return; > 0
}

// Transactor is the driven port for running work atomically. The transaction
// travels in ctx, so repositories called with the inner ctx join it.
type Transactor interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}
