-- The retro and less common Platforms, off by default (on_by_default is false
-- unless set). No icons yet: the UI shows its first-letter fallback.

-- Their manual-only stores. Those that closed have no address to link to.
INSERT INTO public.storefronts (name, display_name, icon, base_url) VALUES
    ('playdate-catalog', 'Playdate Catalog', NULL, 'https://play.date/games/'),
    ('stadia-store', 'Stadia Store', NULL, NULL),
    ('ouya-store', 'Ouya Store', NULL, NULL),
    ('blackberry-world', 'BlackBerry World', NULL, NULL),
    ('zeebo', 'Zeebo', NULL, NULL);

INSERT INTO public.platforms (name, display_name, platform_group, igdb_platform_id, default_storefront) VALUES
    ('dos', 'DOS', 'home_computers', 13, 'physical'),
    ('commodore-64', 'Commodore 64/128', 'home_computers', 15, 'physical'),
    ('commodore-16', 'Commodore 16 & Plus/4', 'home_computers', 93, 'physical'),
    ('commodore-vic-20', 'Commodore VIC-20', 'home_computers', 71, 'physical'),
    ('commodore-pet', 'Commodore PET', 'home_computers', 90, 'physical'),
    ('amiga', 'Amiga', 'home_computers', 16, 'physical'),
    ('zx-spectrum', 'ZX Spectrum', 'home_computers', 26, 'physical'),
    ('zx81', 'Sinclair ZX81', 'home_computers', 373, 'physical'),
    ('amstrad-cpc', 'Amstrad CPC', 'home_computers', 25, 'physical'),
    ('amstrad-pcw', 'Amstrad PCW', 'home_computers', 154, 'physical'),
    ('atari-st', 'Atari ST', 'home_computers', 63, 'physical'),
    ('atari-8-bit', 'Atari 8-bit', 'home_computers', 65, 'physical'),
    ('apple-ii', 'Apple II', 'home_computers', 75, 'physical'),
    ('apple-iigs', 'Apple IIGS', 'home_computers', 115, 'physical'),
    ('msx', 'MSX', 'home_computers', 27, 'physical'),
    ('bbc-micro', 'BBC Micro', 'home_computers', 69, 'physical'),
    ('acorn-electron', 'Acorn Electron', 'home_computers', 134, 'physical'),
    ('acorn-archimedes', 'Acorn Archimedes', 'home_computers', 116, 'physical'),
    ('pc-60', 'NEC PC-60', 'home_computers', 157, 'physical'),
    ('pc-88', 'NEC PC-88', 'home_computers', 125, 'physical'),
    ('pc-98', 'NEC PC-98', 'home_computers', 149, 'physical'),
    ('sharp-x1', 'Sharp X1', 'home_computers', 77, 'physical'),
    ('sharp-x68000', 'Sharp X68000', 'home_computers', 121, 'physical'),
    ('fm-7', 'Fujitsu FM-7', 'home_computers', 152, 'physical'),
    ('fm-towns', 'FM Towns', 'home_computers', 118, 'physical'),
    ('ti-99', 'Texas Instruments TI-99', 'home_computers', 129, 'physical'),
    ('trs-80', 'TRS-80', 'home_computers', 126, 'physical'),
    ('trs-80-color-computer', 'TRS-80 Color Computer', 'home_computers', 151, 'physical'),
    ('dragon-32-64', 'Dragon 32/64', 'home_computers', 153, 'physical'),

    ('sega-saturn', 'Sega Saturn', 'sega', 32, 'physical'),
    ('sega-master-system', 'Sega Master System', 'sega', 64, 'physical'),
    ('sega-game-gear', 'Sega Game Gear', 'sega', 35, 'physical'),
    ('sega-cd', 'Sega CD / Mega-CD', 'sega', 78, 'physical'),
    ('sega-32x', 'Sega 32X', 'sega', 30, 'physical'),
    ('sega-sg-1000', 'Sega SG-1000', 'sega', 84, 'physical'),
    ('sega-pico', 'Sega Pico', 'sega', 339, 'physical'),

    ('atari-2600', 'Atari 2600', 'atari', 59, 'physical'),
    ('atari-5200', 'Atari 5200', 'atari', 66, 'physical'),
    ('atari-7800', 'Atari 7800', 'atari', 60, 'physical'),
    ('atari-lynx', 'Atari Lynx', 'atari', 61, 'physical'),
    ('atari-jaguar', 'Atari Jaguar', 'atari', 62, 'physical'),

    ('nintendo-virtual-boy', 'Virtual Boy', 'nintendo', 87, 'physical'),
    ('nintendo-game-and-watch', 'Game & Watch', 'nintendo', 307, 'physical'),
    ('nintendo-pokemon-mini', 'Pokémon mini', 'nintendo', 166, 'physical'),

    ('arcade', 'Arcade', 'other_consoles', 52, 'physical'),
    ('turbografx-16', 'TurboGrafx-16 / PC Engine', 'other_consoles', 86, 'physical'),
    ('neo-geo', 'Neo Geo', 'other_consoles', 80, 'physical'),
    ('3do', '3DO', 'other_consoles', 50, 'physical'),
    ('cd-i', 'Philips CD-i', 'other_consoles', 117, 'physical'),
    ('colecovision', 'ColecoVision', 'other_consoles', 68, 'physical'),
    ('intellivision', 'Intellivision', 'other_consoles', 67, 'physical'),
    ('vectrex', 'Vectrex', 'other_consoles', 70, 'physical'),
    ('odyssey', 'Magnavox Odyssey', 'other_consoles', 88, 'physical'),
    ('odyssey-2', 'Magnavox Odyssey 2 / Videopac', 'other_consoles', 133, 'physical'),
    ('channel-f', 'Fairchild Channel F', 'other_consoles', 127, 'physical'),
    ('bally-astrocade', 'Bally Astrocade', 'other_consoles', 91, 'physical'),
    ('pc-fx', 'PC-FX', 'other_consoles', 274, 'physical'),
    ('apple-pippin', 'Apple Pippin', 'other_consoles', 476, 'physical'),
    ('nuon', 'Nuon', 'other_consoles', 122, 'physical'),
    ('zeebo', 'Zeebo', 'other_consoles', 240, 'zeebo'),
    ('ouya', 'Ouya', 'other_consoles', 72, 'ouya-store'),
    ('google-stadia', 'Google Stadia', 'other_consoles', 170, 'stadia-store'),

    ('playdate', 'Playdate', 'other_handhelds', 381, 'playdate-catalog'),
    ('evercade', 'Evercade', 'other_handhelds', 309, 'physical'),
    ('n-gage', 'Nokia N-Gage', 'other_handhelds', 42, 'physical'),
    ('wonderswan', 'WonderSwan', 'other_handhelds', 57, 'physical'),
    ('neo-geo-pocket', 'Neo Geo Pocket', 'other_handhelds', 119, 'physical'),
    ('game-com', 'Game.com', 'other_handhelds', 379, 'physical'),
    ('gizmondo', 'Gizmondo', 'other_handhelds', 474, 'physical'),
    ('zodiac', 'Tapwave Zodiac', 'other_handhelds', 44, 'physical'),
    ('supervision', 'Watara Supervision', 'other_handhelds', 415, 'physical'),
    ('gamate', 'Gamate', 'other_handhelds', 378, 'physical'),
    ('mega-duck', 'Mega Duck', 'other_handhelds', 408, 'physical'),
    ('arduboy', 'Arduboy', 'other_handhelds', 438, 'itch-io'),

    ('windows-phone', 'Windows Phone', 'pc_mobile', 74, 'microsoft-store'),
    ('windows-mobile', 'Windows Mobile', 'pc_mobile', 405, 'physical'),
    ('blackberry-os', 'BlackBerry OS', 'pc_mobile', 73, 'blackberry-world'),
    ('palm-os', 'Palm OS', 'pc_mobile', 417, 'physical'),

    ('oculus-go', 'Oculus Go', 'vr', 387, 'meta-horizon-store'),
    ('visionos', 'visionOS', 'vr', 472, 'apple-app-store');

-- The Platforms above are the only ones off by default. Each goes with its
-- default storefront, and two with one more.
INSERT INTO public.platform_storefronts (platform, storefront)
SELECT name, default_storefront FROM public.platforms WHERE NOT on_by_default;

INSERT INTO public.platform_storefronts (platform, storefront) VALUES
    ('playdate', 'itch-io'),
    ('arduboy', 'physical');

INSERT INTO public.platform_igdb_ids (igdb_platform_id, platform)
SELECT igdb_platform_id, name FROM public.platforms WHERE NOT on_by_default;

INSERT INTO public.platform_igdb_ids (igdb_platform_id, platform) VALUES
    (94, 'commodore-16'),    -- Commodore Plus/4
    (114, 'amiga'),          -- Amiga CD32
    (158, 'amiga'),          -- Commodore CDTV
    (506, 'amstrad-cpc'),    -- Amstrad GX4000
    (53, 'msx'),             -- MSX2
    (482, 'sega-cd'),        -- Sega CD 32X
    (410, 'atari-jaguar'),   -- Atari Jaguar CD
    (150, 'turbografx-16'),  -- Turbografx-16/PC Engine CD
    (128, 'turbografx-16'),  -- PC Engine SuperGrafx
    (79, 'neo-geo'),         -- Neo Geo MVS
    (136, 'neo-geo'),        -- Neo Geo CD
    (123, 'wonderswan'),     -- WonderSwan Color
    (120, 'neo-geo-pocket'), -- Neo Geo Pocket Color
    -- Add-ons of Platforms that were here already
    (441, 'playstation'),    -- PocketStation
    (440, 'sega-dreamcast'); -- Visual Memory Unit / Visual Memory System
