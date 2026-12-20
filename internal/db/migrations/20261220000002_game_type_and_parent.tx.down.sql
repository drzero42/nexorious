DROP INDEX IF EXISTS idx_games_igdb_parent_game_id;

ALTER TABLE games
    DROP COLUMN IF EXISTS igdb_has_dlc,
    DROP COLUMN IF EXISTS igdb_parent_game_title,
    DROP COLUMN IF EXISTS igdb_parent_game_id,
    DROP COLUMN IF EXISTS igdb_game_type;
