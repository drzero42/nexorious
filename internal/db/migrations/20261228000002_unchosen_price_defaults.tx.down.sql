UPDATE price_tracking_defaults SET storefronts = COALESCE(storefronts, '{steam,gog}'), platforms = COALESCE(platforms, '{pc-windows}');
ALTER TABLE price_tracking_defaults ALTER COLUMN platforms SET DEFAULT '{pc-windows}';
ALTER TABLE price_tracking_defaults ALTER COLUMN platforms SET NOT NULL;
ALTER TABLE price_tracking_defaults ALTER COLUMN storefronts SET NOT NULL;
