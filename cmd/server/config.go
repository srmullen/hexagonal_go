package main

import (
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// config is read only from environment variables (see ADR 0002).
type config struct {
	Storage         string // STORAGE: memory | postgres (default memory)
	DatabaseURL     string // DATABASE_URL: required when STORAGE=postgres
	HTTPAddr        string // HTTP_ADDR (default :8080)
	LogLevel        slog.Level
	ShutdownTimeout time.Duration // SHUTDOWN_TIMEOUT (default 10s)
}

func loadConfig(getenv func(string) string) (config, error) {
	or := func(key, def string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return def
	}
	cfg := config{
		Storage:     or("STORAGE", "memory"),
		DatabaseURL: getenv("DATABASE_URL"),
		HTTPAddr:    or("HTTP_ADDR", ":8080"),
	}
	var errs []error

	switch cfg.Storage {
	case "memory":
	case "postgres":
		if cfg.DatabaseURL == "" {
			errs = append(errs, errors.New("DATABASE_URL is required when STORAGE=postgres"))
		}
	default:
		errs = append(errs, fmt.Errorf("STORAGE must be memory or postgres, got %q", cfg.Storage))
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(or("LOG_LEVEL", "info"))); err != nil {
		errs = append(errs, fmt.Errorf("LOG_LEVEL: %w", err))
	}

	d, err := time.ParseDuration(or("SHUTDOWN_TIMEOUT", "10s"))
	switch {
	case err != nil:
		errs = append(errs, fmt.Errorf("SHUTDOWN_TIMEOUT: %w", err))
	case d <= 0:
		errs = append(errs, errors.New("SHUTDOWN_TIMEOUT must be positive"))
	}
	cfg.ShutdownTimeout = d

	return cfg, errors.Join(errs...)
}
