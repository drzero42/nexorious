-- Whether a Seller says the product is DLC, or a demo, soundtrack or artbook
-- (#2224).
DELETE FROM price_quotes;
ALTER TABLE price_quotes ADD COLUMN dlc boolean NOT NULL;
ALTER TABLE price_quotes ADD COLUMN extra boolean NOT NULL;
