-- The admin's switch for price tracking on the whole server (#2189): at most
-- one row. No row: on. Only internal/pricetracking writes it.
CREATE TABLE price_tracking_switch (
    id smallint DEFAULT 1 NOT NULL,
    enabled boolean NOT NULL
);

ALTER TABLE ONLY price_tracking_switch
    ADD CONSTRAINT price_tracking_switch_pkey PRIMARY KEY (id);
ALTER TABLE ONLY price_tracking_switch
    ADD CONSTRAINT price_tracking_switch_one_row CHECK (id = 1);
