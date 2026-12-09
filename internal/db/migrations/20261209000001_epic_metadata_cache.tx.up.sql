-- legendary's per-game metadata cache for a user's Epic Games Store
-- Connection, one row per file of legendary's metadata/ directory (#1722).
-- It is public catalog data, so it is stored unencrypted and kept out of the
-- stored sign-in (user_sync_configs.storefront_credentials). Only
-- internal/storefront writes it.
CREATE TABLE epic_metadata_cache (
    user_id text NOT NULL,
    file_name text NOT NULL,
    content text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY epic_metadata_cache
    ADD CONSTRAINT epic_metadata_cache_pkey PRIMARY KEY (user_id, file_name);
ALTER TABLE ONLY epic_metadata_cache
    ADD CONSTRAINT epic_metadata_cache_user_id_fkey FOREIGN KEY (user_id)
        REFERENCES users(id) ON DELETE CASCADE;
