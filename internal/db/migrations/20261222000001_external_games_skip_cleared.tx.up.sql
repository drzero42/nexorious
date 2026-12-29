-- A user's Unskip sets skip_cleared, so the sync's own Skip of a title whose
-- name says it is not a game (#2100) never comes back after the user undid it.
ALTER TABLE external_games ADD COLUMN skip_cleared boolean NOT NULL DEFAULT false;
