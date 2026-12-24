-- Bookings: one booking takes one or more courts of one club (task 2-1, issue #31).
BEGIN;

-- Lets a GiST index compare bigint with "="; without it GiST knows only ranges and the like.
CREATE EXTENSION btree_gist;

-- Target for the (court_id, club_id) foreign key below.
ALTER TABLE courts ADD CONSTRAINT courts_id_club_unique UNIQUE (id, club_id);

CREATE TABLE bookings (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    club_id    bigint NOT NULL REFERENCES clubs (id),
    -- Stage 4 adds more (held, expired).
    status     text NOT NULL DEFAULT 'confirmed' CHECK (status IN ('confirmed', 'cancelled')),
    created_at timestamptz NOT NULL DEFAULT now(),
    -- Not automatic: every UPDATE must set it.
    updated_at timestamptz NOT NULL DEFAULT now(),
    -- id alone is already unique, but the foreign key of booking_courts needs
    -- a UNIQUE on exactly the columns it references.
    CONSTRAINT bookings_id_club_status_unique UNIQUE (id, club_id, status)
);

-- One row per booked court: 10:00-12:00 is one row, not two slots.
CREATE TABLE booking_courts (
    booking_id bigint NOT NULL,
    court_id   bigint NOT NULL,
    -- Not needed to find the club (courts has it): both foreign keys below check
    -- this one value, so the court and the booking must be of the same club.
    club_id    bigint NOT NULL,
    -- Copy of bookings.status for the exclusion constraint, which sees only its own table.
    status     text NOT NULL,
    starts_at  timestamptz NOT NULL,
    ends_at    timestamptz NOT NULL,
    PRIMARY KEY (booking_id, court_id),
    -- ON UPDATE CASCADE: a new status in bookings is written here by the DB itself.
    CONSTRAINT booking_courts_booking_fk FOREIGN KEY (booking_id, club_id, status)
        REFERENCES bookings (id, club_id, status) ON UPDATE CASCADE,
    -- The court belongs to the booking's club.
    CONSTRAINT booking_courts_court_fk FOREIGN KEY (court_id, club_id)
        REFERENCES courts (id, club_id),
    -- An empty range overlaps nothing, so start = end would slip past the constraint below.
    CONSTRAINT booking_courts_ends_after_starts CHECK (ends_at > starts_at),
    CONSTRAINT booking_courts_whole_hours
        CHECK (extract(epoch FROM ends_at - starts_at) % 3600 = 0),
    -- No double booking: no two rows with the same court and overlapping time.
    -- tstzrange is [start, end), so 10-11 and 11-12 do not overlap.
    CONSTRAINT booking_courts_no_overlap EXCLUDE USING gist (
        court_id WITH =,
        tstzrange(starts_at, ends_at) WITH &&
    ) WHERE (status <> 'cancelled')
);

COMMIT;
