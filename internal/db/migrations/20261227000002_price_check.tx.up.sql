-- The Price check (#2189). Only internal/pricetracking writes this table: a
-- Seller that last didn't answer the user's checks has a row, so the user is
-- told once when that starts and once when it ends.
CREATE TABLE price_seller_outages (
    user_id text NOT NULL,
    seller text NOT NULL,
    since timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY price_seller_outages
    ADD CONSTRAINT price_seller_outages_pkey PRIMARY KEY (user_id, seller);
ALTER TABLE ONLY price_seller_outages
    ADD CONSTRAINT price_seller_outages_user_id_fkey FOREIGN KEY (user_id)
        REFERENCES users(id) ON DELETE CASCADE;

-- The Wishlist events are on by default, but defaults are only seeded for new
-- users and on Reset: subscribe every existing user.
INSERT INTO notification_subscriptions (user_id, event_type)
SELECT u.id, e.event_type
FROM users u
CROSS JOIN (VALUES ('wishlist.target_met'), ('wishlist.listing_gone'), ('wishlist.seller_status')) AS e(event_type)
ON CONFLICT (user_id, event_type) DO NOTHING;
