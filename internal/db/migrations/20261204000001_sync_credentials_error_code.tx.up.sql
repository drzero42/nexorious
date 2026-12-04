-- Sync Jobs that failed for their credentials before the error codes existed
-- (20261202000001) carry the message but no code. The outage rule in
-- internal/storefront matches the code, so give it to them.
UPDATE jobs
   SET error_code = 'storefront_credentials_rejected'
 WHERE job_type = 'sync'
   AND status = 'failed'
   AND error_message = 'credentials error'
   AND error_code IS NULL;
