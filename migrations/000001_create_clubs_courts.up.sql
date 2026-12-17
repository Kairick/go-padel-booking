-- Clubs and their courts (task 1-3, issue #21).
-- Explicit transaction: PostgreSQL would already run this file as one implicit
-- transaction (a multi-statement simple query), but that is a protocol detail;
-- BEGIN/COMMIT says it in the file itself.
BEGIN;

CREATE TABLE clubs (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    -- At least one non-whitespace character (one-argument btrim strips only spaces, not tabs).
    name      text NOT NULL CHECK (name ~ '\S'),
    -- IANA name, e.g. 'Asia/Tbilisi'. Not checked here: the Go code must check it with
    -- time.LoadLocation when it loads a club (task 1-4); nothing reads this column yet.
    timezone  text NOT NULL,
    -- Wall-clock opening hours, the same every day (owner's choice, 1-3 brief).
    -- Mirror availability.Schedule validation: same day, whole minutes,
    -- a whole number of 60-minute slots between opening and closing.
    opens_at  time NOT NULL,
    closes_at time NOT NULL,
    CONSTRAINT clubs_closes_after_opens CHECK (closes_at > opens_at),
    CONSTRAINT clubs_whole_minutes CHECK (extract(second FROM opens_at) = 0
                                      AND extract(second FROM closes_at) = 0),
    CONSTRAINT clubs_whole_slots CHECK (extract(epoch FROM closes_at - opens_at)::bigint % 3600 = 0)
);

CREATE TABLE courts (
    id      bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    -- No ON DELETE CASCADE: deleting a club must not silently delete its courts
    -- (and, from stage 2, their bookings).
    club_id bigint NOT NULL REFERENCES clubs (id),
    name    text NOT NULL CHECK (name ~ '\S'),
    -- Also the index for "courts of a club": PostgreSQL does not index foreign keys by itself.
    CONSTRAINT courts_club_name_unique UNIQUE (club_id, name)
);

COMMIT;
