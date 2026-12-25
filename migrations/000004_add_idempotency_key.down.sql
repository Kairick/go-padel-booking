BEGIN;

ALTER TABLE bookings DROP COLUMN idempotency_key; -- its UNIQUE constraint goes with it

COMMIT;
