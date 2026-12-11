-- Tag names are unique per user ignoring case (#1744). Merge each user's
-- case-variant duplicates into the oldest tag (created_at, then id): move the
-- others' game links onto it, dropping links the game already has, then delete
-- the others.
CREATE TEMPORARY TABLE tag_merge ON COMMIT DROP AS
SELECT id AS dup_id, keep_id
FROM (
    SELECT id,
           first_value(id) OVER (
               PARTITION BY user_id, LOWER(name)
               ORDER BY created_at, id
           ) AS keep_id
    FROM tags
) ranked
WHERE id <> keep_id;

DELETE FROM user_game_tags ugt
USING tag_merge m
WHERE ugt.tag_id = m.dup_id
  AND EXISTS (
      SELECT 1 FROM user_game_tags kept
      WHERE kept.user_game_id = ugt.user_game_id AND kept.tag_id = m.keep_id
  );

-- Two duplicates of one tag can both link the same game: keep one such link.
DELETE FROM user_game_tags ugt
USING tag_merge m, user_game_tags other, tag_merge om
WHERE ugt.tag_id = m.dup_id
  AND other.tag_id = om.dup_id
  AND om.keep_id = m.keep_id
  AND other.user_game_id = ugt.user_game_id
  AND other.id < ugt.id;

UPDATE user_game_tags ugt
SET tag_id = m.keep_id
FROM tag_merge m
WHERE ugt.tag_id = m.dup_id;

DELETE FROM tags t
USING tag_merge m
WHERE t.id = m.dup_id;

ALTER TABLE tags DROP CONSTRAINT tags_user_id_name_key;
CREATE UNIQUE INDEX tags_user_id_lower_name_key ON tags (user_id, LOWER(name));
