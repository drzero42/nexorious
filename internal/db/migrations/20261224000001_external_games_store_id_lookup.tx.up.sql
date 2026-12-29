-- #2121: a sync looks up a game's store ID in IGDB's store records and
-- matches an undecided game to the game the ID names, before precedent.
-- igdb_store_id is the ID IGDB keeps for the product (for Steam, GOG and
-- Microsoft Store, the store ID). store_id_result is the stored lookup
-- result, NULL until a lookup succeeded: 'one' names store_id_igdb_id (and
-- its IGDB title), 'none' and 'several' name no single game.
ALTER TABLE public.external_games
    ADD COLUMN igdb_store_id text,
    ADD COLUMN store_id_result text,
    ADD COLUMN store_id_igdb_id integer,
    ADD COLUMN store_id_igdb_title text,
    ADD CONSTRAINT external_games_store_id_result_check
        CHECK (store_id_result IN ('one', 'none', 'several')),
    ADD CONSTRAINT external_games_store_id_one_check
        CHECK (COALESCE(store_id_result = 'one', false)
               = (store_id_igdb_id IS NOT NULL AND store_id_igdb_title IS NOT NULL));
