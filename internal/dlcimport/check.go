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
)

// IGDB is what the check asks IGDB; *igdb.Client is one.
type IGDB interface {
	Configured() bool
	SearchGames(ctx context.Context, query string, limit int, platformIDs []int, show enum.IGDBSearchShow) ([]igdb.GameMetadata, error)
	ListDLC(ctx context.Context, parentID int, types []int16) ([]igdb.GameMetadata, error)
	OriginalOf(ctx context.Context, id int) (int, error)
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

// CheckWorker imports a parent game's Owned extras that IGDB has as its DLC,
// or as DLC of the game it is a Version of.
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
	parentID, parentTitles, ok, err := w.parent(ctx, a, extras[0].ParentTitle)
	if err != nil || !ok {
		return err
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

// parent returns the parent game's IGDB id and the titles it goes by, and
// whether the extras can be checked now.
func (w *CheckWorker) parent(ctx context.Context, a CheckArgs, title string) (id int, titles []string, ok bool, err error) {
	var eg models.ExternalGame
	err = w.DB.NewSelect().Model(&eg).
		Where("user_id = ? AND storefront = ? AND external_id = ?", a.UserID, a.Storefront, a.ParentExternalID).
		Scan(ctx)
	switch {
	case err == nil && eg.IsAvailable:
		// The user owns the game here: its extras wait for its match, and a
		// skipped game's extras are not wanted either.
		if eg.IsSkipped || eg.ResolvedIGDBID == nil {
			return 0, nil, false, nil
		}
		return int(*eg.ResolvedIGDBID), []string{title, eg.Title}, true, nil
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return 0, nil, false, fmt.Errorf("dlc_import_check: read parent game: %w", err)
	}
	found, err := w.IGDB.SearchGames(ctx, title, parentSearchLimit, nil, enum.IGDBSearchShowAll)
	if err != nil {
		return 0, nil, false, fmt.Errorf("dlc_import_check: search IGDB for parent %q: %w", title, err)
	}
	d := matching.Decide(title, candidates(found))
	if !d.Confident {
		slog.DebugContext(ctx, "dlc_import_check: no confident IGDB game for a parent not in the library",
			"parent_title", title, "best_score", d.BestScore)
		return 0, nil, false, nil
	}
	return int(d.ResolvedID), []string{title}, true, nil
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
