package config

import (
	"log/slog"
	"os"
	"strings"
	"testing"
)

var vars = []string{"PORT", "METRICS_PORT", "LOG_LEVEL", "LOG_FORMAT", "DATABASE_URL", "STRIPE_SECRET_KEY", "STRIPE_WEBHOOK_SECRET", "SQS_QUEUE_URL", "OTEL_EXPORTER_OTLP_ENDPOINT"}

const dbURL = "postgres://u:p@localhost:5432/db"

// unsetAll removes the config variables for this test; t.Setenv restores them afterwards.
func unsetAll(t *testing.T) {
	t.Helper()
	for _, k := range vars {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr string // substring of the error; empty = no error
	}{
		{name: "defaults", env: nil,
			want: Config{Port: 8080, MetricsPort: 9091, LogLevel: slog.LevelInfo, LogFormat: "text", DatabaseURL: dbURL}},
		{name: "all set", env: map[string]string{"PORT": "9090", "METRICS_PORT": "9100", "LOG_LEVEL": "DEBUG", "LOG_FORMAT": "json"},
			want: Config{Port: 9090, MetricsPort: 9100, LogLevel: slog.LevelDebug, LogFormat: "json", DatabaseURL: dbURL}},
		{name: "stripe key", env: map[string]string{"STRIPE_SECRET_KEY": "sk_test_1"},
			want: Config{Port: 8080, MetricsPort: 9091, LogLevel: slog.LevelInfo, LogFormat: "text", DatabaseURL: dbURL, StripeKey: "sk_test_1"}},
		{name: "stripe key empty", env: map[string]string{"STRIPE_SECRET_KEY": ""},
			want: Config{Port: 8080, MetricsPort: 9091, LogLevel: slog.LevelInfo, LogFormat: "text", DatabaseURL: dbURL}},
		{name: "webhook secret", env: map[string]string{"STRIPE_WEBHOOK_SECRET": "whsec_1"},
			want: Config{Port: 8080, MetricsPort: 9091, LogLevel: slog.LevelInfo, LogFormat: "text", DatabaseURL: dbURL, StripeWebhookSecret: "whsec_1"}},
		{name: "queue", env: map[string]string{"SQS_QUEUE_URL": "https://sqs/1/q"},
			want: Config{Port: 8080, MetricsPort: 9091, LogLevel: slog.LevelInfo, LogFormat: "text", DatabaseURL: dbURL, QueueURL: "https://sqs/1/q"}},
		{name: "traces", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://tempo:4318/"},
			want: Config{Port: 8080, MetricsPort: 9091, LogLevel: slog.LevelInfo, LogFormat: "text", DatabaseURL: dbURL, TracesURL: "http://tempo:4318"}},
		{name: "traces without http", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "tempo:4318"}, wantErr: "OTEL_EXPORTER_OTLP_ENDPOINT"},
		{name: "queue by its name only", env: map[string]string{"SQS_QUEUE_URL": "freed-courts"}, wantErr: "SQS_QUEUE_URL"},
		{name: "not a webhook secret", env: map[string]string{"STRIPE_WEBHOOK_SECRET": "sk_live_secret"}, wantErr: "STRIPE_WEBHOOK_SECRET"},
		{name: "stripe live key", env: map[string]string{"STRIPE_SECRET_KEY": "sk_live_secret"}, wantErr: "STRIPE_SECRET_KEY"},
		{name: "database url missing", env: map[string]string{"DATABASE_URL": ""}, wantErr: "DATABASE_URL"},
		{name: "database url only whitespace", env: map[string]string{"DATABASE_URL": " \t "}, wantErr: "DATABASE_URL"},
		{name: "port not a number", env: map[string]string{"PORT": "abc"}, wantErr: "PORT"},
		{name: "port empty", env: map[string]string{"PORT": ""}, wantErr: "PORT"},
		{name: "port out of range", env: map[string]string{"PORT": "70000"}, wantErr: "PORT"},
		{name: "metrics port not a number", env: map[string]string{"METRICS_PORT": "abc"}, wantErr: "METRICS_PORT"},
		{name: "metrics port out of range", env: map[string]string{"METRICS_PORT": "0"}, wantErr: "METRICS_PORT"},
		{name: "bad level", env: map[string]string{"LOG_LEVEL": "verbose"}, wantErr: "LOG_LEVEL"},
		{name: "level with offset", env: map[string]string{"LOG_LEVEL": "INFO+100"}, wantErr: "LOG_LEVEL"},
		{name: "bad format", env: map[string]string{"LOG_FORMAT": "xml"}, wantErr: "LOG_FORMAT"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			unsetAll(t)
			t.Setenv("DATABASE_URL", dbURL) // required; a case can override it
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			got, err := Load()

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to mention %q", err, tt.wantErr)
				}
				if strings.Contains(err.Error(), "sk_live_secret") {
					t.Errorf("the error shows the key: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
