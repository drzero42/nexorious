package customcover

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/google/uuid"

	"github.com/drzero42/nexorious/internal/db/models"
)

// DirName is the directory under STORAGE_PATH the covers are in.
const DirName = "custom_covers"

// Dir is the directory the covers are in.
func Dir(storagePath string) string { return filepath.Join(storagePath, DirName) }

// Path is the file of the cover named name. Open a cover a Game names with
// [Open], never through Path.
func Path(storagePath, name string) string { return filepath.Join(Dir(storagePath), name) }

// Open opens the cover a Game names. The name is not trusted: a restore loads
// it as the Backup has it. Any name but that of a regular file directly in the
// cover directory finds no cover, and the error is [fs.ErrNotExist].
func Open(storagePath, name string) (*os.File, error) {
	notACover := fmt.Errorf("custom cover %q: %w", name, fs.ErrNotExist)
	if name == "." || name == ".." || filepath.Base(name) != name {
		return nil, notACover
	}
	f, err := os.OpenInRoot(Dir(storagePath), name)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = notACover
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// Save stores a cover Process returned and gives it a new name. The caller
// records the name only once the file is whole, so a Backup never holds a
// Game with half a cover.
func Save(storagePath string, cover []byte) (name string, err error) {
	if err := os.MkdirAll(Dir(storagePath), 0o750); err != nil {
		return "", fmt.Errorf("create the custom cover directory: %w", err)
	}
	name = uuid.NewString() + ".jpg"
	if err := os.WriteFile(Path(storagePath, name), cover, 0o600); err != nil {
		return "", fmt.Errorf("write custom cover: %w", err)
	}
	return name, nil
}

// Source says where the cover a user sees for their Game comes from.
type Source string

const (
	SourceCustom Source = "custom"
	SourceIGDB   Source = "igdb"
	SourceNone   Source = "none"
)

// Columns selects the cover a user sees for their Game, as cover_art_url, and
// its Source, as cover_source. It is Pick for a raw query, and needs the
// user_games row as ug and the games row as g.
const Columns = `CASE WHEN ug.custom_cover IS NULL THEN g.cover_art_url
	     ELSE '/api/user-games/' || ug.id || '/cover/' || ug.custom_cover END AS cover_art_url,
	CASE WHEN ug.custom_cover IS NOT NULL THEN 'custom'
	     WHEN g.cover_art_url IS NOT NULL THEN 'igdb'
	     ELSE 'none' END AS cover_source`

// Pick returns the URL of the cover the user sees for ug, nil when there is
// none, and its Source. ug.Game must be loaded.
func Pick(ug *models.UserGame) (*string, Source) {
	switch {
	case ug.CustomCover != nil:
		url := "/api/user-games/" + ug.ID + "/cover/" + *ug.CustomCover
		return &url, SourceCustom
	case ug.Game != nil && ug.Game.CoverArtUrl != nil:
		return ug.Game.CoverArtUrl, SourceIGDB
	default:
		return nil, SourceNone
	}
}
