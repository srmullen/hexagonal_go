package app_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/example/hexagonal-go/internal/adapters/driven/memory"
	"github.com/example/hexagonal-go/internal/app"
	"github.com/example/hexagonal-go/internal/domain/task"
)

var (
	ctx = context.Background()
	t0  = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
)

// newService wires the service to in-memory adapters with sequential,
// sortable IDs and a fixed clock.
func newService(t *testing.T) *app.TaskService {
	t.Helper()
	n := 0
	newID := func() task.ID { n++; return task.ID(fmt.Sprintf("id-%03d", n)) }
	now := func() time.Time { return t0 }
	return app.NewTaskService(memory.NewTaskRepository(), memory.Transactor{}, newID, now)
}

func mustCreate(t *testing.T, s *app.TaskService, title string) *task.Task {
	t.Helper()
	tk, err := s.CreateTask(ctx, title)
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	return tk
}

func TestCreateAndGet(t *testing.T) {
	s := newService(t)
	created := mustCreate(t, s, "Write the README")

	got, err := s.GetTask(ctx, created.ID())
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if got.Snapshot() != created.Snapshot() {
		t.Errorf("got %+v, want %+v", got.Snapshot(), created.Snapshot())
	}
}

func TestCreateRejectsBlankTitle(t *testing.T) {
	if _, err := newService(t).CreateTask(ctx, " "); !errors.Is(err, task.ErrEmptyTitle) {
		t.Fatalf("err = %v, want ErrEmptyTitle", err)
	}
}

func TestGetMissing(t *testing.T) {
	if _, err := newService(t).GetTask(ctx, "nope"); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestActionsPersistAndBumpVersion(t *testing.T) {
	s := newService(t)
	tk := mustCreate(t, s, "A")

	tk, err := s.CompleteTask(ctx, tk.ID(), 1)
	if err != nil || tk.Status() != task.StatusCompleted || tk.Version() != 2 {
		t.Fatalf("complete: %v %q v%d", err, tk.Status(), tk.Version())
	}
	tk, err = s.ReopenTask(ctx, tk.ID(), 2)
	if err != nil || tk.Status() != task.StatusOpen || tk.Version() != 3 {
		t.Fatalf("reopen: %v %q v%d", err, tk.Status(), tk.Version())
	}
	tk, err = s.RenameTask(ctx, tk.ID(), "B", 3)
	if err != nil || tk.Title() != "B" || tk.Version() != 4 {
		t.Fatalf("rename: %v %q v%d", err, tk.Title(), tk.Version())
	}
	tk, err = s.ArchiveTask(ctx, tk.ID(), 4)
	if err != nil || tk.Status() != task.StatusArchived || tk.Version() != 5 {
		t.Fatalf("archive: %v %q v%d", err, tk.Status(), tk.Version())
	}

	stored, _ := s.GetTask(ctx, tk.ID())
	if stored.Snapshot() != tk.Snapshot() {
		t.Errorf("stored %+v, want %+v", stored.Snapshot(), tk.Snapshot())
	}
}

func TestStaleExpectedVersionIsRejected(t *testing.T) {
	s := newService(t)
	tk := mustCreate(t, s, "A")
	if _, err := s.CompleteTask(ctx, tk.ID(), 1); err != nil {
		t.Fatal(err)
	}
	// A second client still holding version 1 tries to rename.
	if _, err := s.RenameTask(ctx, tk.ID(), "B", 1); !errors.Is(err, app.ErrVersionConflict) {
		t.Fatalf("err = %v, want ErrVersionConflict", err)
	}
	stored, _ := s.GetTask(ctx, tk.ID())
	if stored.Title() != "A" {
		t.Errorf("title = %q, stale write was applied", stored.Title())
	}
}

func TestDomainErrorsPropagate(t *testing.T) {
	s := newService(t)
	tk := mustCreate(t, s, "A")
	if _, err := s.ReopenTask(ctx, tk.ID(), 1); !errors.Is(err, task.ErrInvalidTransition) {
		t.Fatalf("err = %v, want ErrInvalidTransition", err)
	}
}

func TestActionOnMissingTask(t *testing.T) {
	if _, err := newService(t).CompleteTask(ctx, "nope", 1); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func ids(tasks []*task.Task) []task.ID {
	var out []task.ID
	for _, t := range tasks {
		out = append(out, t.ID())
	}
	return out
}

func TestListHidesArchivedByDefault(t *testing.T) {
	s := newService(t)
	a := mustCreate(t, s, "A")
	b := mustCreate(t, s, "B")
	c := mustCreate(t, s, "C")
	_, _ = s.CompleteTask(ctx, b.ID(), 1)
	_, _ = s.ArchiveTask(ctx, c.ID(), 1)

	page, err := s.ListTasks(ctx, app.ListTasksParams{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []task.ID{a.ID(), b.ID()}; !slices.Equal(ids(page.Tasks), want) {
		t.Errorf("default = %v, want %v", ids(page.Tasks), want)
	}

	page, _ = s.ListTasks(ctx, app.ListTasksParams{Statuses: []task.Status{task.StatusArchived}})
	if want := []task.ID{c.ID()}; !slices.Equal(ids(page.Tasks), want) {
		t.Errorf("archived = %v, want %v", ids(page.Tasks), want)
	}
}

func TestListPaginates(t *testing.T) {
	s := newService(t)
	var all []task.ID
	for i := range 5 {
		all = append(all, mustCreate(t, s, fmt.Sprint(i)).ID())
	}

	var seen []task.ID
	var cursor task.ID
	pages := 0
	for {
		page, err := s.ListTasks(ctx, app.ListTasksParams{After: cursor, Limit: 2})
		if err != nil {
			t.Fatal(err)
		}
		pages++
		seen = append(seen, ids(page.Tasks)...)
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	if !slices.Equal(seen, all) || pages != 3 {
		t.Errorf("seen %v in %d pages, want %v in 3", seen, pages, all)
	}
}

func TestListExactPageHasNoNextCursor(t *testing.T) {
	s := newService(t)
	mustCreate(t, s, "A")
	mustCreate(t, s, "B")
	page, _ := s.ListTasks(ctx, app.ListTasksParams{Limit: 2})
	if len(page.Tasks) != 2 || page.NextCursor != "" {
		t.Errorf("got %d tasks, cursor %q; want 2 tasks, no cursor", len(page.Tasks), page.NextCursor)
	}
}

func TestListClampsLimit(t *testing.T) {
	s := newService(t)
	for range app.MaxListLimit + 5 {
		mustCreate(t, s, "x")
	}
	for _, limit := range []int{0, -1, app.MaxListLimit + 1} {
		page, _ := s.ListTasks(ctx, app.ListTasksParams{Limit: limit})
		want := app.DefaultListLimit
		if limit > app.MaxListLimit {
			want = app.MaxListLimit
		}
		if len(page.Tasks) != want {
			t.Errorf("limit %d: got %d tasks, want %d", limit, len(page.Tasks), want)
		}
	}
}
