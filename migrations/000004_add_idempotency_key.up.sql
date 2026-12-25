-- A repeated request must not book twice (task 2-6, issue #48).
BEGIN;

-- The client makes the key, one per intention to book. NOT NULL without a default:
-- fails if there are bookings already, like user_id in 000003.
ALTER TABLE bookings ADD COLUMN idempotency_key uuid NOT NULL;

-- Per user: equal keys of two users are two different bookings.
ALTER TABLE bookings ADD CONSTRAINT bookings_user_key_unique UNIQUE (user_id, idempotency_key);

COMMIT;
