ALTER TABLE price_quotes DROP COLUMN platforms;
ALTER TABLE price_listings DROP COLUMN platforms;
ALTER TABLE price_targets DROP COLUMN platforms;
ALTER TABLE price_tracking_defaults DROP COLUMN platforms;
DROP TABLE price_wanted_platforms;
