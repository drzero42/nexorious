-- Widen the play_status CHECK constraint with not_interested, the play status
-- of a game the user owns but never means to play (#2020).
ALTER TABLE user_games DROP CONSTRAINT IF EXISTS user_games_play_status_check;

ALTER TABLE user_games ADD CONSTRAINT user_games_play_status_check
    CHECK (play_status IN ('not_started', 'in_progress', 'completed', 'mastered', 'dominated', 'shelved', 'dropped', 'not_interested', 'replay'));
