package dlcimport

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/externalgame"
	"github.com/drzero42/nexorious/internal/igdbgame"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/igdb"
	"github.com/drzero42/nexorious/internal/services/matching"
	"github.com/drzero42/nexorious/internal/storefront"
)

// IGDB is what the check asks IGDB; *igdb.Client is one.
type IGDB interface {
	Configured() bool
	SearchGames(ctx context.Context, query string, limit int, platformIDs []int, show enum.IGDBSearchShow, names igdb.SearchNames) ([]igdb.GameMetadata, error)
	ListDLC(ctx context.Context, parentID int, types []int16) ([]igdb.GameMetadata, error)
	OriginalOf(ctx context.Context, id int) (int, error)
	LookupStoreIDs(ctx context.Context, source int, uids []string) (map[string][]igdb.StoreGame, error)
}

// CheckArgs is the River job args type for "dlc_import_check": the check of
// one parent game's Owned extras.
type CheckArgs struct {
	UserID           string `json:"user_id" bun:"user_id"`
	Storefront       string `json:"storefront" bun:"storefront"`
	ParentExternalID string `json:"parent_external_id" bun:"parent_external_id"`
}

func (CheckArgs) Kind() string { return "dlc_import_check" }

// InsertOpts runs the check after the sync's own workers (priority 1), as the
// metadata fetch, and retries an IGDB failure twice.
func (CheckArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 3, Priority: 2}
}

// CheckWorker imports a parent game's Owned extras that IGDB has as DLC: the
// DLC an extra's Store ID names, or else the one its title matches among the
// DLC of the parent game and of the game the parent is a Version of.
type CheckWorker struct {
	river.WorkerDefaults[CheckArgs]
	DB   *bun.DB
	IGDB IGDB
	// RiverClient inserts the metadata fetch of an imported DLC; nil inserts
	// none.
	RiverClient *river.Client[pgx.Tx]
}

// parentSearchLimit is how many IGDB games a search by the parent's name
// weighs.
const parentSearchLimit = 10

func (w *CheckWorker) Work(ctx context.Context, job *river.Job[CheckArgs]) error {
	a := job.Args
	var extras []models.OwnedExtra
	if err := w.DB.NewSelect().Model(&extras).
		Where("user_id = ? AND storefront = ? AND parent_external_id = ?", a.UserID, a.Storefront, a.ParentExternalID).
		Order("external_id").
		Scan(ctx); err != nil {
		return fmt.Errorf("dlc_import_check: read owned extras: %w", err)
	}
	if len(extras) == 0 || !w.IGDB.Configured() {
		return nil
	}
	eg, owned, err := w.parentGame(ctx, a)
	if err != nil {
		return err
	}
	// The user owns the game here: its extras wait for its match, and a
	// skipped game's extras are not wanted either.
	if owned && (eg.IsSkipped || eg.ResolvedIGDBID == nil) {
		return nil
	}
	extras, err = w.importByStoreID(ctx, a.Storefront, extras)
	if err != nil || len(extras) == 0 {
		return err
	}
	parentTitle := extras[0].ParentTitle
	var parentID int
	parentTitles := []string{parentTitle}
	if owned {
		parentID, parentTitles = int(*eg.ResolvedIGDBID), append(parentTitles, eg.Title)
	} else {
		var ok bool
		if parentID, ok, err = w.searchParent(ctx, parentTitle); err != nil || !ok {
			return err
		}
	}
	// IGDB lists a game's DLC under the original, so a parent that is a
	// Version is checked against its original's DLC too.
	original, err := w.IGDB.OriginalOf(ctx, parentID)
	if err != nil {
		return fmt.Errorf("dlc_import_check: find the original of IGDB game %d: %w", parentID, err)
	}
	var list []igdb.GameMetadata
	for _, id := range slices.Compact([]int{parentID, original}) {
		dlc, err := w.IGDB.ListDLC(ctx, id, enum.DLCGameTypes)
		if err != nil {
			return fmt.Errorf("dlc_import_check: list DLC of IGDB game %d: %w", id, err)
		}
		list = append(list, dlc...)
	}
	if len(list) == 0 {
		return nil
	}
	cands := candidates(list)
	titles := make(map[int32]string, len(cands))
	for i, d := range list {
		titles[cands[i].ID] = d.Title
		if d.ParentGameTitle != nil {
			parentTitles = append(parentTitles, *d.ParentGameTitle)
		}
	}
	for _, e := range extras {
		d := matching.DecideDLC(e.Title, parentTitles, cands)
		if !d.Confident {
			slog.DebugContext(ctx, "dlc_import_check: owned extra is no DLC of its parent",
				logging.KeyExternalID, e.ExternalID, "title", e.Title, "best_score", d.BestScore)
			continue
		}
		if err := w.importDLC(ctx, e, d.ResolvedID, titles[d.ResolvedID]); err != nil {
			return err
		}
	}
	return nil
}

// parentGame returns the parent game's External game at the storefront, and
// whether the user owns the game there.
func (w *CheckWorker) parentGame(ctx context.Context, a CheckArgs) (eg models.ExternalGame, owned bool, err error) {
	err = w.DB.NewSelect().Model(&eg).
		Where("user_id = ? AND storefront = ? AND external_id = ?", a.UserID, a.Storefront, a.ParentExternalID).
		Scan(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return eg, false, fmt.Errorf("dlc_import_check: read parent game: %w", err)
	}
	return eg, err == nil && eg.IsAvailable, nil
}

// importByStoreID imports each of extras whose Store ID names exactly one
// game in IGDB's store records, when that game is DLC, as that DLC. The game
// IGDB lists the DLC under is not compared with the extra's parent game. It
// returns the extras left to the title match: all of them when the lookup
// fails, which is logged only.
func (w *CheckWorker) importByStoreID(ctx context.Context, slug string, extras []models.OwnedExtra) ([]models.OwnedExtra, error) {
	source, ok := storefront.IGDBSource(slug)
	if !ok {
		return extras, nil
	}
	var uids []string
	for _, e := range extras {
		if e.IGDBStoreID != "" {
			uids = append(uids, e.IGDBStoreID)
		}
	}
	if len(uids) == 0 {
		return extras, nil
	}
	found, err := w.IGDB.LookupStoreIDs(ctx, source, uids)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		slog.WarnContext(ctx, "dlc_import_check: store ID lookup failed; matching by title",
			logging.KeySource, slug, logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
		return extras, nil
	}
	var rest []models.OwnedExtra
	for _, e := range extras {
		games := found[e.IGDBStoreID]
		if e.IGDBStoreID == "" || len(games) != 1 || !slices.Contains(enum.DLCGameTypes, games[0].GameType) {
			rest = append(rest, e)
			continue
		}
		if err := w.importDLC(ctx, e, int32(games[0].IGDBID), games[0].Title); err != nil { //nolint:gosec // IGDB game IDs are positive and fit within int32 (games.id is int32)
			return nil, err
		}
	}
	return rest, nil
}

// searchParent returns the IGDB game a confident search finds by the name of
// a parent game the user does not own at the storefront.
func (w *CheckWorker) searchParent(ctx context.Context, title string) (id int, ok bool, err error) {
	found, err := w.IGDB.SearchGames(ctx, title, parentSearchLimit, nil, enum.IGDBSearchShowAll, igdb.TitlesOnly)
	if err != nil {
		return 0, false, fmt.Errorf("dlc_import_check: search IGDB for parent %q: %w", title, err)
	}
	d := matching.Decide(title, candidates(found))
	if !d.Confident {
		slog.DebugContext(ctx, "dlc_import_check: no confident IGDB game for a parent not in the library",
			"parent_title", title, "best_score", d.BestScore)
		return 0, false, nil
	}
	return int(d.ResolvedID), true, nil
}

// importDLC writes the Owned extra e as its own External game, matched to the
// IGDB DLC igdbID unless the user decided it, and writes it to the library.
// A skipped one stays as it is.
func (w *CheckWorker) importDLC(ctx context.Context, e models.OwnedExtra, igdbID int32, igdbTitle string) error {
	var lw externalgame.LibraryWrite
	var wrote bool
	err := w.DB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		id, skipped, err := externalgame.Seen(ctx, tx, externalgame.Sighting{
			UserID: e.UserID, Storefront: e.Storefront, ExternalID: e.ExternalID, Title: e.Title,
			OwnershipStatus: e.OwnershipStatus, Platforms: e.Platforms,
		})
		if err != nil || skipped {
			return err
		}
		if _, err := externalgame.MatchDLC(ctx, tx, id, igdbID, igdbTitle); err != nil {
			return err
		}
		lw, wrote, err = externalgame.WriteMatched(ctx, tx, e.UserID, id)
		return err
	})
	if err != nil {
		return fmt.Errorf("dlc_import_check: import %s: %w", e.ExternalID, err)
	}
	if wrote {
		slog.DebugContext(ctx, "dlc_import_check: imported DLC",
			logging.KeyExternalID, e.ExternalID, "igdb_id", lw.IGDBID)
		igdbgame.QueueFetch(ctx, w.DB, w.RiverClient, lw.IGDBID)
	}
	return nil
}

// candidates are IGDB games as match candidates.
func candidates(games []igdb.GameMetadata) []matching.Candidate {
	cands := make([]matching.Candidate, len(games))
	for i, g := range games {
		cands[i] = matching.Candidate{ID: int32(g.IgdbID), Title: g.Title} //nolint:gosec // IGDB game IDs are positive and fit within int32 (games.id is int32)
	}
	return cands
}
