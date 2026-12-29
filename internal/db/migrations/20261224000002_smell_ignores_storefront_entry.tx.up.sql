-- #2124: an Ignore of the store-disagrees-with-match Check covers one
-- storefront entry (external_game_id) for the store's game it named when
-- ignored (store_igdb_id); a later sync that stores another game lapses it.
-- Other Checks' Ignores leave both NULL and stay one per user game.
ALTER TABLE smell_ignores
    ADD COLUMN external_game_id text,
    ADD COLUMN store_igdb_id integer,
    ADD CONSTRAINT smell_ignores_external_game_id_fkey FOREIGN KEY (external_game_id)
        REFERENCES external_games(id) ON DELETE CASCADE,
    ADD CONSTRAINT smell_ignores_entry_check
        CHECK ((external_game_id IS NULL) = (store_igdb_id IS NULL)),
    DROP CONSTRAINT smell_ignores_user_game_check_key;

CREATE UNIQUE INDEX smell_ignores_user_game_check_key
    ON smell_ignores (user_id, user_game_id, check_id) WHERE external_game_id IS NULL;
CREATE UNIQUE INDEX smell_ignores_entry_check_key
    ON smell_ignores (user_id, external_game_id, check_id) WHERE external_game_id IS NOT NULL;
