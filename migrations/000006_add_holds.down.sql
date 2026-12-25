BEGIN;

-- The old schema has no such statuses. Nobody has paid for these bookings.
UPDATE bookings SET status = 'cancelled', updated_at = now() WHERE status IN ('held', 'expired');

ALTER TABLE booking_courts
    DROP CONSTRAINT booking_courts_no_overlap,
    ADD CONSTRAINT booking_courts_no_overlap EXCLUDE USING gist (
        court_id WITH =,
        tstzrange(starts_at, ends_at) WITH &&
    ) WHERE (status <> 'cancelled');

ALTER TABLE bookings
    DROP CONSTRAINT bookings_hold_has_end,
    DROP COLUMN held_until,
    ALTER COLUMN status SET DEFAULT 'confirmed',
    DROP CONSTRAINT bookings_status_check,
    ADD CONSTRAINT bookings_status_check CHECK (status IN ('confirmed', 'cancelled'));

COMMIT;
