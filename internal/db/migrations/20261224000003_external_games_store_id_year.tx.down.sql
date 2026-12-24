ALTER TABLE public.external_games
    DROP CONSTRAINT external_games_store_id_year_check,
    DROP COLUMN store_id_igdb_year;
