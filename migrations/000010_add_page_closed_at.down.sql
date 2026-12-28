BEGIN;

-- The index goes with it.
ALTER TABLE bookings DROP COLUMN payment_page_closed_at;

COMMIT;
