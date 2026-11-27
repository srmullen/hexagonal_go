package main

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

func env(kv map[string]string) func(string) string {
	return func(k string) string { return kv[k] }
}

func TestLoadConfigDefaults(t *testing.T) {
	cfg, err := loadConfig(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	want := config{
		Storage:         "memory",
		HTTPAddr:        ":8080",
		LogLevel:        slog.LevelInfo,
		ShutdownTimeout: 10 * time.Second,
	}
	if cfg != want {
		t.Errorf("got %+v, want %+v", cfg, want)
	}
}

func TestLoadConfigOverrides(t *testing.T) {
	cfg, err := loadConfig(env(map[string]string{
		"STORAGE":          "postgres",
		"DATABASE_URL":     "postgres://x",
		"HTTP_ADDR":        "127.0.0.1:9000",
		"LOG_LEVEL":        "debug",
		"SHUTDOWN_TIMEOUT": "3s",
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := config{"postgres", "postgres://x", "127.0.0.1:9000", slog.LevelDebug, 3 * time.Second}
	if cfg != want {
		t.Errorf("got %+v, want %+v", cfg, want)
	}
}

func TestLoadConfigErrors(t *testing.T) {
	tests := map[string]map[string]string{
		"unknown storage":       {"STORAGE": "redis"},
		"postgres without url":  {"STORAGE": "postgres"},
		"bad log level":         {"LOG_LEVEL": "loud"},
		"bad shutdown timeout":  {"SHUTDOWN_TIMEOUT": "soon"},
		"zero shutdown timeout": {"SHUTDOWN_TIMEOUT": "0s"},
	}
	for name, kv := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := loadConfig(env(kv)); err == nil {
				t.Error("expected error")
			}
		})
	}
}

func TestLoadConfigReportsAllErrors(t *testing.T) {
	_, err := loadConfig(env(map[string]string{"STORAGE": "redis", "LOG_LEVEL": "loud"}))
	if err == nil || !strings.Contains(err.Error(), "STORAGE") || !strings.Contains(err.Error(), "LOG_LEVEL") {
		t.Errorf("err = %v, want both STORAGE and LOG_LEVEL reported", err)
	}
}
