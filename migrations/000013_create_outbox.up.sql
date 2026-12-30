-- Messages waiting to be sent to the queue (task 5-2a, issue #90).
BEGIN;

-- One row: this court became free for this time. It is written in the transaction that
-- frees the court, so there is never one without the other; the worker sends it later.
-- A message says "look here", it does not promise that the court is still free.
CREATE TABLE outbox (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    -- No foreign keys, on purpose: the values are copied from booking_courts, and a key
    -- would make every cancel lock the row of the club.
    club_id    bigint NOT NULL,
    court_id   bigint NOT NULL,
    starts_at  timestamptz NOT NULL,
    ends_at    timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    sent_at    timestamptz -- NULL: not sent yet
);

-- For the worker: only what is not sent yet is in the index.
CREATE INDEX outbox_to_send_idx ON outbox (id) WHERE sent_at IS NULL;

COMMIT;
