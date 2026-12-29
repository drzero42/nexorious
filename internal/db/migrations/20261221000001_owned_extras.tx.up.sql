-- The Owned extras a storefront last listed for a user (#2076): the items the
-- user bought for a game (expansions, costumes, unlock keys), kept until IGDB
-- says which of them are DLC of their parent game; only those are imported.
-- Each sync of the storefront replaces its rows. Only internal/dlcimport
-- writes it.
CREATE TABLE owned_extras (
    user_id text NOT NULL,
    storefront text NOT NULL,
    external_id text NOT NULL,
    title text NOT NULL,
    platforms text[] NOT NULL,
    ownership_status text NOT NULL,
    parent_external_id text NOT NULL,
    parent_title text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY owned_extras
    ADD CONSTRAINT owned_extras_pkey PRIMARY KEY (user_id, storefront, external_id);
ALTER TABLE ONLY owned_extras
    ADD CONSTRAINT owned_extras_user_id_fkey FOREIGN KEY (user_id)
        REFERENCES users(id) ON DELETE CASCADE;
CREATE INDEX idx_owned_extras_parent ON owned_extras (user_id, storefront, parent_external_id);
