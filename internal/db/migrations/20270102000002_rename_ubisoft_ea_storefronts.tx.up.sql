-- Show UPlay and Origin/EA App under their current brand names. The slugs stay,
-- so existing copies, exports and API clients are unaffected.
UPDATE public.storefronts SET display_name = 'Ubisoft Connect' WHERE name = 'uplay';
UPDATE public.storefronts SET display_name = 'EA app' WHERE name = 'origin-ea-app';
