-- Who booked (task 2-5a, issue #41).
BEGIN;

CREATE TABLE users (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       text NOT NULL CHECK (name ~ '\S'),
    created_at timestamptz NOT NULL DEFAULT now()
);

-- NOT NULL without a default: fails if there are bookings already, on purpose.
-- Nobody knows whose they are, and an invented user would be a lie.
ALTER TABLE bookings ADD COLUMN user_id bigint NOT NULL
    CONSTRAINT bookings_user_fk REFERENCES users (id);

COMMIT;
