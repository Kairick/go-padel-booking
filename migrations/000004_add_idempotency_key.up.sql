-- A repeated request must not book twice (task 2-6, issue #48).
BEGIN;

-- The client makes the key, one per intention to book. Bookings made before this
-- migration get a random key each: no client knows it, so it matches no request.
-- Then the default goes away: a new booking must bring its own key.
ALTER TABLE bookings ADD COLUMN idempotency_key uuid NOT NULL DEFAULT gen_random_uuid();
ALTER TABLE bookings ALTER COLUMN idempotency_key DROP DEFAULT;

-- Per user: equal keys of two users are two different bookings.
ALTER TABLE bookings ADD CONSTRAINT bookings_user_key_unique UNIQUE (user_id, idempotency_key);

COMMIT;
