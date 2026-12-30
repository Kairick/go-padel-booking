-- The trace of the request that freed the court (task 6-5).
BEGIN;

-- A standard short string of OpenTelemetry: the number of the trace and of the step.
-- NULL: there was no trace. Only for looking at, no code depends on it.
ALTER TABLE outbox ADD COLUMN traceparent text;

COMMIT;
