BEGIN;

DROP INDEX bookings_to_refund_idx;
ALTER TABLE bookings
    DROP COLUMN refunded_at, -- its CHECK goes with it
    DROP COLUMN refund_needed_at;

COMMIT;
