-- Refunds of payments that came for a lost booking (task 4-6b, issue #82).
BEGIN;

-- Columns, not a table: a booking has one payment, and it is refunded whole (owner's decision).
ALTER TABLE bookings
    ADD COLUMN refund_needed_at timestamptz, -- we owe the customer the money; never taken back
    ADD COLUMN refunded_at timestamptz,      -- Stripe has accepted the refund
    ADD CONSTRAINT bookings_refunded_was_needed CHECK (refunded_at IS NULL OR refund_needed_at IS NOT NULL);

-- The queue of the worker: only the refunds still to be made are in the index.
CREATE INDEX bookings_to_refund_idx ON bookings (id)
    WHERE refund_needed_at IS NOT NULL AND refunded_at IS NULL;

COMMIT;
