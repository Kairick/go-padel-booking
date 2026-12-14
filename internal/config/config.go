// Package config loads the service settings from environment variables.
package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
)

// Config holds all settings of the service.
type Config struct {
	Port      int        // PORT, 1–65535
	LogLevel  slog.Level // LOG_LEVEL: debug, info, warn, error
	LogFormat string     // LOG_FORMAT: text, json
}

// Load reads the settings from the environment, using defaults for unset variables.
// It returns an error naming the first variable with an invalid value.
func Load() (Config, error) {
	cfg := Config{
		Port:      8080,
		LogLevel:  slog.LevelInfo,
		LogFormat: "text",
	}

	if v, ok := os.LookupEnv("PORT"); ok {
		port, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("PORT: %w", err)
		}
		if port < 1 || port > 65535 {
			return Config{}, fmt.Errorf("PORT: %d is out of range 1-65535", port)
		}
		cfg.Port = port
	}

	if v, ok := os.LookupEnv("LOG_LEVEL"); ok {
		// Explicit list: slog.Level.UnmarshalText would also accept offsets like "INFO+100".
		switch strings.ToLower(v) {
		case "debug":
			cfg.LogLevel = slog.LevelDebug
		case "info":
			cfg.LogLevel = slog.LevelInfo
		case "warn":
			cfg.LogLevel = slog.LevelWarn
		case "error":
			cfg.LogLevel = slog.LevelError
		default:
			return Config{}, fmt.Errorf("LOG_LEVEL: %q, want debug, info, warn or error", v)
		}
	}

	if v, ok := os.LookupEnv("LOG_FORMAT"); ok {
		switch v {
		case "text", "json":
			cfg.LogFormat = v
		default:
			return Config{}, fmt.Errorf("LOG_FORMAT: %q, want text or json", v)
		}
	}

	return cfg, nil
}
