-- Add Battle.net as a manual-only storefront on PC (Windows) and Mac.
-- Reference-data only: no sync adapter or Connection. The icon is served from
-- ui/frontend/public/logos/storefronts/battle-net/.
INSERT INTO public.storefronts (name, display_name, icon, base_url)
VALUES ('battle-net', 'Battle.net', 'battle-net-icon-light.svg', 'https://battle.net');

INSERT INTO public.platform_storefronts (platform, storefront) VALUES
    ('pc-windows', 'battle-net'),
    ('mac', 'battle-net');
