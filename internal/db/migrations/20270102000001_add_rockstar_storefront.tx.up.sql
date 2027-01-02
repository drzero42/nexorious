-- Add Rockstar Store as a manual-only storefront on PC (Windows).
-- Reference-data only: no sync adapter or Connection. The icon is served from
-- ui/frontend/public/logos/storefronts/rockstar-store/.
INSERT INTO public.storefronts (name, display_name, icon, base_url)
VALUES ('rockstar-store', 'Rockstar Store', 'rockstar-store-icon-light.svg', 'https://store.rockstargames.com');

INSERT INTO public.platform_storefronts (platform, storefront) VALUES
    ('pc-windows', 'rockstar-store');
