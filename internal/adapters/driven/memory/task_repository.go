// Package memory provides in-memory driven adapters. They need no external
// dependencies, so the app runs and tests pass on a fresh clone.
package memory

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/example/hexagonal-go/internal/app"
	"github.com/example/hexagonal-go/internal/domain/task"
)

// TaskRepository stores Snapshots, never live *task.Task values, so callers
// cannot mutate stored state without going through Update.
type TaskRepository struct {
	mu    sync.RWMutex
	tasks map[task.ID]task.Snapshot
}

var _ app.TaskRepository = (*TaskRepository)(nil)

func NewTaskRepository() *TaskRepository {
	return &TaskRepository{tasks: make(map[task.ID]task.Snapshot)}
}

func (r *TaskRepository) Get(_ context.Context, id task.ID) (*task.Task, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.tasks[id]
	if !ok {
		return nil, app.ErrNotFound
	}
	return task.Rehydrate(s), nil
}

func (r *TaskRepository) Create(_ context.Context, t *task.Task) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.tasks[t.ID()]; ok {
		return app.ErrAlreadyExists
	}
	r.tasks[t.ID()] = t.Snapshot()
	return nil
}

func (r *TaskRepository) Update(_ context.Context, t *task.Task, expectedVersion int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.tasks[t.ID()]
	if !ok {
		return app.ErrNotFound
	}
	if cur.Version != expectedVersion {
		return app.ErrVersionConflict
	}
	r.tasks[t.ID()] = t.Snapshot()
	return nil
}

func (r *TaskRepository) List(_ context.Context, q app.ListQuery) ([]*task.Task, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var matched []task.Snapshot
	for _, s := range r.tasks {
		if s.ID > q.After && slices.Contains(q.Statuses, s.Status) {
			matched = append(matched, s)
		}
	}
	slices.SortFunc(matched, func(a, b task.Snapshot) int {
		return strings.Compare(string(a.ID), string(b.ID))
	})
	if len(matched) > q.Limit {
		matched = matched[:q.Limit]
	}
	out := make([]*task.Task, len(matched))
	for i, s := range matched {
		out[i] = task.Rehydrate(s)
	}
	return out, nil
}
