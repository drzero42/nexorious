ALTER TABLE public.external_games
    DROP CONSTRAINT external_games_store_id_one_check,
    DROP CONSTRAINT external_games_store_id_result_check,
    DROP COLUMN store_id_igdb_title,
    DROP COLUMN store_id_igdb_id,
    DROP COLUMN store_id_result,
    DROP COLUMN igdb_store_id;
