-- Who waits for a court when all of them are taken (task 5-1a, issue #86).
BEGIN;

-- One row: a user waits for any one court of the club for the whole time.
-- The queue goes by id: the smallest one is the first.
CREATE TABLE waiting_list (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    club_id    bigint NOT NULL CONSTRAINT waiting_list_club_fk REFERENCES clubs (id),
    user_id    bigint NOT NULL CONSTRAINT waiting_list_user_fk REFERENCES users (id),
    starts_at  timestamptz NOT NULL,
    ends_at    timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT waiting_list_ends_after_starts CHECK (ends_at > starts_at),
    CONSTRAINT waiting_list_whole_hours
        CHECK (extract(epoch FROM ends_at - starts_at) % 3600 = 0),
    -- Nobody stands in one queue twice, so a repeated request needs no idempotency key.
    -- The user is last: the index also finds everybody who waits in a club for a time.
    CONSTRAINT waiting_list_once UNIQUE (club_id, starts_at, ends_at, user_id)
);

COMMIT;
