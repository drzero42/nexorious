-- Where each games row sits among IGDB's versions of one game (#2018),
-- filled in when a game is fetched from IGDB. igdb_original_game_id is the
-- game reached by following version_parent, or parent_game for ports,
-- expanded games and updates, and igdb_version_steps how many steps that took;
-- both are NULL until the game is next fetched or when the steps could not be
-- followed. igdb_remake_of_game_id is, for a remake or remaster, the original
-- of the game it remakes. None is a foreign key: the games in between, and
-- often the original, are not in the games table.
ALTER TABLE games
    ADD COLUMN igdb_version_parent_id integer,
    ADD COLUMN igdb_original_game_id integer,
    ADD COLUMN igdb_version_steps smallint,
    ADD COLUMN igdb_remake_of_game_id integer,
    ADD COLUMN igdb_parent_game_slug text;

CREATE INDEX idx_games_igdb_original_game_id ON games (igdb_original_game_id)
    WHERE igdb_original_game_id IS NOT NULL;
CREATE INDEX idx_games_igdb_remake_of_game_id ON games (igdb_remake_of_game_id)
    WHERE igdb_remake_of_game_id IS NOT NULL;
