package postgres_test

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/hexagonal-go/internal/adapters/driven/postgres"
	"github.com/example/hexagonal-go/internal/app"
	"github.com/example/hexagonal-go/internal/app/apptest"
	"github.com/example/hexagonal-go/internal/domain/task"
)

// openDB connects to DATABASE_URL, migrates, and empties the tasks table.
// Tests are skipped when DATABASE_URL is unset (ADR 0003), unless
// REQUIRE_DATABASE is set, as CI does, so they can never be skipped silently.
func openDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		if os.Getenv("REQUIRE_DATABASE") != "" {
			t.Fatal("REQUIRE_DATABASE is set but DATABASE_URL is not")
		}
		t.Skip("DATABASE_URL not set; skipping Postgres integration test")
	}
	ctx := context.Background()
	pool, err := postgres.Open(ctx, url)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := postgres.Migrate(ctx, pool, "up", io.Discard); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := pool.Exec(ctx, "TRUNCATE tasks"); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	return pool
}

func TestTaskRepository(t *testing.T) {
	apptest.TaskRepositoryContract(t, func(t *testing.T) app.TaskRepository {
		return postgres.NewTaskRepository(openDB(t))
	})
}

func TestTransactor(t *testing.T) {
	ctx := context.Background()
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	t.Run("commits on success", func(t *testing.T) {
		pool := openDB(t)
		repo, tx := postgres.NewTaskRepository(pool), postgres.NewTransactor(pool)
		tk, _ := task.New("a", "A", t0)

		err := tx.WithinTx(ctx, func(ctx context.Context) error { return repo.Create(ctx, tk) })
		if err != nil {
			t.Fatal(err)
		}
		if _, err := repo.Get(ctx, "a"); err != nil {
			t.Fatalf("Get after commit: %v", err)
		}
	})

	t.Run("rolls back every write on error", func(t *testing.T) {
		pool := openDB(t)
		repo, tx := postgres.NewTaskRepository(pool), postgres.NewTransactor(pool)
		boom := errors.New("boom")
		a, _ := task.New("a", "A", t0)
		b, _ := task.New("b", "B", t0)

		err := tx.WithinTx(ctx, func(ctx context.Context) error {
			if err := repo.Create(ctx, a); err != nil {
				return err
			}
			if err := repo.Create(ctx, b); err != nil {
				return err
			}
			return boom
		})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v, want boom", err)
		}
		for _, id := range []task.ID{"a", "b"} {
			if _, err := repo.Get(ctx, id); !errors.Is(err, app.ErrNotFound) {
				t.Errorf("Get(%s) err = %v, want ErrNotFound after rollback", id, err)
			}
		}
	})

	t.Run("writes inside are invisible outside until commit", func(t *testing.T) {
		pool := openDB(t)
		repo, tx := postgres.NewTaskRepository(pool), postgres.NewTransactor(pool)
		a, _ := task.New("a", "A", t0)

		_ = tx.WithinTx(ctx, func(txCtx context.Context) error {
			_ = repo.Create(txCtx, a)
			if _, err := repo.Get(txCtx, "a"); err != nil {
				t.Errorf("inside tx: %v", err)
			}
			if _, err := repo.Get(ctx, "a"); !errors.Is(err, app.ErrNotFound) {
				t.Errorf("outside tx err = %v, want ErrNotFound", err)
			}
			return nil
		})
	})

	t.Run("nested WithinTx joins the outer transaction", func(t *testing.T) {
		pool := openDB(t)
		repo, tx := postgres.NewTaskRepository(pool), postgres.NewTransactor(pool)
		a, _ := task.New("a", "A", t0)

		err := tx.WithinTx(ctx, func(ctx context.Context) error {
			_ = tx.WithinTx(ctx, func(ctx context.Context) error { return repo.Create(ctx, a) })
			return errors.New("outer fails")
		})
		if err == nil {
			t.Fatal("expected error")
		}
		if _, err := repo.Get(ctx, "a"); !errors.Is(err, app.ErrNotFound) {
			t.Errorf("inner write survived outer rollback: err = %v", err)
		}
	})
}

func TestPing(t *testing.T) {
	if err := openDB(t).Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
}
