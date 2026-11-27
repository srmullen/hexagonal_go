package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/hexagonal-go/internal/adapters/driven/postgres/db"
	"github.com/example/hexagonal-go/internal/app"
)

type txKey struct{}

// Transactor runs work in a Postgres transaction carried in ctx. Repositories
// built on the same pool pick it up via queries(ctx), so application code
// never sees pgx.Tx.
type Transactor struct {
	pool *pgxpool.Pool
}

var _ app.Transactor = (*Transactor)(nil)

func NewTransactor(pool *pgxpool.Pool) *Transactor {
	return &Transactor{pool: pool}
}

// WithinTx commits if fn returns nil and rolls back otherwise. A nested call
// joins the outer transaction rather than starting a new one.
func (t *Transactor) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txKey{}).(pgx.Tx); ok {
		return fn(ctx)
	}
	return pgx.BeginFunc(ctx, t.pool, func(tx pgx.Tx) error {
		return fn(context.WithValue(ctx, txKey{}, tx))
	})
}

// queries returns sqlc queries bound to the transaction in ctx, if any,
// otherwise to the pool.
func queries(ctx context.Context, pool *pgxpool.Pool) *db.Queries {
	if tx, ok := ctx.Value(txKey{}).(pgx.Tx); ok {
		return db.New(tx)
	}
	return db.New(pool)
}
