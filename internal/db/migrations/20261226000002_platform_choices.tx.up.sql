-- The group each Platform is listed in, and whether it is offered to a user
-- who made no choice about it. A new Platform is off unless its migration says
-- otherwise; those here so far are on.
ALTER TABLE public.platforms
    ADD COLUMN platform_group text,
    ADD COLUMN on_by_default boolean NOT NULL DEFAULT false;

UPDATE public.platforms SET on_by_default = true, platform_group = CASE
    WHEN name LIKE 'playstation%' THEN 'playstation'
    WHEN name LIKE 'xbox%' THEN 'xbox'
    WHEN name LIKE 'nintendo-%' THEN 'nintendo'
    WHEN name LIKE 'sega-%' THEN 'sega'
    WHEN name = 'meta-quest' THEN 'vr'
    ELSE 'pc_mobile'
END;

ALTER TABLE public.platforms
    ALTER COLUMN platform_group SET NOT NULL,
    ADD CONSTRAINT platforms_platform_group_check CHECK (platform_group IN (
        'pc_mobile', 'playstation', 'xbox', 'nintendo', 'sega', 'atari', 'vr',
        'home_computers', 'other_consoles', 'other_handhelds'));

-- The Platforms a user turned on or off. One without a row follows its default.
CREATE TABLE public.user_platform_choices (
    user_id text NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    platform text NOT NULL REFERENCES public.platforms(name) ON DELETE CASCADE,
    enabled boolean NOT NULL,
    PRIMARY KEY (user_id, platform)
);
