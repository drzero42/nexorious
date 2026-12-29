-- A sync no longer waits on the user (#2101): a game it cannot match ends its
-- item and stays Unmatched. Every sync item in Pending review ends the way the
-- sync now ends it (completed, with the unmatched result), so a later sync
-- does not report its game as newly Unmatched. A sync Job left with nothing
-- open and its dispatch done completes, so its storefront syncs again. Import
-- items keep waiting in Pending review. The ending effects of these Jobs
-- (notifications, the store-link refresh) do not run.
WITH ended AS (
    UPDATE public.job_items ji
    SET status = 'completed', processed_at = now(), river_job_id = NULL,
        result = '{"unmatched": true}'::jsonb
    FROM public.jobs j
    WHERE j.id = ji.job_id AND j.job_type = 'sync' AND ji.status = 'pending_review'
    RETURNING ji.job_id
)
UPDATE public.jobs j
SET status = 'completed', completed_at = now(), river_job_id = NULL
WHERE j.id IN (SELECT job_id FROM ended)
  AND j.status IN ('pending', 'processing')
  AND j.dispatch_complete
  -- The statement sees the items as they were before ended: every one in
  -- Pending review of a sync Job is ended by it, so only pending ones count.
  AND NOT EXISTS (
      SELECT 1 FROM public.job_items o
      WHERE o.job_id = j.id AND o.status = 'pending');
