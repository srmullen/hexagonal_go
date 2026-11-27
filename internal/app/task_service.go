// Package app holds the application services (use cases) and the driven
// ports they depend on. Driving adapters call the exported service methods.
package app

import (
	"context"
	"time"

	"github.com/example/hexagonal-go/internal/domain/task"
)

const (
	DefaultListLimit = 50
	MaxListLimit     = 100
)

// TaskService orchestrates Task use cases. It loads aggregates, asks them to
// change, and persists the result; the rules live in the domain.
type TaskService struct {
	repo  TaskRepository
	tx    Transactor
	newID func() task.ID
	now   func() time.Time
}

func NewTaskService(repo TaskRepository, tx Transactor, newID func() task.ID, now func() time.Time) *TaskService {
	return &TaskService{repo: repo, tx: tx, newID: newID, now: now}
}

func (s *TaskService) CreateTask(ctx context.Context, title string) (*task.Task, error) {
	t, err := task.New(s.newID(), title, s.now())
	if err != nil {
		return nil, err
	}
	if err := s.repo.Create(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

func (s *TaskService) GetTask(ctx context.Context, id task.ID) (*task.Task, error) {
	return s.repo.Get(ctx, id)
}

func (s *TaskService) CompleteTask(ctx context.Context, id task.ID, expectedVersion int) (*task.Task, error) {
	return s.mutate(ctx, id, expectedVersion, (*task.Task).Complete)
}

func (s *TaskService) ReopenTask(ctx context.Context, id task.ID, expectedVersion int) (*task.Task, error) {
	return s.mutate(ctx, id, expectedVersion, (*task.Task).Reopen)
}

func (s *TaskService) ArchiveTask(ctx context.Context, id task.ID, expectedVersion int) (*task.Task, error) {
	return s.mutate(ctx, id, expectedVersion, (*task.Task).Archive)
}

func (s *TaskService) RenameTask(ctx context.Context, id task.ID, title string, expectedVersion int) (*task.Task, error) {
	return s.mutate(ctx, id, expectedVersion, func(t *task.Task, now time.Time) error {
		return t.Rename(title, now)
	})
}

// mutate is the load → check version → act → save sequence every Task
// action shares, run inside one transaction.
func (s *TaskService) mutate(ctx context.Context, id task.ID, expectedVersion int, act func(*task.Task, time.Time) error) (*task.Task, error) {
	var out *task.Task
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		t, err := s.repo.Get(ctx, id)
		if err != nil {
			return err
		}
		// Fail fast; the repository re-checks atomically on Update.
		if t.Version() != expectedVersion {
			return ErrVersionConflict
		}
		if err := act(t, s.now()); err != nil {
			return err
		}
		if err := s.repo.Update(ctx, t, expectedVersion); err != nil {
			return err
		}
		out = t
		return nil
	})
	return out, err
}

type ListTasksParams struct {
	Statuses []task.Status // empty means Open and Completed
	After    task.ID       // cursor from a previous TaskPage
	Limit    int           // <= 0 means DefaultListLimit; capped at MaxListLimit
}

type TaskPage struct {
	Tasks      []*task.Task
	NextCursor task.ID // empty when there are no more pages
}

func (s *TaskService) ListTasks(ctx context.Context, p ListTasksParams) (TaskPage, error) {
	statuses := p.Statuses
	if len(statuses) == 0 {
		statuses = []task.Status{task.StatusOpen, task.StatusCompleted}
	}
	limit := p.Limit
	switch {
	case limit <= 0:
		limit = DefaultListLimit
	case limit > MaxListLimit:
		limit = MaxListLimit
	}
	// Fetch one extra to learn whether another page exists.
	tasks, err := s.repo.List(ctx, ListQuery{Statuses: statuses, After: p.After, Limit: limit + 1})
	if err != nil {
		return TaskPage{}, err
	}
	page := TaskPage{Tasks: tasks}
	if len(tasks) > limit {
		page.Tasks = tasks[:limit]
		page.NextCursor = page.Tasks[limit-1].ID()
	}
	return page, nil
}
