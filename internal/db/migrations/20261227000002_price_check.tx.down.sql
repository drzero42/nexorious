DELETE FROM notification_subscriptions
WHERE event_type IN ('wishlist.target_met', 'wishlist.listing_gone', 'wishlist.seller_status');
DROP TABLE price_seller_outages;
