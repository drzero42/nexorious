-- NULL: the user has not chosen their default Storefronts or Platforms, and gets
-- the ones a new user is offered (#2212).
ALTER TABLE price_tracking_defaults ALTER COLUMN storefronts DROP NOT NULL;
ALTER TABLE price_tracking_defaults ALTER COLUMN platforms DROP NOT NULL;
ALTER TABLE price_tracking_defaults ALTER COLUMN platforms DROP DEFAULT;
