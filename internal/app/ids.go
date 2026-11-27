package app

import (
	"github.com/example/hexagonal-go/internal/domain/task"
	"github.com/google/uuid"
)

// NewUUIDv7 generates time-ordered Task IDs, so ordering by ID is ordering by
// creation time and cursor pagination needs no extra column.
func NewUUIDv7() task.ID {
	return task.ID(uuid.Must(uuid.NewV7()).String())
}
