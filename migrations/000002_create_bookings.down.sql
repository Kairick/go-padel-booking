BEGIN;

DROP TABLE booking_courts;
DROP TABLE bookings;
ALTER TABLE courts DROP CONSTRAINT courts_id_club_unique;
DROP EXTENSION btree_gist;

COMMIT;
