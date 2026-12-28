BEGIN;

-- The constraint goes with them.
ALTER TABLE bookings DROP COLUMN payment_page_id, DROP COLUMN payment_page_url;

COMMIT;
