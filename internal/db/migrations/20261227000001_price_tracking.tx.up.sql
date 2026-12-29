-- Price tracking of wishlisted games (#2189). Only internal/pricetracking
-- writes these tables. Prices are hundredths of their currency.

-- What a user starts tracking a game with. No row: never confirmed.
CREATE TABLE price_tracking_defaults (
    user_id text NOT NULL,
    storefronts text[] NOT NULL,
    min_discount smallint NOT NULL,
    frequency text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY price_tracking_defaults
    ADD CONSTRAINT price_tracking_defaults_pkey PRIMARY KEY (user_id);
ALTER TABLE ONLY price_tracking_defaults
    ADD CONSTRAINT price_tracking_defaults_user_id_fkey FOREIGN KEY (user_id)
        REFERENCES users(id) ON DELETE CASCADE;

-- The Price target of a wishlisted game. A game is tracked when it has a row.
CREATE TABLE price_targets (
    user_game_id text NOT NULL,
    min_discount smallint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY price_targets
    ADD CONSTRAINT price_targets_pkey PRIMARY KEY (user_game_id);
ALTER TABLE ONLY price_targets
    ADD CONSTRAINT price_targets_user_game_id_fkey FOREIGN KEY (user_game_id)
        REFERENCES user_games(id) ON DELETE CASCADE;

-- What was found at each Seller when tracking started: the products IGDB
-- names there, and the outcome (NULL: that Seller was not asked).
CREATE TABLE price_target_sellers (
    user_game_id text NOT NULL,
    seller text NOT NULL,
    igdb_product_ids text[] NOT NULL,
    outcome text
);

ALTER TABLE ONLY price_target_sellers
    ADD CONSTRAINT price_target_sellers_pkey PRIMARY KEY (user_game_id, seller);
ALTER TABLE ONLY price_target_sellers
    ADD CONSTRAINT price_target_sellers_user_game_id_fkey FOREIGN KEY (user_game_id)
        REFERENCES price_targets(user_game_id) ON DELETE CASCADE;

-- checked_at is NULL until a price is looked up in the user's deal region,
-- and the state and price are then not known. notified_price is the lowest
-- price the user was told of in the sale that is on. pending_notice is what
-- the user is still to be told.
CREATE TABLE price_listings (
    id text NOT NULL,
    user_game_id text NOT NULL,
    seller text NOT NULL,
    product_id text NOT NULL,
    title text NOT NULL,
    url text NOT NULL,
    state text,
    price bigint,
    regular_price bigint,
    currency text,
    checked_at timestamp with time zone,
    max_price bigint,
    max_price_currency text,
    notified_price bigint,
    pending_notice text,
    -- clock_timestamp() keeps the order of listings added together.
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL
);

ALTER TABLE ONLY price_listings
    ADD CONSTRAINT price_listings_pkey PRIMARY KEY (id);
ALTER TABLE ONLY price_listings
    ADD CONSTRAINT price_listings_product_key UNIQUE (user_game_id, seller, product_id);
ALTER TABLE ONLY price_listings
    ADD CONSTRAINT price_listings_user_game_id_fkey FOREIGN KEY (user_game_id)
        REFERENCES price_targets(user_game_id) ON DELETE CASCADE;

-- Prices fetched lately, shared by every user (they are public).
CREATE TABLE price_quotes (
    seller text NOT NULL,
    product_id text NOT NULL,
    region text NOT NULL,
    title text NOT NULL,
    url text NOT NULL,
    state text NOT NULL,
    price bigint,
    regular_price bigint,
    currency text,
    fetched_at timestamp with time zone NOT NULL
);

ALTER TABLE ONLY price_quotes
    ADD CONSTRAINT price_quotes_pkey PRIMARY KEY (seller, product_id, region);
