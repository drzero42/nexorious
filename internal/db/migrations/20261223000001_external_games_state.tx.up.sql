-- An External game's state (#2101): Skipped, Failed, Matched or Unmatched, in
-- that order of precedence. failed_at is the one part a column does not
-- already hold: internal/externalgame sets it when the game's sync item fails
-- and clears it with any decision, search result or library write.
ALTER TABLE external_games ADD COLUMN failed_at timestamptz;

-- A game is failed by the rule the storefront view used until now: its newest
-- item failed and nothing wrote it to the library since, unless an item of it
-- waits in Pending review in an active Job (it showed as in review).
UPDATE external_games eg
SET failed_at = COALESCE(ni.processed_at, ni.created_at)
FROM (
    SELECT DISTINCT ON (external_game_id) external_game_id, status, created_at, processed_at
    FROM job_items
    WHERE external_game_id IS NOT NULL
    ORDER BY external_game_id, created_at DESC, id DESC
) ni
WHERE ni.external_game_id = eg.id
  AND ni.status = 'failed'
  AND (eg.library_written_at IS NULL OR eg.library_written_at < COALESCE(ni.processed_at, ni.created_at))
  AND NOT EXISTS (
      SELECT 1 FROM job_items r JOIN jobs rj ON rj.id = r.job_id
      WHERE r.external_game_id = eg.id AND r.status = 'pending_review'
        AND rj.status IN ('pending', 'processing'));

ALTER TABLE external_games ADD COLUMN state text NOT NULL GENERATED ALWAYS AS (
    CASE
        WHEN is_skipped THEN 'skipped'
        WHEN failed_at IS NOT NULL THEN 'failed'
        WHEN resolved_igdb_id IS NOT NULL THEN 'matched'
        ELSE 'unmatched'
    END
) STORED;
