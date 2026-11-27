package task_test

import (
	"errors"
	"testing"
	"time"

	"github.com/example/hexagonal-go/internal/domain/task"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func newOpen(t *testing.T) *task.Task {
	t.Helper()
	tk, err := task.New("id-1", "Write the README", t0)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return tk
}

func TestNew(t *testing.T) {
	tk := newOpen(t)
	if tk.Status() != task.StatusOpen {
		t.Errorf("status = %q, want open", tk.Status())
	}
	if tk.Version() != 1 {
		t.Errorf("version = %d, want 1", tk.Version())
	}
	if tk.Title() != "Write the README" {
		t.Errorf("title = %q", tk.Title())
	}
}

func TestNewRejectsBlankTitle(t *testing.T) {
	for _, title := range []string{"", "   ", "\t\n"} {
		if _, err := task.New("id-1", title, t0); !errors.Is(err, task.ErrEmptyTitle) {
			t.Errorf("New(%q) err = %v, want ErrEmptyTitle", title, err)
		}
	}
}

func TestNewTrimsTitle(t *testing.T) {
	tk, err := task.New("id-1", "  padded  ", t0)
	if err != nil {
		t.Fatal(err)
	}
	if tk.Title() != "padded" {
		t.Errorf("title = %q, want %q", tk.Title(), "padded")
	}
}

type action func(*task.Task, time.Time) error

var (
	complete action = (*task.Task).Complete
	reopen   action = (*task.Task).Reopen
	archive  action = (*task.Task).Archive
	rename   action = func(tk *task.Task, now time.Time) error { return tk.Rename("New title", now) }
)

func TestTransitions(t *testing.T) {
	tests := []struct {
		name  string
		setup []action
		act   action
		want  task.Status
		err   error
	}{
		{"complete open", nil, complete, task.StatusCompleted, nil},
		{"complete completed", []action{complete}, complete, task.StatusCompleted, task.ErrInvalidTransition},
		{"complete archived", []action{archive}, complete, task.StatusArchived, task.ErrInvalidTransition},
		{"reopen completed", []action{complete}, reopen, task.StatusOpen, nil},
		{"reopen open", nil, reopen, task.StatusOpen, task.ErrInvalidTransition},
		{"reopen archived", []action{complete, archive}, reopen, task.StatusArchived, task.ErrInvalidTransition},
		{"archive open", nil, archive, task.StatusArchived, nil},
		{"archive completed", []action{complete}, archive, task.StatusArchived, nil},
		{"archive archived", []action{archive}, archive, task.StatusArchived, task.ErrInvalidTransition},
		{"rename open", nil, rename, task.StatusOpen, nil},
		{"rename completed", []action{complete}, rename, task.StatusCompleted, nil},
		{"rename archived", []action{archive}, rename, task.StatusArchived, task.ErrInvalidTransition},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tk := newOpen(t)
			for _, a := range tt.setup {
				if err := a(tk, t0); err != nil {
					t.Fatalf("setup: %v", err)
				}
			}
			before := tk.Version()
			later := t0.Add(time.Hour)

			err := tt.act(tk, later)

			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if tk.Status() != tt.want {
				t.Errorf("status = %q, want %q", tk.Status(), tt.want)
			}
			if tt.err == nil {
				if tk.Version() != before+1 {
					t.Errorf("version = %d, want %d", tk.Version(), before+1)
				}
				if !tk.UpdatedAt().Equal(later) {
					t.Errorf("updatedAt = %v, want %v", tk.UpdatedAt(), later)
				}
			} else if tk.Version() != before {
				t.Errorf("failed action changed version: %d -> %d", before, tk.Version())
			}
		})
	}
}

func TestRenameRejectsBlankTitle(t *testing.T) {
	tk := newOpen(t)
	if err := tk.Rename("  ", t0); !errors.Is(err, task.ErrEmptyTitle) {
		t.Fatalf("err = %v, want ErrEmptyTitle", err)
	}
	if tk.Title() != "Write the README" || tk.Version() != 1 {
		t.Error("failed rename mutated task")
	}
}

func TestSnapshotRoundTrip(t *testing.T) {
	tk := newOpen(t)
	_ = tk.Complete(t0.Add(time.Minute))
	got := task.Rehydrate(tk.Snapshot())
	if got.Snapshot() != tk.Snapshot() {
		t.Errorf("round trip mismatch:\n got %+v\nwant %+v", got.Snapshot(), tk.Snapshot())
	}
}
