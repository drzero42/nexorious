-- Not Interested games become Dropped, the nearest older status (also
-- Finished, also not Beaten), so the narrower constraint can be restored.
ALTER TABLE user_games DROP CONSTRAINT IF EXISTS user_games_play_status_check;

UPDATE user_games
   SET play_status = 'dropped'
 WHERE play_status = 'not_interested';

ALTER TABLE user_games ADD CONSTRAINT user_games_play_status_check
    CHECK (play_status IN ('not_started', 'in_progress', 'completed', 'mastered', 'dominated', 'shelved', 'dropped', 'replay'));
