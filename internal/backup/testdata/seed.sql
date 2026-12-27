-- The rows the backup tests carry through a backup and a restore: every kind
-- of value the schema holds, with text COPY has to escape. The version 1
-- archives beside this file hold them too (see README.md).
INSERT INTO users (id, username, password_hash, is_admin, created_at, updated_at) VALUES
  ('seed-user', 'seed', 'hash', true, '2026-01-02 03:04:05.678901+00', '2026-07-01 00:00:00+02');
INSERT INTO games (id, title, description, release_date, rating_average, created_at, last_updated) VALUES
  (1, E'tab\there', E'line one\nline two\\nnot a break\r\nend', '1998-11-21', 97.35, '2026-01-01 00:00:00+00', '2026-01-01 00:00:00+00'),
  (2, E'\\.', E'\\.\n\\N\nCOPY public.users (id) FROM stdin;\n', NULL, NULL, '2026-01-01 00:00:00+00', '2026-01-01 00:00:00+00'),
  (3, 'Pokémon ポケモン 🎮', '', '0044-03-15 BC', 0.1, '2026-01-01 00:00:00+00', '2026-01-01 00:00:00+00');
INSERT INTO user_games (id, user_id, game_id, personal_notes, is_loved) VALUES
  ('seed-ug-1', 'seed-user', 1, '<p>"quoted" &amp; ''single''</p>', true),
  ('seed-ug-2', 'seed-user', 2, NULL, false);
INSERT INTO user_game_platforms (id, user_game_id, platform, storefront, hours_played, acquired_date) VALUES
  ('seed-ugp-1', 'seed-ug-1', 'pc-windows', 'steam', 12.5, '2024-02-29');
INSERT INTO tags (id, user_id, name, color) VALUES ('seed-tag', 'seed-user', E'back\\slash', '#ff0000');
INSERT INTO user_game_tags (id, user_game_id, tag_id) VALUES ('seed-ugt', 'seed-ug-1', 'seed-tag');
INSERT INTO pools (id, user_id, name, position, filter) VALUES
  ('seed-pool', 'seed-user', 'Next', 0, E'{"q": "a\\"b\\\\c\\n", "n": 1.50, "list": [null, true]}');
INSERT INTO external_games (id, user_id, storefront, external_id, title, source_metadata) VALUES
  ('seed-eg', 'seed-user', 'steam', '10', 'External', '{"k": "v"}');
INSERT INTO owned_extras (user_id, storefront, external_id, title, platforms, ownership_status, parent_external_id, parent_title) VALUES
  ('seed-user', 'steam', '11', 'Extra', ARRAY['pc-windows', E'a,"b"\\c', ''], 'owned', '10', 'External');
INSERT INTO rate_limiter_tokens (key, tokens, last_refill) VALUES ('seed', 0.1::float8 + 0.2::float8, 'infinity');
INSERT INTO river_job (args, kind, max_attempts) VALUES ('{}', 'queued_when_the_backup_was_taken', 1);
SELECT setval('river_job_id_seq', 4711, true);
