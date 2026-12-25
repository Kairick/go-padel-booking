-- Where a club is: address and a point on the map (task 2-8, issue #46).
BEGIN;

-- Both are optional (owner's choice): NULL means "not known yet".
ALTER TABLE clubs
    ADD COLUMN address   text,
    -- Degrees, as in a Google Maps link. No distance search is planned, so no PostGIS.
    ADD COLUMN latitude  double precision,
    ADD COLUMN longitude double precision,
    -- A CHECK passes when its result is NULL, so these three allow a missing value...
    ADD CONSTRAINT clubs_address_not_blank CHECK (address ~ '\S'),
    ADD CONSTRAINT clubs_latitude_range CHECK (latitude BETWEEN -90 AND 90),
    ADD CONSTRAINT clubs_longitude_range CHECK (longitude BETWEEN -180 AND 180),
    -- ...and this one is never NULL: half a point is refused.
    ADD CONSTRAINT clubs_point_both_or_none CHECK ((latitude IS NULL) = (longitude IS NULL));

COMMIT;
