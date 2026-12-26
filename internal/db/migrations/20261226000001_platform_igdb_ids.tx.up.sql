-- The IGDB platforms each Platform covers. IGDB lists headsets and regional
-- variants separately, so a Platform can cover several; an IGDB platform
-- belongs to at most one Platform. platforms.igdb_platform_id stays, holding
-- the main one, which is listed here too.
CREATE TABLE public.platform_igdb_ids (
    igdb_platform_id integer PRIMARY KEY,
    platform text NOT NULL REFERENCES public.platforms(name) ON DELETE CASCADE
);

CREATE INDEX idx_platform_igdb_ids_platform ON public.platform_igdb_ids (platform);

-- Meta Quest, with its manual-only store. No icons yet: the UI shows its
-- first-letter fallback. The main ID is Oculus Quest, the first of the line.
INSERT INTO public.storefronts (name, display_name, icon, base_url)
VALUES ('meta-horizon-store', 'Meta Horizon Store', NULL, 'https://www.meta.com/experiences/');

INSERT INTO public.platforms (name, display_name, icon, igdb_platform_id, default_storefront)
VALUES ('meta-quest', 'Meta Quest', NULL, 384, 'meta-horizon-store');

INSERT INTO public.platform_storefronts (platform, storefront) VALUES
    ('meta-quest', 'meta-horizon-store'),
    ('meta-quest', 'itch-io');

INSERT INTO public.platform_igdb_ids (igdb_platform_id, platform)
SELECT igdb_platform_id, name FROM public.platforms WHERE igdb_platform_id IS NOT NULL;

INSERT INTO public.platform_igdb_ids (igdb_platform_id, platform) VALUES
    (165, 'playstation-4'),             -- PlayStation VR
    (390, 'playstation-5'),             -- PlayStation VR2
    (163, 'pc-windows'),                -- SteamVR
    (385, 'pc-windows'),                -- Oculus Rift
    (162, 'pc-windows'),                -- Oculus VR
    (161, 'pc-windows'),                -- Windows Mixed Reality
    (99, 'nintendo-nes'),               -- Family Computer
    (51, 'nintendo-nes'),               -- Family Computer Disk System
    (58, 'nintendo-snes'),              -- Super Famicom
    (306, 'nintendo-snes'),             -- Satellaview
    (416, 'nintendo-64'),               -- 64DD
    (510, 'nintendo-game-boy-advance'), -- e-Reader / Card-e Reader
    (159, 'nintendo-ds'),               -- Nintendo DSi
    (137, 'nintendo-3ds'),              -- New Nintendo 3DS
    (388, 'android'),                   -- Gear VR
    (164, 'android'),                   -- Daydream
    (386, 'meta-quest'),                -- Meta Quest 2
    (471, 'meta-quest');                -- Meta Quest 3
