-- The file name of the cover a user chose for their game, NULL without one
-- (#2225).
ALTER TABLE user_games ADD COLUMN custom_cover text;
