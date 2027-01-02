-- The library a user's browser handed over for a storefront whose sync has no
-- Connection (Battle.net, ADR 0027), reduced to the games' ids and titles. It
-- waits here for the sync it started and is cleared once that sync read it.
ALTER TABLE user_sync_configs ADD COLUMN handed_over_library JSONB;
