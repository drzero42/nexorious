ALTER TABLE jobs ADD COLUMN error_code TEXT, ADD COLUMN error_params JSONB;
ALTER TABLE job_items ADD COLUMN error_code TEXT, ADD COLUMN error_params JSONB;
