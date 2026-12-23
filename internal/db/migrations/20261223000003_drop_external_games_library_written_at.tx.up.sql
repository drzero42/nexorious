-- #2112: nothing reads library_written_at since the storefront view reads the
-- stored state (ADR 0019).
ALTER TABLE public.external_games DROP COLUMN library_written_at;
