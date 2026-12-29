-- A user's own game on Meta Quest keeps the platform and its storefront
-- (user_game_platforms restricts the delete), so they stay then.
DROP TABLE public.platform_igdb_ids;

DELETE FROM public.platforms WHERE name = 'meta-quest'
    AND NOT EXISTS (SELECT 1 FROM public.user_game_platforms WHERE platform = 'meta-quest');
DELETE FROM public.storefronts WHERE name = 'meta-horizon-store'
    AND NOT EXISTS (SELECT 1 FROM public.platforms WHERE default_storefront = 'meta-horizon-store')
    AND NOT EXISTS (SELECT 1 FROM public.user_game_platforms WHERE storefront = 'meta-horizon-store');
