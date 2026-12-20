DROP INDEX IF EXISTS idx_games_igdb_remake_of_game_id;
DROP INDEX IF EXISTS idx_games_igdb_original_game_id;

ALTER TABLE games
    DROP COLUMN IF EXISTS igdb_parent_game_slug,
    DROP COLUMN IF EXISTS igdb_remake_of_game_id,
    DROP COLUMN IF EXISTS igdb_version_steps,
    DROP COLUMN IF EXISTS igdb_original_game_id,
    DROP COLUMN IF EXISTS igdb_version_parent_id;
