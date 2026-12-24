-- #2124: the release year of the game an External game's Store ID names, so
-- Library health can tell apart two games of one title. NULL until a lookup
-- names one game with a known release date; set and cleared with
-- store_id_igdb_title.
ALTER TABLE public.external_games
    ADD COLUMN store_id_igdb_year smallint,
    ADD CONSTRAINT external_games_store_id_year_check
        CHECK (store_id_igdb_year IS NULL OR store_id_result = 'one');
