-- Values the up step reset stay not_started: the old ones are gone.
ALTER TABLE user_games DROP CONSTRAINT IF EXISTS user_games_play_status_check;
