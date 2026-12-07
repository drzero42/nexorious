-- Reject a user_games.play_status that is not an enum.PlayStatus value
-- (#1697). Every write path already validates; before #1696 a POST with an
-- empty play_status could store '', so reset anything outside the enum to the
-- column's default first.
--
-- A status added to enum.PlayStatus must be added here too, by a new
-- migration; TestPlayStatusCheckMatchesEnum fails until it is.

UPDATE user_games
   SET play_status = 'not_started'
 WHERE play_status NOT IN ('not_started', 'in_progress', 'completed', 'mastered', 'dominated', 'shelved', 'dropped', 'replay');

ALTER TABLE user_games ADD CONSTRAINT user_games_play_status_check
    CHECK (play_status IN ('not_started', 'in_progress', 'completed', 'mastered', 'dominated', 'shelved', 'dropped', 'replay'));
