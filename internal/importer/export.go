package importer

import (
	"encoding/json"
	"time"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/enum"
)

// ExportFormat names the Nexorious export format in a file's "format" field.
const ExportFormat = "nexorious-library"

// ExportVersion is the version an export is written in.
const ExportVersion = "2.1"

// importableVersions are the versions an upload is accepted in: the current
// one and 2.0, which lacks the fields 2.1 added (is_wishlisted, is_available,
// pools).
var importableVersions = map[string]bool{"2.0": true, ExportVersion: true}

// ExportFile is a Nexorious export file, what an Export writes. Its fields, and their order, are the
// file's shape: an export written now must still import into an older
// release, so they change only with a new ExportVersion.
type ExportFile struct {
	Format     string       `json:"format"`
	Version    string       `json:"version"`
	ExportedAt string       `json:"exported_at"`
	Games      []ExportGame `json:"games"`
	Pools      []ExportPool `json:"pools"`
}

// ExportGame is one game in an export.
type ExportGame struct {
	IGDBID         int32            `json:"igdb_id"`
	Title          string           `json:"title"`
	PlayStatus     *enum.PlayStatus `json:"play_status"`
	PersonalRating *int32           `json:"personal_rating"`
	IsLoved        bool             `json:"is_loved"`
	IsWishlisted   bool             `json:"is_wishlisted"`
	PersonalNotes  *string          `json:"personal_notes"`
	CreatedAt      string           `json:"created_at"`
	UpdatedAt      string           `json:"updated_at"`
	Platforms      []ExportPlatform `json:"platforms"`
	Tags           []ExportTag      `json:"tags"`
}

// ExportPlatform is one Copy of an exported game.
type ExportPlatform struct {
	Platform        *string               `json:"platform"`
	Storefront      *string               `json:"storefront"`
	OwnershipStatus *enum.OwnershipStatus `json:"ownership_status"`
	AcquiredDate    *string               `json:"acquired_date"`
	HoursPlayed     *float64              `json:"hours_played"`
	IsAvailable     bool                  `json:"is_available"`
}

// ExportTag is one tag on an exported game.
type ExportTag struct {
	Name  string  `json:"name"`
	Color *string `json:"color"`
}

// ExportPool is one pool in an export, its members named by IGDB id.
type ExportPool struct {
	Name     string           `json:"name"`
	Color    *string          `json:"color"`
	Position int              `json:"position"`
	Filter   json.RawMessage  `json:"filter,omitempty"`
	Games    []ExportPoolGame `json:"games"`
}

// ExportPoolGame is a pool membership: no position is a Candidate, a
// position is queued.
type ExportPoolGame struct {
	IGDBID   int32 `json:"igdb_id"`
	Position *int  `json:"position"`
}

// NewExport returns an export of games and pools in the current version,
// stamped with the time now.
func NewExport(games []ExportGame, pools []ExportPool) ExportFile {
	return ExportFile{
		Format:     ExportFormat,
		Version:    ExportVersion,
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		Games:      games,
		Pools:      pools,
	}
}

// ExportUpload is an uploaded export that passed the file checks: its game
// records and its pools section, still raw. Each game record is checked on
// its own when the Job items are built.
type ExportUpload struct {
	Games []json.RawMessage
	Pools json.RawMessage
}

// HasPools reports whether the upload carries a pools section.
func (u ExportUpload) HasPools() bool {
	return len(u.Pools) > 0 && string(u.Pools) != "null"
}

// ReadExport checks an uploaded export file and returns its game records and
// pools. It refuses, as an *apierror.Error, a file that is not JSON, names
// another format, is in a version it cannot import (naming a legacy 1.x
// version when the file has one), or has no games. A file without a format
// is accepted.
func ReadExport(body []byte) (ExportUpload, error) {
	var file struct {
		Format        *string           `json:"format"`
		Version       string            `json:"version"`
		ExportVersion string            `json:"export_version"` // legacy 1.x key, used only for the refusal
		Games         []json.RawMessage `json:"games"`
		Pools         json.RawMessage   `json:"pools"`
	}
	if err := json.Unmarshal(body, &file); err != nil {
		return ExportUpload{}, apierror.New(apierror.FileNotJSON)
	}
	if file.Format != nil && *file.Format != ExportFormat {
		return ExportUpload{}, apierror.New(apierror.UnsupportedImportFile)
	}
	if !importableVersions[file.Version] {
		if file.ExportVersion != "" {
			return ExportUpload{}, apierror.New(apierror.UnsupportedLegacyFile, apierror.P("version", file.ExportVersion))
		}
		return ExportUpload{}, apierror.New(apierror.UnsupportedImportFile)
	}
	if len(file.Games) == 0 {
		return ExportUpload{}, apierror.New(apierror.NoGamesArray)
	}
	return ExportUpload{Games: file.Games, Pools: file.Pools}, nil
}
