package usergame

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	nexdb "github.com/drzero42/nexorious/internal/db"
	"github.com/drzero42/nexorious/internal/db/models"
)

// MaxTagNameLen is the longest tag name, in characters.
const MaxTagNameLen = 100

// NormalizeTagName applies the one rule for a tag name: it is trimmed and
// 1–MaxTagNameLen characters long. Uniqueness per user, ignoring case, is
// enforced by the database (tags_user_id_lower_name_key). An invalid name is
// an *apierror.Error (TagNameRequired or TagNameTooLong) wrapping
// ErrValidation.
func NormalizeTagName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", apierror.New(apierror.TagNameRequired).Wrap(ErrValidation)
	}
	if utf8.RuneCountInString(name) > MaxTagNameLen {
		return "", apierror.New(apierror.TagNameTooLong, apierror.P("max", MaxTagNameLen)).Wrap(ErrValidation)
	}
	return name, nil
}

// CreateTag creates the caller's tag `name` with `color`. A name another of
// the user's tags has, ignoring case, is apierror.TagNameTaken wrapping
// ErrConflict; it does not abort a caller's transaction.
func CreateTag(ctx context.Context, db bun.IDB, userID, name string, color *string) (models.Tag, error) {
	name, err := NormalizeTagName(name)
	if err != nil {
		return models.Tag{}, err
	}
	tag, inserted, err := insertTagIfAbsent(ctx, db, userID, name, color)
	if err != nil {
		return models.Tag{}, err
	}
	if !inserted {
		return models.Tag{}, apierror.New(apierror.TagNameTaken).Wrap(ErrConflict)
	}
	return tag, nil
}

// insertTagIfAbsent inserts the user's tag `name` (already normalized) unless
// one with that name ignoring case exists, and reports whether it did. A
// concurrent insert of the same name makes it wait for that transaction to
// end. The conflict target is the tags_user_id_lower_name_key index.
func insertTagIfAbsent(ctx context.Context, db bun.IDB, userID, name string, color *string) (models.Tag, bool, error) {
	now := time.Now().UTC()
	tag := models.Tag{
		ID:        uuid.NewString(),
		UserID:    userID,
		Name:      name,
		Color:     color,
		CreatedAt: now,
		UpdatedAt: now,
	}
	res, err := db.NewInsert().Model(&tag).
		On("CONFLICT (user_id, LOWER(name)) DO NOTHING").
		Exec(ctx)
	if err != nil {
		return models.Tag{}, false, fmt.Errorf("insert tag: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return models.Tag{}, false, fmt.Errorf("insert tag: %w", err)
	}
	return tag, n > 0, nil
}

// TagUpdate is the change UpdateTag makes: a nil Name leaves the name, a nil
// Color leaves the colour unless ClearColor sets it to NULL.
type TagUpdate struct {
	Name       *string
	Color      *string
	ClearColor bool
}

// UpdateTag renames and/or recolours the caller's tag tagID. Renaming to a
// name another of the user's tags has, ignoring case, is
// apierror.TagNameTaken wrapping ErrConflict; renaming to a case variant of
// the tag's own name is allowed. A tag the user does not have is
// apierror.NotFound wrapping ErrNotFound, an update with no change
// ErrValidation. A name clash is a unique violation, so inside a caller's
// transaction it aborts that transaction.
func UpdateTag(ctx context.Context, db bun.IDB, userID, tagID string, u TagUpdate) (models.Tag, error) {
	q := db.NewUpdate().Model((*models.Tag)(nil)).
		Set("updated_at = ?", time.Now().UTC())
	changed := false
	if u.Name != nil {
		name, err := NormalizeTagName(*u.Name)
		if err != nil {
			return models.Tag{}, err
		}
		q = q.Set("name = ?", name)
		changed = true
	}
	if u.ClearColor {
		q = q.Set("color = NULL")
		changed = true
	} else if u.Color != nil {
		q = q.Set("color = ?", *u.Color)
		changed = true
	}
	if !changed {
		return models.Tag{}, fmt.Errorf("no fields to update: %w", ErrValidation)
	}

	var tag models.Tag
	err := q.Where("id = ? AND user_id = ?", tagID, userID).
		Returning("*").
		Scan(ctx, &tag)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return models.Tag{}, apierror.New(apierror.NotFound).Wrap(ErrNotFound)
	case nexdb.IsUniqueViolation(err):
		return models.Tag{}, apierror.New(apierror.TagNameTaken).Wrap(ErrConflict)
	case err != nil:
		return models.Tag{}, fmt.Errorf("update tag: %w", err)
	}
	return tag, nil
}

// DeleteTag deletes the caller's tag tagID and, by cascade, its game links. A
// tag the user does not have is apierror.NotFound wrapping ErrNotFound.
func DeleteTag(ctx context.Context, db bun.IDB, userID, tagID string) error {
	res, err := db.NewDelete().Model((*models.Tag)(nil)).
		Where("id = ? AND user_id = ?", tagID, userID).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("delete tag: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete tag: %w", err)
	}
	if n == 0 {
		return apierror.New(apierror.NotFound).Wrap(ErrNotFound)
	}
	return nil
}

// ResolveOrCreateTag returns the id of the caller's tag named `name`, matching
// case-insensitively after NormalizeTagName, creating the definition (with
// `color`) if it does not exist. An invalid name is NormalizeTagName's error.
// It is safe under concurrency: two resolves of the same new name return the
// same id. Accepts bun.IDB so it runs inside a caller's transaction.
func ResolveOrCreateTag(ctx context.Context, db bun.IDB, userID, name string, color *string) (string, error) {
	name, err := NormalizeTagName(name)
	if err != nil {
		return "", err
	}
	// A concurrent insert of the same name makes this wait for it to commit
	// and then do nothing; the select below then sees the committed row.
	tag, inserted, err := insertTagIfAbsent(ctx, db, userID, name, color)
	if err != nil {
		return "", err
	}
	if inserted {
		return tag.ID, nil
	}
	var id string
	if err := db.NewSelect().Model((*models.Tag)(nil)).Column("id").
		Where("user_id = ? AND LOWER(name) = LOWER(?)", userID, name).
		Scan(ctx, &id); err != nil {
		return "", fmt.Errorf("select tag: %w", err)
	}
	return id, nil
}

// normalizeTagInputs applies NormalizeTagName for adding tags by name: an
// invalid name is skipped, so one bad name does not fail an import, and a name
// that repeats an earlier one ignoring case is dropped (the first one's colour
// wins). It returns the kept tags, names normalized, sorted by lowercased
// name: every transaction then creates new tags in the same order, so two
// imports adding the same new tags in different orders cannot deadlock.
func normalizeTagInputs(tags []TagInput) []TagInput {
	seen := map[string]bool{}
	out := make([]TagInput, 0, len(tags))
	for _, t := range tags {
		name, err := NormalizeTagName(t.Name)
		if err != nil {
			continue
		}
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, TagInput{Name: name, Color: t.Color})
	}
	slices.SortFunc(out, func(a, b TagInput) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

// ReplaceTags sets the complete tag set on a user game to `names`. It resolves
// or creates each name within the caller's tags, then reconciles
// user_game_tags: inserting missing links and deleting links no longer present.
// Names are normalized and de-duplicated case-insensitively, an invalid
// name is skipped (see normalizeTagInputs), and an empty slice clears all
// tags. Accepts bun.IDB so it runs inside a caller's transaction.
func ReplaceTags(ctx context.Context, db bun.IDB, userGameID, userID string, names []string) error {
	desired := map[string]bool{} // tag id -> wanted
	inputs := make([]TagInput, 0, len(names))
	for _, name := range names {
		inputs = append(inputs, TagInput{Name: name})
	}
	for _, t := range normalizeTagInputs(inputs) {
		tagID, err := ResolveOrCreateTag(ctx, db, userID, t.Name, nil)
		if err != nil {
			return err
		}
		desired[tagID] = true
	}

	var existing []models.UserGameTag
	if err := db.NewSelect().Model(&existing).
		Where("user_game_id = ?", userGameID).Scan(ctx); err != nil {
		return fmt.Errorf("select existing tags: %w", err)
	}
	existingIDs := map[string]bool{}
	for _, ugt := range existing {
		existingIDs[ugt.TagID] = true
	}

	var toDelete []string
	for id := range existingIDs {
		if !desired[id] {
			toDelete = append(toDelete, id)
		}
	}
	if len(toDelete) > 0 {
		if _, err := db.NewDelete().Model((*models.UserGameTag)(nil)).
			Where("user_game_id = ?", userGameID).
			Where("tag_id IN (?)", bun.List(toDelete)).
			Exec(ctx); err != nil {
			return fmt.Errorf("delete tag links: %w", err)
		}
	}

	now := time.Now().UTC()
	for id := range desired {
		if existingIDs[id] {
			continue
		}
		ugt := &models.UserGameTag{
			ID:         uuid.NewString(),
			UserGameID: userGameID,
			TagID:      id,
			CreatedAt:  now,
		}
		if _, err := db.NewInsert().Model(ugt).Exec(ctx); err != nil {
			return fmt.Errorf("insert tag link: %w", err)
		}
	}
	return nil
}
