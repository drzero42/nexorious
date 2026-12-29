-- Whether a Seller says the product is DLC (#2224).
DELETE FROM price_quotes;
ALTER TABLE price_quotes ADD COLUMN dlc boolean NOT NULL;
