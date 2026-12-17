-- Remove the Web browser platform with the rows a sync gave it: a game whose
-- only platform it was is left without platform rows until the next sync. A
-- user's own game on it keeps the platform (user_game_platforms restricts the
-- delete), so the platform stays then.
DELETE FROM public.external_game_platforms WHERE platform = 'web-browser';
DELETE FROM public.platform_storefronts WHERE platform = 'web-browser'
    AND NOT EXISTS (SELECT 1 FROM public.user_game_platforms WHERE platform = 'web-browser');
DELETE FROM public.platforms WHERE name = 'web-browser'
    AND NOT EXISTS (SELECT 1 FROM public.user_game_platforms WHERE platform = 'web-browser');
