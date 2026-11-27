package memory

import (
	"context"

	"github.com/example/hexagonal-go/internal/app"
)

// Transactor runs fn directly. The in-memory store has no rollback; its
// per-call locking plus the repository's version check is enough for the
// example, and the Postgres adapter provides real atomicity.
type Transactor struct{}

var _ app.Transactor = Transactor{}

func (Transactor) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}
