// Command server is the composition root: the only place that knows which
// adapter implements which port. Everything is wired by hand (ADR 0002).
//
// Usage:
//
//	server serve                        run the HTTP API
//	server migrate [up|down|status]     manage the Postgres schema (default up)
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/example/hexagonal-go/internal/adapters/driven/memory"
	"github.com/example/hexagonal-go/internal/adapters/driven/postgres"
	"github.com/example/hexagonal-go/internal/adapters/driving/httpapi"
	"github.com/example/hexagonal-go/internal/app"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Getenv, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

const usage = `usage: server <command>

commands:
  serve                       run the HTTP API
  migrate [up|down|status]    manage the Postgres schema (default up);
                              requires DATABASE_URL, never run by serve

configuration (environment):
  STORAGE           memory | postgres (default memory)
  DATABASE_URL      required when STORAGE=postgres
  HTTP_ADDR         listen address (default :8080)
  LOG_LEVEL         debug | info | warn | error (default info)
  SHUTDOWN_TIMEOUT  graceful shutdown limit (default 10s)`

func run(ctx context.Context, args []string, getenv func(string) string, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	cfg, err := loadConfig(getenv)
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)

	switch args[0] {
	case "serve":
		if len(args) != 1 {
			return errors.New(usage)
		}
		return serve(ctx, cfg, logger)
	case "migrate":
		return migrate(ctx, cfg, args[1:], stderr)
	default:
		return fmt.Errorf("unknown command %q\n\n%s", args[0], usage)
	}
}

func serve(ctx context.Context, cfg config, logger *slog.Logger) error {
	var (
		repo  app.TaskRepository
		tx    app.Transactor
		ready httpapi.ReadyFunc
	)
	switch cfg.Storage {
	case "memory":
		repo, tx = memory.NewTaskRepository(), memory.Transactor{}
		ready = func(context.Context) error { return nil }
	case "postgres":
		pool, err := postgres.Open(ctx, cfg.DatabaseURL)
		if err != nil {
			return err
		}
		defer pool.Close()
		repo, tx = postgres.NewTaskRepository(pool), postgres.NewTransactor(pool)
		ready = pool.Ping
	}

	// Microseconds match Postgres timestamptz precision, so a Task reads back
	// exactly as it was created whichever storage is in use.
	now := func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }
	svc := app.NewTaskService(repo, tx, app.NewUUIDv7, now)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpapi.NewHandler(svc, logger, ready),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	errc := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", cfg.HTTPAddr, "storage", cfg.Storage)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return err // failed to start, e.g. address in use
	case <-ctx.Done():
	}

	logger.Info("shutting down", "timeout", cfg.ShutdownTimeout.String())
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	logger.Info("stopped")
	return nil
}

func migrate(ctx context.Context, cfg config, args []string, out io.Writer) error {
	command := "up"
	switch len(args) {
	case 0:
	case 1:
		command = args[0]
	default:
		return errors.New(usage)
	}
	if cfg.DatabaseURL == "" {
		return errors.New("migrate requires DATABASE_URL")
	}
	pool, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	return postgres.Migrate(ctx, pool, command, out)
}
