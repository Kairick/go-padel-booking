-- For the worker that looks for overdue holds every 10 seconds (task 4-2a, issue #65).
-- Only held bookings are in the index, and they are few: a hold lives 15 minutes.
CREATE INDEX bookings_held_until_idx ON bookings (held_until) WHERE status = 'held';
