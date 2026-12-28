-- The Epic Games Store sync no longer runs legendary, whose per-game metadata
-- cache this table held (#2082). Nothing reads it.
DROP TABLE epic_metadata_cache;
