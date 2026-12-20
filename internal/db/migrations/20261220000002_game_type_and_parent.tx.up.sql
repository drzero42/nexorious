-- IGDB's game type and parent game of each games row, filled in when a game
-- is fetched from IGDB, so DLC links to its game (#2017). The parent is not a
-- foreign key: the parent game is often not in the games table.
ALTER TABLE games
    ADD COLUMN igdb_game_type smallint,
    ADD COLUMN igdb_parent_game_id integer;

CREATE INDEX idx_games_igdb_parent_game_id ON games (igdb_parent_game_id)
    WHERE igdb_parent_game_id IS NOT NULL;
