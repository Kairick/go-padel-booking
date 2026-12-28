-- For the worker that closes the pages of lost bookings (task 4-4c, issue #75).
BEGIN;

-- When we learned that nobody can pay on the page any more. NULL: it may be open.
ALTER TABLE bookings ADD COLUMN payment_page_closed_at timestamptz;

-- Only the pages still to be closed are in the index: a few, or none.
CREATE INDEX bookings_page_to_close_idx ON bookings (held_until)
    WHERE status IN ('expired', 'cancelled') AND payment_page_id IS NOT NULL AND payment_page_closed_at IS NULL;

COMMIT;
