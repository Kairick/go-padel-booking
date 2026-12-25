-- What an hour costs and what a booking costs (task 4-3a, issue #68).
BEGIN;

ALTER TABLE clubs
    -- For one court, in whole units of the currency: 40 is 40 GEL, not 40 tetri.
    -- Owner's decision: prices have no fractions. NULL: no price yet, no bookings.
    ADD COLUMN price_per_hour integer,
    -- ISO 4217 code.
    ADD COLUMN currency text,
    ADD CONSTRAINT clubs_price_positive CHECK (price_per_hour > 0),
    ADD CONSTRAINT clubs_currency_code CHECK (currency ~ '^[A-Z]{3}$'),
    ADD CONSTRAINT clubs_price_both_or_none CHECK ((price_per_hour IS NULL) = (currency IS NULL));

-- The sum of the whole booking as it was agreed: the club may change its price later.
-- NULL: booked before prices existed.
ALTER TABLE bookings
    ADD COLUMN amount bigint,
    ADD COLUMN currency text,
    ADD CONSTRAINT bookings_amount_positive CHECK (amount > 0),
    ADD CONSTRAINT bookings_currency_code CHECK (currency ~ '^[A-Z]{3}$'),
    ADD CONSTRAINT bookings_amount_both_or_none CHECK ((amount IS NULL) = (currency IS NULL));

COMMIT;
