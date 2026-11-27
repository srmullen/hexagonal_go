// Package task is the example domain: a Task with a small lifecycle.
// It imports nothing outside the standard library and knows nothing about
// storage, transport, or ID generation. See GLOSSARY.md for the language.
package task

import (
	"errors"
	"slices"
	"strings"
	"time"
)

// ID identifies a Task independently of its Title.
type ID string

// Status is where a Task sits in its lifecycle.
type Status string

const (
	StatusOpen      Status = "open"
	StatusCompleted Status = "completed"
	StatusArchived  Status = "archived" // terminal
)

var (
	ErrEmptyTitle        = errors.New("task: title must not be empty")
	ErrInvalidTransition = errors.New("task: invalid status transition")
)

// Task is the aggregate root. Every successful action increments Version,
// which callers use for optimistic concurrency.
type Task struct {
	id        ID
	title     string
	status    Status
	version   int
	createdAt time.Time
	updatedAt time.Time
}

// New creates an Open Task.
func New(id ID, title string, now time.Time) (*Task, error) {
	title, err := parseTitle(title)
	if err != nil {
		return nil, err
	}
	return &Task{
		id:        id,
		title:     title,
		status:    StatusOpen,
		version:   1,
		createdAt: now,
		updatedAt: now,
	}, nil
}

func (t *Task) ID() ID               { return t.id }
func (t *Task) Title() string        { return t.title }
func (t *Task) Status() Status       { return t.status }
func (t *Task) Version() int         { return t.version }
func (t *Task) CreatedAt() time.Time { return t.createdAt }
func (t *Task) UpdatedAt() time.Time { return t.updatedAt }

// Complete moves an Open Task to Completed.
func (t *Task) Complete(now time.Time) error {
	return t.transition(now, StatusCompleted, StatusOpen)
}

// Reopen moves a Completed Task back to Open.
func (t *Task) Reopen(now time.Time) error {
	return t.transition(now, StatusOpen, StatusCompleted)
}

// Archive retires an Open or Completed Task. Archived is terminal.
func (t *Task) Archive(now time.Time) error {
	return t.transition(now, StatusArchived, StatusOpen, StatusCompleted)
}

// Rename changes the Title of an Open or Completed Task.
func (t *Task) Rename(title string, now time.Time) error {
	if t.status == StatusArchived {
		return ErrInvalidTransition
	}
	title, err := parseTitle(title)
	if err != nil {
		return err
	}
	t.title = title
	t.touch(now)
	return nil
}

func (t *Task) transition(now time.Time, to Status, from ...Status) error {
	if !slices.Contains(from, t.status) {
		return ErrInvalidTransition
	}
	t.status = to
	t.touch(now)
	return nil
}

func (t *Task) touch(now time.Time) {
	t.version++
	t.updatedAt = now
}

func parseTitle(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", ErrEmptyTitle
	}
	return s, nil
}

// Snapshot is a plain-data copy of a Task, used by driven adapters to persist
// and reload Tasks without reaching into the aggregate's internals.
type Snapshot struct {
	ID        ID
	Title     string
	Status    Status
	Version   int
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (t *Task) Snapshot() Snapshot {
	return Snapshot{t.id, t.title, t.status, t.version, t.createdAt, t.updatedAt}
}

// Rehydrate rebuilds a Task from persisted state. It trusts its input:
// only driven adapters should call it, with data they previously stored.
func Rehydrate(s Snapshot) *Task {
	return &Task{s.ID, s.Title, s.Status, s.Version, s.CreatedAt, s.UpdatedAt}
}
