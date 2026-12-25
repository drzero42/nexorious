-- #2125: the ID IGDB keeps for an Owned extra in its store records, for a
-- storefront that supplies one; empty for any other. The DLC check looks an
-- extra up by it before matching its title.
ALTER TABLE public.owned_extras
    ADD COLUMN igdb_store_id text DEFAULT '' NOT NULL;
