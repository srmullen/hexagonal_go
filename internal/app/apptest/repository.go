// Package apptest holds contract test suites that every driven adapter
// implementing an app port must pass.
package apptest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/example/hexagonal-go/internal/app"
	"github.com/example/hexagonal-go/internal/domain/task"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// TaskRepositoryContract runs the TaskRepository contract. newRepo must return
// an empty repository on each call.
func TaskRepositoryContract(t *testing.T, newRepo func(t *testing.T) app.TaskRepository) {
	ctx := context.Background()

	mustNew := func(t *testing.T, id task.ID) *task.Task {
		t.Helper()
		tk, err := task.New(id, "Title "+string(id), t0)
		if err != nil {
			t.Fatal(err)
		}
		return tk
	}
	mustCreate := func(t *testing.T, r app.TaskRepository, tk *task.Task) {
		t.Helper()
		if err := r.Create(ctx, tk); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}

	t.Run("create then get", func(t *testing.T) {
		r := newRepo(t)
		tk := mustNew(t, "a")
		mustCreate(t, r, tk)

		got, err := r.Get(ctx, "a")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		assertSame(t, got, tk)
	})

	t.Run("get missing", func(t *testing.T) {
		r := newRepo(t)
		if _, err := r.Get(ctx, "nope"); !errors.Is(err, app.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})

	t.Run("create duplicate", func(t *testing.T) {
		r := newRepo(t)
		mustCreate(t, r, mustNew(t, "a"))
		if err := r.Create(ctx, mustNew(t, "a")); !errors.Is(err, app.ErrAlreadyExists) {
			t.Fatalf("err = %v, want ErrAlreadyExists", err)
		}
	})

	t.Run("update with expected version", func(t *testing.T) {
		r := newRepo(t)
		mustCreate(t, r, mustNew(t, "a"))
		tk, _ := r.Get(ctx, "a")
		v := tk.Version()
		_ = tk.Complete(t0.Add(time.Hour))

		if err := r.Update(ctx, tk, v); err != nil {
			t.Fatalf("Update: %v", err)
		}
		got, _ := r.Get(ctx, "a")
		assertSame(t, got, tk)
	})

	t.Run("update with stale version", func(t *testing.T) {
		r := newRepo(t)
		mustCreate(t, r, mustNew(t, "a"))
		first, _ := r.Get(ctx, "a")
		second, _ := r.Get(ctx, "a")

		_ = first.Complete(t0.Add(time.Hour))
		if err := r.Update(ctx, first, 1); err != nil {
			t.Fatalf("first Update: %v", err)
		}
		_ = second.Archive(t0.Add(time.Hour))
		if err := r.Update(ctx, second, 1); !errors.Is(err, app.ErrVersionConflict) {
			t.Fatalf("second Update err = %v, want ErrVersionConflict", err)
		}
		got, _ := r.Get(ctx, "a")
		assertSame(t, got, first)
	})

	t.Run("update missing", func(t *testing.T) {
		r := newRepo(t)
		tk := mustNew(t, "a")
		_ = tk.Complete(t0)
		if err := r.Update(ctx, tk, 1); !errors.Is(err, app.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})

	t.Run("stored task is isolated from caller mutations", func(t *testing.T) {
		r := newRepo(t)
		tk := mustNew(t, "a")
		mustCreate(t, r, tk)
		_ = tk.Complete(t0) // mutate without Update

		got, _ := r.Get(ctx, "a")
		if got.Status() != task.StatusOpen {
			t.Fatalf("status = %q, want open", got.Status())
		}
	})

	t.Run("list", func(t *testing.T) {
		r := newRepo(t)
		// Insert out of order to prove List sorts by ID.
		for _, id := range []task.ID{"c", "a", "e", "b", "d"} {
			mustCreate(t, r, mustNew(t, id))
		}
		for _, id := range []task.ID{"b", "d"} {
			tk, _ := r.Get(ctx, id)
			_ = tk.Archive(t0)
			if err := r.Update(ctx, tk, 1); err != nil {
				t.Fatal(err)
			}
		}
		open := []task.Status{task.StatusOpen}
		all := []task.Status{task.StatusOpen, task.StatusArchived}

		tests := []struct {
			q    app.ListQuery
			want []task.ID
		}{
			{app.ListQuery{Statuses: open, Limit: 10}, []task.ID{"a", "c", "e"}},
			{app.ListQuery{Statuses: all, Limit: 10}, []task.ID{"a", "b", "c", "d", "e"}},
			{app.ListQuery{Statuses: all, Limit: 2}, []task.ID{"a", "b"}},
			{app.ListQuery{Statuses: all, After: "b", Limit: 2}, []task.ID{"c", "d"}},
			{app.ListQuery{Statuses: open, After: "c", Limit: 10}, []task.ID{"e"}},
			{app.ListQuery{Statuses: open, After: "e", Limit: 10}, nil},
			{app.ListQuery{Statuses: []task.Status{task.StatusCompleted}, Limit: 10}, nil},
		}
		for _, tt := range tests {
			t.Run(fmt.Sprintf("%v after=%q limit=%d", tt.q.Statuses, tt.q.After, tt.q.Limit), func(t *testing.T) {
				got, err := r.List(ctx, tt.q)
				if err != nil {
					t.Fatalf("List: %v", err)
				}
				var ids []task.ID
				for _, tk := range got {
					ids = append(ids, tk.ID())
				}
				if !slices.Equal(ids, tt.want) {
					t.Errorf("ids = %v, want %v", ids, tt.want)
				}
			})
		}
	})
}

func assertSame(t *testing.T, got, want *task.Task) {
	t.Helper()
	g, w := got.Snapshot(), want.Snapshot()
	// Storage may change time zone or precision; compare instants to the microsecond.
	if g.ID != w.ID || g.Title != w.Title || g.Status != w.Status || g.Version != w.Version ||
		!g.CreatedAt.Truncate(time.Microsecond).Equal(w.CreatedAt.Truncate(time.Microsecond)) ||
		!g.UpdatedAt.Truncate(time.Microsecond).Equal(w.UpdatedAt.Truncate(time.Microsecond)) {
		t.Errorf("task mismatch:\n got %+v\nwant %+v", g, w)
	}
}
