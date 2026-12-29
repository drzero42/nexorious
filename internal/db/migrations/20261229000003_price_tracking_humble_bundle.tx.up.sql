-- Whether the admin lets price tracking ask Humble Bundle (#2232): off until they
-- turn it on. Only internal/pricetracking writes it.
ALTER TABLE ONLY price_tracking_switch
    ADD COLUMN humble_bundle boolean DEFAULT false NOT NULL;
