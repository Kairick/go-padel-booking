BEGIN;

-- Their constraints go with them.
ALTER TABLE bookings DROP COLUMN amount, DROP COLUMN currency;
ALTER TABLE clubs DROP COLUMN price_per_hour, DROP COLUMN currency;

COMMIT;
