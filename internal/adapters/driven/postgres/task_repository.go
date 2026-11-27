package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/hexagonal-go/internal/adapters/driven/postgres/db"
	"github.com/example/hexagonal-go/internal/app"
	"github.com/example/hexagonal-go/internal/domain/task"
)

// TaskRepository persists Tasks via sqlc-generated queries and translates
// pgx errors into the app's sentinel errors.
type TaskRepository struct {
	pool *pgxpool.Pool
}

var _ app.TaskRepository = (*TaskRepository)(nil)

func NewTaskRepository(pool *pgxpool.Pool) *TaskRepository {
	return &TaskRepository{pool: pool}
}

func (r *TaskRepository) Get(ctx context.Context, id task.ID) (*task.Task, error) {
	row, err := queries(ctx, r.pool).GetTask(ctx, string(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, app.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get task: %w", err)
	}
	return fromRow(row), nil
}

func (r *TaskRepository) Create(ctx context.Context, t *task.Task) error {
	s := t.Snapshot()
	n, err := queries(ctx, r.pool).CreateTask(ctx, db.CreateTaskParams{
		ID:        string(s.ID),
		Title:     s.Title,
		Status:    string(s.Status),
		Version:   int64(s.Version),
		CreatedAt: s.CreatedAt,
		UpdatedAt: s.UpdatedAt,
	})
	if err != nil {
		return fmt.Errorf("create task: %w", err)
	}
	if n == 0 {
		return app.ErrAlreadyExists
	}
	return nil
}

func (r *TaskRepository) Update(ctx context.Context, t *task.Task, expectedVersion int) error {
	s := t.Snapshot()
	q := queries(ctx, r.pool)
	n, err := q.UpdateTask(ctx, db.UpdateTaskParams{
		ID:              string(s.ID),
		Title:           s.Title,
		Status:          string(s.Status),
		Version:         int64(s.Version),
		UpdatedAt:       s.UpdatedAt,
		ExpectedVersion: int64(expectedVersion),
	})
	if err != nil {
		return fmt.Errorf("update task: %w", err)
	}
	if n == 1 {
		return nil
	}
	// Zero rows: either the Task is gone or someone else changed it first.
	exists, err := q.TaskExists(ctx, string(s.ID))
	if err != nil {
		return fmt.Errorf("update task: %w", err)
	}
	if !exists {
		return app.ErrNotFound
	}
	return app.ErrVersionConflict
}

func (r *TaskRepository) List(ctx context.Context, lq app.ListQuery) ([]*task.Task, error) {
	statuses := make([]string, len(lq.Statuses))
	for i, s := range lq.Statuses {
		statuses[i] = string(s)
	}
	rows, err := queries(ctx, r.pool).ListTasks(ctx, db.ListTasksParams{
		Statuses: statuses,
		After:    string(lq.After),
		MaxRows:  int64(lq.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	out := make([]*task.Task, len(rows))
	for i, row := range rows {
		out[i] = fromRow(row)
	}
	return out, nil
}

func fromRow(row db.Task) *task.Task {
	return task.Rehydrate(task.Snapshot{
		ID:        task.ID(row.ID),
		Title:     row.Title,
		Status:    task.Status(row.Status),
		Version:   int(row.Version),
		CreatedAt: row.CreatedAt.UTC(), // pgx decodes timestamptz in local time
		UpdatedAt: row.UpdatedAt.UTC(),
	})
}
