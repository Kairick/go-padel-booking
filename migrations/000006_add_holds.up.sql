-- A booking starts as a hold and waits for payment (task 4-1a, issue #61).
BEGIN;

ALTER TABLE bookings
    DROP CONSTRAINT bookings_status_check,
    ADD CONSTRAINT bookings_status_check CHECK (status IN ('held', 'confirmed', 'cancelled', 'expired')),
    -- No default any more: a forgotten status must not become a booking nobody paid for.
    ALTER COLUMN status DROP DEFAULT,
    -- Stays after the hold is paid or expired. NULL: booked before holds existed.
    ADD COLUMN held_until timestamptz,
    ADD CONSTRAINT bookings_hold_has_end CHECK (status <> 'held' OR held_until IS NOT NULL);

-- The condition cannot say "held_until > now()": it is checked only when a row is
-- written, so PostgreSQL refuses now() here. An overdue hold keeps the court until
-- somebody writes 'expired': CreateBooking does it for the holds in its way.
ALTER TABLE booking_courts
    DROP CONSTRAINT booking_courts_no_overlap,
    ADD CONSTRAINT booking_courts_no_overlap EXCLUDE USING gist (
        court_id WITH =,
        tstzrange(starts_at, ends_at) WITH &&
    ) WHERE (status IN ('held', 'confirmed'));

COMMIT;
