-- Add the Web browser platform, for games played in the browser (itch.io's
-- games of type html), linked to itch.io. 82 is IGDB's Web browser platform.
-- No icon yet: the UI shows its first-letter fallback.
INSERT INTO public.platforms (name, display_name, icon, igdb_platform_id, default_storefront)
VALUES ('web-browser', 'Web browser', NULL, 82, 'itch-io');

INSERT INTO public.platform_storefronts (platform, storefront) VALUES ('web-browser', 'itch-io');
