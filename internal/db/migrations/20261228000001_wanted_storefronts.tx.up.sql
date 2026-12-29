-- The Storefronts the user would buy a wishlisted game from (#2189). Only
-- internal/pricetracking writes these. No row for a game: the user's default
-- Storefronts.
CREATE TABLE price_wanted_storefronts (
    user_game_id text NOT NULL,
    storefront text NOT NULL
);

ALTER TABLE ONLY price_wanted_storefronts
    ADD CONSTRAINT price_wanted_storefronts_pkey PRIMARY KEY (user_game_id, storefront);
ALTER TABLE ONLY price_wanted_storefronts
    ADD CONSTRAINT price_wanted_storefronts_user_game_id_fkey FOREIGN KEY (user_game_id)
        REFERENCES user_games(id) ON DELETE CASCADE;
ALTER TABLE ONLY price_wanted_storefronts
    ADD CONSTRAINT price_wanted_storefronts_storefront_fkey FOREIGN KEY (storefront)
        REFERENCES storefronts(name) ON DELETE RESTRICT;

-- The Storefronts a game is tracked on, which a later change of the user's
-- default leaves alone.
ALTER TABLE price_targets ADD COLUMN storefronts text[] DEFAULT '{steam,gog}' NOT NULL;
