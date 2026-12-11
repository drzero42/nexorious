-- Merged tags stay merged.
DROP INDEX tags_user_id_lower_name_key;
ALTER TABLE tags ADD CONSTRAINT tags_user_id_name_key UNIQUE (user_id, name);
