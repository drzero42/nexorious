package importer

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/importmodel"
)

// ExportFormat names the Nexorious export format in a file's "format" field.
const ExportFormat = "nexorious-library"

// ExportVersion is the version an export is written in.
const ExportVersion = "2.1"

// importableVersions are the versions an upload is accepted in: the current
// one and 2.0, which lacks the fields 2.1 added (is_wishlisted, is_available,
// pools).
var importableVersions = map[string]bool{"2.0": true, ExportVersion: true}

// ExportFile is a Nexorious export file, what an Export writes. Its fields, and
// their order, are the file's shape: an export written now must still import
// into an older release. A new optional field that older releases can ignore
// keeps the ExportVersion; any other change needs a new one.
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
	// PriceTracking is only on a wishlisted game that has any
	// (NewExportPriceTracking).
	PriceTracking *importmodel.PriceTracking `json:"price_tracking,omitempty"`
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

// exportRecord is how an import reads an export's game record: every field
// may be missing, and a missing is_available means available.
type exportRecord struct {
	IGDBID         *int32           `json:"igdb_id"`
	Title          string           `json:"title"`
	PlayStatus     *enum.PlayStatus `json:"play_status"`
	PersonalRating *int32           `json:"personal_rating"`
	IsLoved        bool             `json:"is_loved"`
	IsWishlisted   bool             `json:"is_wishlisted"`
	PersonalNotes  *string          `json:"personal_notes"`
	CreatedAt      string           `json:"created_at"`
	UpdatedAt      string           `json:"updated_at"`
	Platforms      []struct {
		Platform        *string               `json:"platform"`
		Storefront      *string               `json:"storefront"`
		OwnershipStatus *enum.OwnershipStatus `json:"ownership_status"`
		AcquiredDate    *string               `json:"acquired_date"`
		HoursPlayed     *float64              `json:"hours_played"`
		IsAvailable     *bool                 `json:"is_available"`
	} `json:"platforms"`
	Tags []ExportTag `json:"tags"`
	// PriceTracking is read apart (readPriceTracking).
	PriceTracking json.RawMessage `json:"price_tracking"`
}

// game returns the record as an imported game. An IGDB id of 0 or less is
// none, and the game is matched by title. Its price tracking is left out.
func (r exportRecord) game() importmodel.Game {
	g := importmodel.Game{
		Title: r.Title, IsLoved: r.IsLoved, IsWishlisted: r.IsWishlisted,
		PersonalRating: r.PersonalRating, PersonalNotes: r.PersonalNotes,
		CreatedAt: parseDate(r.CreatedAt), UpdatedAt: parseDate(r.UpdatedAt),
	}
	if r.IGDBID != nil && *r.IGDBID > 0 {
		id := *r.IGDBID
		g.IGDBID = &id
	}
	if r.PlayStatus != nil {
		g.PlayStatus = *r.PlayStatus
	}
	for _, p := range r.Platforms {
		c := importmodel.Platform{
			Storefront: p.Storefront, HoursPlayed: p.HoursPlayed, IsAvailable: p.IsAvailable,
		}
		if p.Platform != nil {
			c.Platform = *p.Platform
		}
		if p.OwnershipStatus != nil {
			c.OwnershipStatus = *p.OwnershipStatus
		}
		if p.AcquiredDate != nil {
			c.AcquiredDate = parseDate(*p.AcquiredDate)
		}
		g.Platforms = append(g.Platforms, c)
	}
	for _, t := range r.Tags {
		g.Tags = append(g.Tags, importmodel.Tag{Name: t.Name, Color: t.Color})
	}
	return g
}

// ExportGames returns the games of an uploaded export, in file order, and
// how many records it skipped. A record that is not a JSON object, or has
// neither an IGDB id nor a title, is skipped. A record without an IGDB id is
// matched by title. A record repeating an IGDB id is merged into the first
// record with it: the first record's fields win, and the repeat adds the
// Copies and tags the first lacks.
func ExportGames(ctx context.Context, u ExportUpload) ([]importmodel.Game, int) {
	var games []importmodel.Game
	skipped := 0
	first := make(map[int32]int, len(u.Games))
	for i, raw := range u.Games {
		var rec exportRecord
		if err := json.Unmarshal(raw, &rec); err != nil {
			slog.WarnContext(ctx, "import: malformed game record, skipping", "record_index", i, logging.KeyErr, err, logging.Cat(logging.CategoryValidation))
			skipped++
			continue
		}
		g := rec.game()
		g.PriceTracking = readPriceTracking(ctx, rec.PriceTracking)
		if g.IGDBID == nil && strings.TrimSpace(g.Title) == "" {
			slog.WarnContext(ctx, "import: game record has neither igdb_id nor title, skipping", "record_index", i, logging.Cat(logging.CategoryValidation))
			skipped++
			continue
		}
		if g.IGDBID != nil {
			if at, ok := first[*g.IGDBID]; ok {
				slog.WarnContext(ctx, "import: repeated igdb_id, merged into its first record", "record_index", i, "igdb_id", *g.IGDBID, logging.Cat(logging.CategoryValidation))
				mergeInto(&games[at], g)
				continue
			}
			first[*g.IGDBID] = len(games)
		}
		games = append(games, g)
	}
	return games, skipped
}

// mergeInto adds to dst the Copies and tags of src it lacks. A Copy is the
// same when its platform and storefront are; a tag, when its name is.
func mergeInto(dst *importmodel.Game, src importmodel.Game) {
	type copyKey struct{ platform, storefront string }
	key := func(p importmodel.Platform) copyKey {
		k := copyKey{platform: p.Platform}
		if p.Storefront != nil {
			k.storefront = *p.Storefront
		}
		return k
	}
	haveCopy := map[copyKey]bool{}
	for _, p := range dst.Platforms {
		haveCopy[key(p)] = true
	}
	for _, p := range src.Platforms {
		if !haveCopy[key(p)] {
			haveCopy[key(p)] = true
			dst.Platforms = append(dst.Platforms, p)
		}
	}
	haveTag := map[string]bool{}
	for _, t := range dst.Tags {
		haveTag[t.Name] = true
	}
	for _, t := range src.Tags {
		if !haveTag[t.Name] {
			haveTag[t.Name] = true
			dst.Tags = append(dst.Tags, t)
		}
	}
}

// ExportItems returns the Job items of an uploaded export: its pools item,
// when it has a pools section, then one item per game. The pools item is not
// counted in the Job's total.
func ExportItems(userID string, u ExportUpload, games []importmodel.Game, start time.Time) ([]joblifecycle.NewItem, error) {
	var items []joblifecycle.NewItem
	gamesStart := start
	if u.HasPools() {
		pi, err := poolsItem(userID, u.Pools, start)
		if err != nil {
			return nil, err
		}
		items = append(items, pi)
		gamesStart = start.Add(time.Microsecond)
	}
	gi, err := GameItems(userID, games, gamesStart)
	if err != nil {
		return nil, err
	}
	return append(items, gi...), nil
}
