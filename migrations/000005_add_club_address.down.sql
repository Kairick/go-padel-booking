BEGIN;

-- The checks go away with their columns.
ALTER TABLE clubs DROP COLUMN address, DROP COLUMN latitude, DROP COLUMN longitude;

COMMIT;
