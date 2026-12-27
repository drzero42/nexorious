-- The Platforms wishlisted games are wanted on (#2189). Only
-- internal/pricetracking writes these. No row for a game: it is wanted on the
-- user's default Platforms.
CREATE TABLE price_wanted_platforms (
    user_game_id text NOT NULL,
    platform text NOT NULL
);

ALTER TABLE ONLY price_wanted_platforms
    ADD CONSTRAINT price_wanted_platforms_pkey PRIMARY KEY (user_game_id, platform);
ALTER TABLE ONLY price_wanted_platforms
    ADD CONSTRAINT price_wanted_platforms_user_game_id_fkey FOREIGN KEY (user_game_id)
        REFERENCES user_games(id) ON DELETE CASCADE;
ALTER TABLE ONLY price_wanted_platforms
    ADD CONSTRAINT price_wanted_platforms_platform_fkey FOREIGN KEY (platform)
        REFERENCES platforms(name) ON DELETE RESTRICT;

ALTER TABLE price_tracking_defaults ADD COLUMN platforms text[] DEFAULT '{pc-windows}' NOT NULL;

-- The Platforms a game is tracked for, which a later change of the user's
-- default leaves alone.
ALTER TABLE price_targets ADD COLUMN platforms text[] DEFAULT '{pc-windows}' NOT NULL;

-- The Platforms a product is for. Every listing so far is Steam's or GOG's.
ALTER TABLE price_listings ADD COLUMN platforms text[] DEFAULT '{pc-windows,mac,pc-linux}' NOT NULL;
DELETE FROM price_quotes;
ALTER TABLE price_quotes ADD COLUMN platforms text[] NOT NULL;
