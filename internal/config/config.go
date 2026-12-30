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
	Port int // PORT, 1–65535
	// MetricsPort is METRICS_PORT, 1–65535: GET /metrics for Prometheus. Not for the internet.
	MetricsPort int
	LogLevel    slog.Level // LOG_LEVEL: debug, info, warn, error
	LogFormat   string     // LOG_FORMAT: text, json
	// DatabaseURL is DATABASE_URL, required: a PostgreSQL URL such as
	// postgres://user:password@host:5432/db. It holds a password: never log it.
	DatabaseURL string
	// StripeKey is STRIPE_SECRET_KEY, optional: without it the service works but takes
	// no payments. A secret: never log it.
	StripeKey string
	// StripeWebhookSecret is STRIPE_WEBHOOK_SECRET, optional: Stripe signs its messages to us
	// with it. Without it they are not accepted. A secret: never log it.
	StripeWebhookSecret string
	// QueueURL is SQS_QUEUE_URL, optional: the queue for messages about freed courts.
	// Without it they wait in the database.
	QueueURL string
	// TracesURL is OTEL_EXPORTER_OTLP_ENDPOINT (the usual name in OpenTelemetry), optional:
	// where the traces go. Without it there are none.
	TracesURL string
}

// Load reads the settings from the environment, using defaults for unset variables.
// It returns an error naming the first variable that is invalid or required but missing.
func Load() (Config, error) {
	cfg := Config{
		Port:        8080,
		MetricsPort: 9091, // not 9090: that is the port of Prometheus itself
		LogLevel:    slog.LevelInfo,
		LogFormat:   "text",
	}

	if err := loadPort("PORT", &cfg.Port); err != nil {
		return Config{}, err
	}
	if err := loadPort("METRICS_PORT", &cfg.MetricsPort); err != nil {
		return Config{}, err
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

	// Required, no default: a forgotten variable must not quietly point at localhost.
	cfg.DatabaseURL = os.Getenv("DATABASE_URL")
	// Whitespace only counts as missing: pgx would read it as "no options" and
	// fall back to PG* variables or a local socket, i.e. to some other database.
	if strings.TrimSpace(cfg.DatabaseURL) == "" {
		return Config{}, fmt.Errorf("DATABASE_URL: required, not set")
	}

	// Empty counts as not set: compose passes an empty value if there is none in .env.
	// Only test keys: this project must not be able to charge a real card. The value is
	// not quoted in the error, it is a secret.
	cfg.StripeKey = os.Getenv("STRIPE_SECRET_KEY")
	if k := cfg.StripeKey; k != "" && !strings.HasPrefix(k, "sk_test_") && !strings.HasPrefix(k, "rk_test_") {
		return Config{}, fmt.Errorf("STRIPE_SECRET_KEY: not a test key, it must start with sk_test_ or rk_test_")
	}
	cfg.StripeWebhookSecret = os.Getenv("STRIPE_WEBHOOK_SECRET")
	if s := cfg.StripeWebhookSecret; s != "" && !strings.HasPrefix(s, "whsec_") {
		return Config{}, fmt.Errorf("STRIPE_WEBHOOK_SECRET: not a webhook secret, it must start with whsec_")
	}

	cfg.QueueURL = os.Getenv("SQS_QUEUE_URL")
	if u := cfg.QueueURL; u != "" && !strings.HasPrefix(u, "https://") {
		return Config{}, fmt.Errorf("SQS_QUEUE_URL: %q, want the full address of the queue that starts with https://", u)
	}

	cfg.TracesURL = strings.TrimRight(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"), "/")
	if u := cfg.TracesURL; u != "" && !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return Config{}, fmt.Errorf("OTEL_EXPORTER_OTLP_ENDPOINT: %q, want an address that starts with http:// or https://", u)
	}

	return cfg, nil
}

// loadPort reads the variable name into port; if it is not set, port keeps its default.
func loadPort(name string, port *int) error {
	v, ok := os.LookupEnv(name)
	if !ok {
		return nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if n < 1 || n > 65535 {
		return fmt.Errorf("%s: %d is out of range 1-65535", name, n)
	}
	*port = n
	return nil
}
