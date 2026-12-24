DELETE FROM smell_ignores WHERE external_game_id IS NOT NULL;
DROP INDEX smell_ignores_entry_check_key;
DROP INDEX smell_ignores_user_game_check_key;
ALTER TABLE smell_ignores
    DROP CONSTRAINT smell_ignores_entry_check,
    DROP CONSTRAINT smell_ignores_external_game_id_fkey,
    DROP COLUMN store_igdb_id,
    DROP COLUMN external_game_id,
    ADD CONSTRAINT smell_ignores_user_game_check_key UNIQUE (user_id, user_game_id, check_id);
