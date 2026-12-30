package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

// flushTimeout is for sending the last traces at a stop. With stopTimeout and
// closeTimeout it is still less than the 10 seconds of Docker.
const flushTimeout = 500 * time.Millisecond

// newTracing returns what makes the traces. They are collected in memory and sent to url
// in the background: a request never waits for that, and if nobody answers there, the
// traces are lost and the service goes on. stop sends the last ones. Without a url
// nothing is recorded.
func newTracing(ctx context.Context, url string, logger *slog.Logger) (tp trace.TracerProvider, stop func(), err error) {
	if url == "" {
		logger.Warn("OTEL_EXPORTER_OTLP_ENDPOINT is not set, traces are off")
		return noop.NewTracerProvider(), func() {}, nil
	}
	exporter, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(url+"/v1/traces"))
	if err != nil {
		return nil, nil, fmt.Errorf("traces: %w", err)
	}
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { logger.Warn("traces", "err", err) }))
	provider := sdktrace.NewTracerProvider( // records every request; under a big load, a part of them
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", "padel-api"))),
	)
	return provider, func() {
		ctx, cancel := context.WithTimeout(context.Background(), flushTimeout)
		defer cancel()
		if err := provider.Shutdown(ctx); err != nil {
			logger.Warn("traces: the last ones are not sent", "err", err)
		}
	}, nil
}
