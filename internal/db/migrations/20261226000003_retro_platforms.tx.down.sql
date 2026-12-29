-- A Platform a user has a Copy on stays, with its storefronts
-- (user_game_platforms restricts the delete).
DELETE FROM public.platform_igdb_ids WHERE igdb_platform_id IN (440, 441);

DELETE FROM public.platforms p WHERE NOT p.on_by_default
    AND NOT EXISTS (SELECT 1 FROM public.user_game_platforms u WHERE u.platform = p.name);

DELETE FROM public.storefronts s
WHERE s.name IN ('playdate-catalog', 'stadia-store', 'ouya-store', 'blackberry-world', 'zeebo')
    AND NOT EXISTS (SELECT 1 FROM public.platforms p WHERE p.default_storefront = s.name)
    AND NOT EXISTS (SELECT 1 FROM public.user_game_platforms u WHERE u.storefront = s.name);
