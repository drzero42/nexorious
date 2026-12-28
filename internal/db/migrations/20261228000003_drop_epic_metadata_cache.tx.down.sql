-- Restores the table as 20261209000001 made it; its rows are not restored.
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
