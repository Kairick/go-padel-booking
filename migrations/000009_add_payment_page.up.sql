-- The Stripe page where the booking is paid (task 4-4b, issue #74).
BEGIN;

-- NULL: nobody has asked to pay yet. Columns, not a table: a booking has one page (owner's decision).
ALTER TABLE bookings
    ADD COLUMN payment_page_id text,  -- Stripe's id, cs_...: closing the page needs it
    ADD COLUMN payment_page_url text, -- what the customer opens
    ADD CONSTRAINT bookings_payment_page_both_or_none
        CHECK ((payment_page_id IS NULL) = (payment_page_url IS NULL));

COMMIT;
