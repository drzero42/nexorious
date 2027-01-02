package tasks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/dlcimport"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/externalgame"
	"github.com/drzero42/nexorious/internal/igdbgame"
	"github.com/drzero42/nexorious/internal/jobdiff"
	"github.com/drzero42/nexorious/internal/jobfailure"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/notify"
	igdbsvc "github.com/drzero42/nexorious/internal/services/igdb"
	"github.com/drzero42/nexorious/internal/services/matching"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
	"github.com/drzero42/nexorious/internal/storefront"
	"github.com/drzero42/nexorious/internal/usergame"
)

// ExternalGameEntry is the normalised game representation yielded by any storefront adapter.
// Defined as a type alias so service adapter packages can implement StorefrontAdapter
// without importing this (tasks) package and creating an import cycle.
type ExternalGameEntry = storefrontadapter.ExternalGameEntry

// StorefrontAdapter is the interface every storefront adapter must satisfy.
type StorefrontAdapter = storefrontadapter.Adapter

// ErrCredentials is returned by an adapter when credentials are invalid,
// expired, or cannot be decrypted. DispatchSyncWorker marks the job failed on this error.
var ErrCredentials = storefrontadapter.ErrCredentials

// CredentialsErrorFor is a credentials failure that belongs to one stored
// sign-in; see storefrontadapter.CredentialsErrorFor.
type CredentialsErrorFor = storefrontadapter.CredentialsErrorFor

// ── DispatchSync ──────────────────────────────────────────────────────────────

// DispatchSyncArgs is the River job args type for "dispatch_sync".
type DispatchSyncArgs struct {
	JobID      string `json:"job_id"`
	UserID     string `json:"user_id"`
	Storefront string `json:"storefront"`
}

func (DispatchSyncArgs) Kind() string { return "dispatch_sync" }

func (DispatchSyncArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 3, Priority: 1}
}

// syncDispatchTimeout bounds one run of a sync dispatch. It is generous (a
// large library needs many sequential storefront calls) but finite, so a hung
// dispatch is cancelled, uses an attempt and runs again; after the last
// attempt recovery fails the sync (docs/job-lifecycle.md, "Recovery").
const syncDispatchTimeout = 2 * time.Hour

// Timeout is RunTimeout, or syncDispatchTimeout when that is zero.
func (w *DispatchSyncWorker) Timeout(*river.Job[DispatchSyncArgs]) time.Duration {
	if w.RunTimeout > 0 {
		return w.RunTimeout
	}
	return syncDispatchTimeout
}

// DispatchSyncWorker drives a full sync run for one (user, storefront) pair
// using a unified StorefrontAdapter. It is the dispatch owner of its Job: it
// starts the dispatch, adds the library's games in batches and marks the
// dispatch done through the Job lifecycle module.
type DispatchSyncWorker struct {
	river.WorkerDefaults[DispatchSyncArgs]
	DB      *bun.DB
	LC      *joblifecycle.Module
	Adapter func(ctx context.Context, storefront string, cfg models.UserSyncConfig) (StorefrontAdapter, error)
	// IGDBClient looks up each batch's IGDB store IDs (#2121); nil or
	// unconfigured looks nothing up.
	IGDBClient *igdbsvc.Client
	// RunTimeout overrides syncDispatchTimeout (tests).
	RunTimeout time.Duration
}

// errSyncStopped means the sync's Job is no longer active (cancelled, failed,
// or its storefront data reset): the dispatch stops and exits cleanly.
var errSyncStopped = errors.New("dispatch_sync: the sync is no longer active")

// batchError is a database error while a batch's items were added. The
// dispatch returns it to River, which runs the dispatch again.
type batchError struct{ err error }

func (e *batchError) Error() string { return "dispatch_sync: add batch: " + e.err.Error() }
func (e *batchError) Unwrap() error { return e.err }

// shareLockActiveJob takes a share lock on the sync's Job row while it is
// active, or returns errSyncStopped. Writes that a Cancel or a reset must not
// be overtaken by (the batch's games, the sweeps' rows) take it first, which
// also keeps the module's lock order: the Job row, then everything else.
func shareLockActiveJob(ctx context.Context, tx bun.Tx, jobID string) error {
	var one []int
	if err := tx.NewRaw(
		`SELECT 1 FROM jobs WHERE id = ? AND status IN (?) FOR KEY SHARE`,
		jobID, bun.List(models.ActiveJobStatuses()),
	).Scan(ctx, &one); err != nil {
		return fmt.Errorf("lock job: %w", err)
	}
	if len(one) == 0 {
		return errSyncStopped
	}
	return nil
}

// upsertGame writes one fetched game, in a short transaction that first
// share-locks the active Job: the external game, its platforms, and for a
// skipped game its 'skipped' row. These are progress writes, safe to repeat.
func upsertGame(ctx context.Context, db *bun.DB, e ExternalGameEntry, p DispatchSyncArgs, platforms []string) (egID string, isSkipped bool, err error) {
	err = db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := shareLockActiveJob(ctx, tx, p.JobID); err != nil {
			return err
		}
		var err error
		if egID, isSkipped, err = externalgame.Seen(ctx, tx, externalgame.Sighting{
			UserID: p.UserID, Storefront: p.Storefront, ExternalID: e.ExternalID, Title: e.Title,
			IGDBStoreID:     e.IGDBStoreID,
			OwnershipStatus: e.OwnershipStatus, SourceMetadata: e.SourceMetadata, StoreLink: e.StoreLink,
			Platforms: platforms, PlaytimeHours: e.PlaytimeHours, PlatformPlaytimeHours: e.PlatformPlaytimeHours,
			AchievementsUnlocked: e.AchievementsUnlocked, AchievementsTotal: e.AchievementsTotal,
		}); err != nil {
			return err
		}
		if !isSkipped {
			return nil
		}
		// A dispatch run again sees the same skipped games: one row per Job.
		return jobdiff.RecordSkipped(ctx, tx, p.JobID, p.UserID, egID, e.Title)
	})
	return egID, isSkipped, err
}

// syncItem is a sync item's source_metadata: what the match worker needs
// from the adapter's entry beyond the External game.
type syncItem struct {
	// NotAGame is the adapter's mark that the title's name says it is not a
	// game (storefrontadapter.ExternalGameEntry.NotAGame).
	NotAGame bool `json:"not_a_game,omitempty"`
}

// syncItemMetadata is the source_metadata of the item of entry e; nil when
// there is nothing to carry.
func syncItemMetadata(e ExternalGameEntry) json.RawMessage {
	if !e.NotAGame {
		return nil
	}
	b, _ := json.Marshal(syncItem{NotAGame: true}) //nolint:errcheck // marshaling a struct of a bool cannot fail
	return b
}

// readSyncItem reads a sync item's source_metadata; an item without it, or
// one it cannot read, carries nothing.
func readSyncItem(raw json.RawMessage) syncItem {
	var si syncItem
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &si) //nolint:errcheck // unreadable metadata carries nothing
	}
	return si
}

func (w *DispatchSyncWorker) Work(ctx context.Context, rj *river.Job[DispatchSyncArgs]) error {
	p := rj.Args
	// Refused when the Job has ended, when this River job is not its
	// dispatch owner, or when the dispatch is already done: a dispatch
	// hard-killed after marking done must not fetch the library again. The
	// ctx it returns carries the Job id and its user, so every line below
	// (and the helpers and adapter that receive it) is correlated to both.
	ctx, _, err := w.LC.StartDispatch(ctx, p.JobID, rj.ID)
	if err != nil {
		return exitOrRetry(ctx, err)
	}

	var cfg models.UserSyncConfig
	if err := w.DB.NewSelect().Model(&cfg).
		Where("user_id = ? AND storefront = ?", p.UserID, p.Storefront).
		Scan(ctx); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, sql.ErrNoRows) {
			return w.fail(ctx, rj, jobfailure.SyncConfigMissing, nil)
		}
		return fmt.Errorf("dispatch_sync: load sync config: %w", err)
	}

	// Build adapter (credential loading, decryption, and token refresh happen inside).
	adapter, err := w.Adapter(ctx, p.Storefront, cfg)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, ErrCredentials) {
		// Nothing has written the stored sign-in yet, so the failure belongs
		// to exactly the one loaded above (none, when it is NULL).
		return w.failCredentials(ctx, rj, cfg.CredentialsError, &CredentialsErrorFor{Credentials: cfg.StorefrontCredentials, Err: err})
	}
	if errors.Is(err, storefront.ErrNoHandedOverLibrary) {
		return w.fail(ctx, rj, jobfailure.HandedOverLibraryMissing, nil)
	}
	if err != nil {
		return w.fail(ctx, rj, jobfailure.Raw(err.Error()), nil)
	}

	fetchedIDs := make(map[string]struct{})
	seenPlatforms := make(map[string][]string)

	slog.InfoContext(ctx, "dispatch_sync: starting library fetch", logging.KeySource, p.Storefront)
	totalProcessed := 0
	fetchErr := adapter.GetLibrary(ctx, 10, func(batch []ExternalGameEntry) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		newItems := make([]joblifecycle.NewItem, 0, len(batch))
		var storeIDs []string
		skippedInBatch := 0
		for _, e := range batch {
			fetchedIDs[e.ExternalID] = struct{}{}
			// Every external game must have at least one platform; default to PC
			// (Windows) when the adapter reports none. Platform-slug validity is
			// enforced by the external_game_platforms -> platforms(name) foreign key,
			// so adapters must emit canonical platforms.name slugs.
			platforms := e.Platforms
			if len(platforms) == 0 {
				platforms = []string{"pc-windows"}
			}
			egID, isSkipped, err := upsertGame(ctx, w.DB, e, p, platforms)
			switch {
			case ctx.Err() != nil:
				return ctx.Err()
			case errors.Is(err, errSyncStopped):
				return errSyncStopped
			case err != nil:
				// Best effort, as for every progress write: the next sync
				// writes the game again.
				slog.WarnContext(ctx, "dispatch_sync: write game failed", logging.KeyErr, err, logging.KeyExternalID, e.ExternalID, logging.Cat(logging.CategoryDB))
				continue
			}
			seenPlatforms[egID] = append(seenPlatforms[egID], platforms...)
			if e.IGDBStoreID != "" {
				storeIDs = append(storeIDs, e.IGDBStoreID)
			}
			if isSkipped {
				skippedInBatch++
				continue
			}
			id := egID
			newItems = append(newItems, joblifecycle.NewItem{
				UserID: p.UserID, ItemKey: e.ExternalID, SourceTitle: e.Title, ExternalGameID: &id,
				SourceMetadata: syncItemMetadata(e),
			})
		}
		// Before the items are added, so a game's result is stored before
		// its match runs.
		w.lookUpStoreIDs(ctx, p, storeIDs)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		added, err := w.LC.AddNewItems(ctx, p.JobID, rj.ID, newItems)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case joblifecycle.IsRefusal(err):
			return errSyncStopped
		case err != nil:
			return &batchError{err: err}
		}
		totalProcessed += len(batch)
		slog.DebugContext(ctx, "dispatch_sync: batch complete",
			"batch_size", len(batch),
			"enqueued_for_matching", added,
			"skipped_by_user", skippedInBatch,
			"total_processed_so_far", totalProcessed,
		)
		return nil
	})
	// Checked first, whatever the fetch returned: a fetch can return without
	// an error under a cancelled context with a partial library, and an error
	// it returns then (an authentication error from a cancelled request, for
	// one) is not the storefront's answer. Nothing is recorded.
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if fetchErr != nil {
		var be *batchError
		switch {
		case errors.Is(fetchErr, errSyncStopped):
			slog.InfoContext(ctx, "dispatch_sync: the sync is no longer active; stopping", logging.KeySource, p.Storefront)
			return nil
		case errors.As(fetchErr, &be):
			return be
		case errors.Is(fetchErr, ErrCredentials):
			return w.failCredentials(ctx, rj, cfg.CredentialsError, fetchErr)
		}
		if incomplete := new(*storefrontadapter.IncompleteLibraryError); errors.As(fetchErr, incomplete) {
			slog.WarnContext(ctx, "dispatch_sync: incomplete library", logging.KeySource, p.Storefront, logging.KeyErr, fetchErr, logging.Cat(logging.CategoryExternalAPI))
		} else {
			slog.ErrorContext(ctx, "dispatch_sync: library fetch failed", logging.KeySource, p.Storefront, logging.KeyErr, fetchErr, logging.Cat(logging.CategoryExternalAPI))
		}
		return w.fail(ctx, rj, fetchFailure(p.Storefront, fetchErr), nil)
	}

	// Empty-fetch guard (#1324): a fetch that returns nothing while games are
	// known for this storefront is far more likely a privacy setting, an
	// upstream glitch or a changed response shape than a library that really
	// went to zero. Running the sweep would mark every game removed and
	// announce it through sync.diff, so fail the job instead. There is no
	// adapter bypass on purpose: in those failure modes the adapter believes it
	// saw a real, empty library.
	if len(fetchedIDs) == 0 {
		known, err := w.DB.NewSelect().Model((*models.ExternalGame)(nil)).
			Where("user_id = ? AND storefront = ? AND is_available = true", p.UserID, p.Storefront).
			Count(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("dispatch_sync: count available games: %w", err)
		}
		if known > 0 {
			slog.ErrorContext(ctx, "dispatch_sync: empty library fetch with known games; refusing to mark them removed",
				logging.KeySource, p.Storefront, "known_games", known, logging.Cat(logging.CategoryExternalAPI))
			return w.fail(ctx, rj, jobfailure.EmptyLibrary(known), nil)
		}
	}

	// The Owned extras come after the games: the stored list is what the DLC
	// checks read, and an imported DLC still owned is no game of the fetch, so
	// it counts as fetched for the sweep.
	extraChecks, extrasKnown, refused := w.ownedExtras(ctx, p, adapter, fetchedIDs)
	if ctx.Err() != nil {
		return ctx.Err()
	}

	// An adapter that read what it knows to be part of the library (a
	// hand-over with a list missing) adds and updates, and removes nothing.
	partial, _ := adapter.(storefrontadapter.PartialLibrary)
	if sweeps(p.Storefront) && extrasKnown && (partial == nil || !partial.PartialLibrary()) {
		w.sweep(ctx, p, fetchedIDs, seenPlatforms)
	}

	// The sweeps ran on ctx: if it was cancelled meanwhile they may not
	// have run to the end, so the dispatch must not be marked done.
	if ctx.Err() != nil {
		return ctx.Err()
	}

	// Mark the dispatch done, recording the fetch (last_synced_at,
	// last_fetched_at and the cleared credentials flag) as this sync's own
	// write, with sync.recovered when this fetch ends an outage, and queue
	// the store-link refresh: every game's row exists now, and games are
	// left Unmatched while the rest are still matched. The module then
	// evaluates completion (an empty library completes here).
	return exitOrRetry(ctx, w.LC.MarkDispatched(ctx, p.JobID, rj.ID, joblifecycle.Dispatched{
		Insert: append([]river.JobArgs{StoreLinkRefreshDispatchArgs{UserID: p.UserID, Storefront: p.Storefront}}, extraChecks...),
		Own: func(ctx context.Context, tx bun.Tx) error {
			endedOutage, err := storefront.RecordFetch(ctx, tx, p.UserID, p.Storefront, p.JobID, time.Now().UTC())
			if err != nil {
				return err
			}
			if endedOutage {
				if err := emitSyncRecovered(ctx, tx, p); err != nil {
					return err
				}
			}
			if refused == nil {
				return nil
			}
			return recordRefusedExtras(ctx, tx, p, cfg.CredentialsError, refused)
		},
	}))
}

// lookUpStoreIDs looks up a batch's IGDB store IDs in IGDB's store records,
// many IDs per request, and stores on each game what they name: one IGDB game, no
// game, or several (#2121). Every game of the batch is looked up, decided or
// not. It does nothing for a storefront IGDB keeps no store records of or
// without an IGDB client. A failed lookup is logged and leaves each game's
// stored result as it was; it fails neither the sync nor any item. For a
// storefront whose Store IDs are loose (the PlayStation Store, #2122), a
// game's one game counts only when the store's names for the copy name it
// (externalgame.RecordStoreIDLookup).
func (w *DispatchSyncWorker) lookUpStoreIDs(ctx context.Context, p DispatchSyncArgs, uids []string) {
	source, ok := storefront.IGDBSource(p.Storefront)
	if !ok || len(uids) == 0 || !w.IGDBClient.Configured() {
		return
	}
	found, err := w.IGDBClient.LookupStoreIDs(ctx, source, uids)
	if err != nil {
		if ctx.Err() == nil {
			slog.WarnContext(ctx, "dispatch_sync: store ID lookup failed; keeping the stored results",
				logging.KeySource, p.Storefront, logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
		}
		return
	}
	games := make(map[string][]externalgame.StoreIDGame, len(found))
	for uid, gs := range found {
		for _, g := range gs {
			games[uid] = append(games[uid], externalgame.StoreIDGame{
				IGDBID: int32(g.IGDBID), Title: g.Title, GameType: g.GameType, ReleaseYear: g.ReleaseYear, //nolint:gosec // IGDB game IDs are positive and fit within int32 (games.id is int32)
				ParentID: int32(g.ParentID), ParentTitle: g.ParentTitle, ParentReleaseYear: g.ParentReleaseYear, //nolint:gosec // as above
				VersionParentID: int32(g.VersionParentID), //nolint:gosec // as above
			})
		}
	}
	if err := w.DB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		return externalgame.RecordStoreIDLookup(ctx, tx, p.UserID, p.Storefront, uids, games, storefront.LooseStoreIDs(p.Storefront))
	}); err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "dispatch_sync: storing the store ID lookup failed; keeping the stored results",
			logging.KeySource, p.Storefront, logging.KeyErr, err, logging.Cat(logging.CategoryDB))
	}
}

// ownedExtras reads the storefront's Owned extras, when its adapter lists
// them, and replaces the stored ones with them (internal/dlcimport). A failed
// read keeps the stored ones and is logged only: the games are synced as
// usual. It adds the ids of the Owned extras to fetchedIDs, so the sweep keeps
// an imported DLC that is still owned, and returns a DLC check of each parent
// game to queue with the dispatch. known is false when it could not tell which
// extras are owned; the sweep must not run then. refused is the error of a
// storefront that refused the sign-in only the extras are read with.
func (w *DispatchSyncWorker) ownedExtras(ctx context.Context, p DispatchSyncArgs, adapter StorefrontAdapter, fetchedIDs map[string]struct{}) (checks []river.JobArgs, known bool, refused error) {
	lister, ok := adapter.(storefrontadapter.ExtraLister)
	if !ok {
		return nil, true, nil
	}
	extras, err := lister.GetOwnedExtras(ctx)
	if errors.Is(err, storefrontadapter.ErrExtrasCredentials) {
		refused = err
	}
	category := logging.CategoryExternalAPI
	if refused != nil {
		category = logging.CategoryAuth
	}
	if err == nil {
		err = dlcimport.Store(ctx, w.DB, p.UserID, p.Storefront, extras)
	}
	var ids []string
	if err == nil {
		for _, e := range extras {
			ids = append(ids, e.ExternalID)
		}
	} else {
		if ctx.Err() != nil {
			return nil, false, nil
		}
		slog.WarnContext(ctx, "dispatch_sync: owned extras not read; keeping the stored ones",
			logging.KeySource, p.Storefront, logging.KeyErr, err, logging.Cat(category))
		if ids, err = dlcimport.StoredIDs(ctx, w.DB, p.UserID, p.Storefront); err != nil {
			slog.WarnContext(ctx, "dispatch_sync: stored owned extras not read; skipping the sweep",
				logging.KeySource, p.Storefront, logging.KeyErr, err, logging.Cat(logging.CategoryDB))
			return nil, false, refused
		}
	}
	for _, id := range ids {
		fetchedIDs[id] = struct{}{}
	}
	parents, err := dlcimport.Parents(ctx, w.DB, p.UserID, p.Storefront)
	if err != nil {
		slog.WarnContext(ctx, "dispatch_sync: owned extra parents not read; no DLC checks queued",
			logging.KeySource, p.Storefront, logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return nil, true, refused
	}
	checks = make([]river.JobArgs, len(parents))
	for i, c := range parents {
		checks[i] = c
	}
	return checks, true, refused
}

// recordRefusedExtras flags the store's sign-in as a credentials failure does
// (failCredentials) for a sync whose games were read: only the Owned extras'
// own sign-in was refused, so the sync does not fail.
func recordRefusedExtras(ctx context.Context, tx bun.Tx, p DispatchSyncArgs, priorErr bool, cause error) error {
	tell, err := flagCredentials(ctx, tx, p, priorErr, cause)
	if err != nil || !tell {
		return err
	}
	if err := notify.EmitTx(ctx, tx, authExpiredEvent(p.UserID, p.Storefront, p.JobID)); err != nil {
		return fmt.Errorf("emit %s: %w", notify.TypeSyncAuthExpired, err)
	}
	return nil
}

// sweep runs after a full, uninterrupted fetch: it removes platform rows no
// longer present upstream, and marks the games that left the library
// unavailable with their 'removed' rows, which takes their subscription Copies
// to no longer owned (ADR 0026). Every error is logged and the
// dispatch carries on; a sweep that finds the Job no longer active stops.
func (w *DispatchSyncWorker) sweep(ctx context.Context, p DispatchSyncArgs, fetchedIDs map[string]struct{}, seenPlatforms map[string][]string) {
	for egID, platforms := range seenPlatforms {
		if err := externalgame.PrunePlatforms(ctx, w.DB, egID, platforms); err != nil {
			slog.WarnContext(ctx, "dispatch_sync: delete stale platforms failed", logging.KeyErr, err, logging.KeyExternalGameID, egID, logging.Cat(logging.CategoryDB))
		}
	}

	var available []models.ExternalGame
	if err := w.DB.NewSelect().Model(&available).
		Where("user_id = ? AND storefront = ? AND is_available = true", p.UserID, p.Storefront).
		Scan(ctx); err != nil {
		slog.WarnContext(ctx, "dispatch_sync: query available games failed", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return
	}
	for _, eg := range available {
		if _, found := fetchedIDs[eg.ExternalID]; found {
			continue
		}
		// One transaction per game (#1329): the share lock on the Job row
		// first (the Diff's insert would take one through its foreign key
		// anyway), then the game, and the 'removed' line only when this run
		// changed it, so a second run writes nothing twice. jobdiff decides
		// whether the game is listed as removed (#1443).
		err := w.DB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
			if err := shareLockActiveJob(ctx, tx, p.JobID); err != nil {
				return err
			}
			changed, err := externalgame.MarkUnavailable(ctx, tx, eg.ID)
			if err != nil || !changed {
				return err
			}
			return jobdiff.RecordRemoved(ctx, tx, p.JobID, p.UserID, eg.ID)
		})
		if errors.Is(err, errSyncStopped) {
			return
		}
		if err != nil {
			slog.WarnContext(ctx, "dispatch_sync: mark game removed failed", logging.KeyErr, err, logging.KeyExternalGameID, eg.ID, logging.Cat(logging.CategoryDB))
		}
	}
}

// sweeps reports whether a sync of storefront runs the sweep. Humble
// Bundle's does not while Humble is still moving order history to its new site
// (#1234): its library can be partial, so a game it has not moved yet keeps
// its state, and a game in a purchase it has not moved yet keeps that
// purchase's platforms. #1688 turns it back on.
func sweeps(storefront string) bool {
	return storefront != models.JobSourceHumbleBundle
}

// fail fails the sync for its dispatch owner, with failure. own, when set,
// is the caller's own write in Fail's transaction and returns the kind data.
func (w *DispatchSyncWorker) fail(ctx context.Context, rj *river.Job[DispatchSyncArgs], failure jobfailure.Reason, own func(ctx context.Context, tx bun.Tx) (json.RawMessage, error)) error {
	return exitOrRetry(ctx, w.LC.Fail(ctx, rj.Args.JobID, joblifecycle.Failure{
		Reason: failure, CallerRiverJobID: rj.ID, Own: own,
	}))
}

// fetchFailure is the failure a library fetch fails with, its message the
// error's text: Steam's incomplete-library hint, Humble Bundle's changed site and
// rate limiting, Nintendo's changed API key, and Epic's and Amazon's rate
// limiting and failed name lookups have a code, any other fetch error has none.
// Another storefront's incomplete library is not shown with Steam's text.
func fetchFailure(storefront string, err error) jobfailure.Reason {
	switch {
	case storefront == models.JobSourceSteam && errors.As(err, new(*storefrontadapter.IncompleteLibraryError)):
		return jobfailure.SteamLibraryIncomplete.Of(err.Error())
	case storefront == models.JobSourceHumbleBundle && errors.Is(err, storefrontadapter.ErrSiteChanged):
		return jobfailure.HumbleSiteChanged.Of(err.Error())
	case storefront == models.JobSourceHumbleBundle && errors.Is(err, storefrontadapter.ErrRateLimited):
		return jobfailure.HumbleRateLimited.Of(err.Error())
	case storefront == models.JobSourceNintendoEShop && errors.Is(err, storefrontadapter.ErrSiteChanged):
		return jobfailure.NintendoAPIKeyChanged.Of(err.Error())
	case storefront == models.JobSourceEpicGamesStore && errors.Is(err, storefrontadapter.ErrRateLimited):
		return jobfailure.EpicRateLimited.Of(err.Error())
	case storefront == models.JobSourceEpicGamesStore && errors.Is(err, storefrontadapter.ErrNameLookup):
		return jobfailure.EpicNameLookup.Of(err.Error())
	case storefront == models.JobSourceAmazonGames && errors.Is(err, storefrontadapter.ErrRateLimited):
		return jobfailure.AmazonRateLimited.Of(err.Error())
	case storefront == models.JobSourceAmazonGames && errors.Is(err, storefrontadapter.ErrNameLookup):
		return jobfailure.AmazonNameLookup.Of(err.Error())
	}
	return jobfailure.Raw(err.Error())
}

// failCredentials fails the sync for a credentials failure. The
// credentials flag is set in Fail's transaction, so a refused Fail
// leaves it alone. A failure bound to one stored sign-in (#1347) sets it only
// while that sign-in is still stored; the effect notifies when flagCredentials
// says to.
func (w *DispatchSyncWorker) failCredentials(ctx context.Context, rj *river.Job[DispatchSyncArgs], priorErr bool, cause error) error {
	return w.fail(ctx, rj, jobfailure.StorefrontCredentialsRejected, func(ctx context.Context, tx bun.Tx) (json.RawMessage, error) {
		tell, err := flagCredentials(ctx, tx, rj.Args, priorErr, cause)
		if err != nil {
			return nil, err
		}
		return json.Marshal(syncFailure{Credentials: true, Notify: tell})
	})
}

// flagCredentials sets the store's credentials flag for cause and reports
// whether to tell the user: it did set it, and the store was healthy (priorErr
// false) or flagged for another of its sign-ins (ErrOtherSignIn).
func flagCredentials(ctx context.Context, tx bun.Tx, p DispatchSyncArgs, priorErr bool, cause error) (tell bool, err error) {
	var bound *CredentialsErrorFor
	errors.As(cause, &bound)
	flagged, err := storefront.RecordCredentialsFailure(ctx, tx, p.UserID, p.Storefront, bound)
	if err != nil {
		return false, err
	}
	return flagged && (!priorErr || errors.Is(cause, storefrontadapter.ErrOtherSignIn)), nil
}

// ── IGDBMatchWorker — Stage 2 ─────────────────────────────────────────────────

type IGDBMatchArgs struct {
	JobItemID string `json:"job_item_id"`
}

func (IGDBMatchArgs) Kind() string { return "igdb_match" }

func (IGDBMatchArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 5, Priority: 1}
}

// IGDBMatchWorker matches a sync item's game to IGDB, or hands it straight to
// the write stage when it is already matched or skipped. An undecided game is
// matched to the IGDB game its store ID names when the dispatch's lookup found
// one (#2121), else takes a same-title game's decision (precedent, #1449),
// else is searched by title. It is also what the
// module queues by itself for a sync item (Retry, recovery).
type IGDBMatchWorker struct {
	river.WorkerDefaults[IGDBMatchArgs]
	DB         *bun.DB
	LC         *joblifecycle.Module
	IGDBClient *igdbsvc.Client
	// RiverClient inserts the DLC check of a game it matched, which is not
	// Job work; nil inserts none.
	RiverClient *river.Client[pgx.Tx]
}

// errNoPrecedent rolls back a transition whose precedent was gone by the time
// it ran (the other game's decision changed in between).
var errNoPrecedent = errors.New("igdb_match: no same-title game has a decision any more")

// errNoMatchToTake rolls back settling one same-title game: the game's
// precedent is not a match (it is a skip, or the match is gone), so the game
// stays Unmatched.
var errNoMatchToTake = errors.New("igdb_match: no same-title match to take")

func (w *IGDBMatchWorker) Work(ctx context.Context, rj *river.Job[IGDBMatchArgs]) error {
	ctx, item, done, err := loadOwnedItem(ctx, w.DB, w.LC, rj.Args.JobItemID, rj.ID)
	if done || err != nil {
		return err
	}
	if item.ExternalGameID == nil {
		return failItem(ctx, w.LC, item.ID, rj.ID, jobfailure.Raw("external_game_id not set on job_item"))
	}

	var eg models.ExternalGame
	if err := w.DB.NewSelect().Model(&eg).Where("id = ?", *item.ExternalGameID).Scan(ctx); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, sql.ErrNoRows) {
			return failItem(ctx, w.LC, item.ID, rj.ID, jobfailure.ExternalGameNotFound)
		}
		return fmt.Errorf("igdb_match: load external game: %w", err)
	}

	// Fast path: a skipped or matched game goes straight to the write stage.
	if eg.IsSkipped || eg.ResolvedIGDBID != nil {
		return w.toWrite(ctx, rj, item.ID, nil)
	}

	// Store-ID match: the game's stored lookup result names one IGDB game, so
	// it is matched to that game, before precedent and the search. On a loose
	// storefront (#2122) an extra the adapter marks as not a game is never
	// matched by Store ID: its concept can name the game it comes with, and
	// the sync's own Skip is what decides it.
	if w.IGDBClient.Configured() && eg.StoreIDResult != nil && *eg.StoreIDResult == models.StoreIDOne &&
		(!storefront.LooseStoreIDs(eg.Storefront) || !readSyncItem(item.SourceMetadata).NotAGame) {
		done, err := w.matchByStoreID(ctx, rj, item, &eg)
		if done || err != nil {
			return err
		}
	}

	// Precedent: a same-title game has a decision, so this game takes it and
	// is not searched. Checked without a lock first; the take decides.
	has, err := externalgame.HasPrecedent(ctx, w.DB, eg.ID)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("igdb_match: %w", err)
	}
	if has {
		// NextStage directly, not toWrite: a precedent gone by now is not a
		// refusal but a reason to search instead.
		err := w.LC.NextStage(ctx, item.ID, rj.ID, joblifecycle.Stage{
			Args: UserGameArgs{JobItemID: item.ID},
			Own: func(ctx context.Context, tx bun.Tx) error {
				took, err := externalgame.TakePrecedent(ctx, tx, eg.ID)
				if err != nil {
					return err
				}
				if !took {
					return joblifecycle.Abort(errNoPrecedent)
				}
				return nil
			},
		})
		if err == nil {
			dlcimport.QueueForParent(ctx, w.DB, w.RiverClient, item.UserID, eg.Storefront, eg.ExternalID)
		}
		if !errors.Is(err, errNoPrecedent) {
			return exitOrRetry(ctx, err)
		}
		slog.DebugContext(ctx, "igdb_match: precedent gone before it was taken, searching", logging.KeyJobItemID, item.ID)
	}
	return w.search(ctx, rj, item, &eg)
}

// matchByStoreID matches the game to the IGDB game its stored lookup result
// names and hands the item to the write stage; a Match or Skip that committed
// meanwhile wins, and the write stage writes that. A match it wrote settles
// the same-title games this sync left Unmatched and queues the DLC check, as
// a confident title match does. It reports done=false, with nothing written,
// when the stored result no longer names one game: the caller goes on to
// precedent and the search.
func (w *IGDBMatchWorker) matchByStoreID(ctx context.Context, rj *river.Job[IGDBMatchArgs], item *models.JobItem, eg *models.ExternalGame) (done bool, err error) {
	var matched *int32
	err = w.LC.NextStage(ctx, item.ID, rj.ID, joblifecycle.Stage{
		Args: UserGameArgs{JobItemID: item.ID},
		Own: func(ctx context.Context, tx bun.Tx) (err error) {
			matched, err = externalgame.MatchByStoreID(ctx, tx, eg.ID)
			if errors.Is(err, externalgame.ErrNoStoreIDMatch) {
				return joblifecycle.Abort(err)
			}
			return err
		},
	})
	if errors.Is(err, externalgame.ErrNoStoreIDMatch) {
		return false, nil
	}
	if err != nil {
		return true, exitOrRetry(ctx, err)
	}
	// matched is set only when the write committed.
	if matched != nil {
		w.settle(ctx, item, eg)
		dlcimport.QueueForMatch(ctx, w.DB, w.RiverClient, item.UserID, *matched)
	}
	return true, nil
}

// toWrite hands the item to the write stage, with own as the transition's
// own write.
func (w *IGDBMatchWorker) toWrite(ctx context.Context, rj *river.Job[IGDBMatchArgs], itemID string, own joblifecycle.OwnWrite) error {
	return exitOrRetry(ctx, w.LC.NextStage(ctx, itemID, rj.ID, joblifecycle.Stage{Args: UserGameArgs{JobItemID: itemID}, Own: own}))
}

// search matches a game through IGDB: a confident match goes to the write
// stage, anything else leaves the game Unmatched.
func (w *IGDBMatchWorker) search(ctx context.Context, rj *river.Job[IGDBMatchArgs], item *models.JobItem, eg *models.ExternalGame) error {
	if !w.IGDBClient.Configured() {
		slog.DebugContext(ctx, "igdb_match: no IGDB client configured, leaving the game unmatched", logging.KeyJobItemID, item.ID, "title", eg.Title)
		return w.leaveUnmatched(ctx, rj, item.ID, eg.ID)
	}
	platformIDs, perErr := externalgame.IGDBPlatformIDs(ctx, w.DB, eg.ID)
	if perErr != nil {
		slog.DebugContext(ctx, "igdb_match: platform resolution failed, falling back to unfiltered",
			logging.KeyJobItemID, item.ID, logging.KeyExternalGameID, eg.ID, logging.KeyErr, perErr)
		platformIDs = nil
	}
	candidates, err := w.IGDBClient.SearchGames(ctx, eg.Title, 10, platformIDs, enum.IGDBSearchShowAll, igdbsvc.TitlesOnly)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if lastAttempt(rj.JobRow) {
			slog.WarnContext(ctx, "igdb_match: IGDB failed on final attempt, leaving the game unmatched",
				logging.KeyJobItemID, item.ID, logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
			return w.leaveUnmatched(ctx, rj, item.ID, eg.ID)
		}
		return fmt.Errorf("igdb_match: search failed (will retry): %w", err)
	}

	cands := make([]matching.Candidate, len(candidates))
	for i, c := range candidates {
		cands[i] = matching.Candidate{ID: int32(c.IgdbID), Title: c.Title, Bundle: enum.IsBundleGameType(c.GameType)} //nolint:gosec // IGDB game IDs are positive and fit within int32 (games.id is int32)
	}
	decision := matching.Decide(eg.Title, cands)
	slog.DebugContext(ctx, "igdb_match: search results",
		logging.KeyJobItemID, item.ID,
		"title", eg.Title,
		"candidate_count", len(candidates),
		"best_score", decision.BestScore,
		"second_best_score", decision.SecondBest,
		"best_igdb_id", decision.ResolvedID,
	)

	if decision.Confident {
		best := matching.Candidate{ID: decision.ResolvedID}
		for _, c := range cands {
			if c.ID == best.ID {
				best = c
				break
			}
		}
		// The write stage writes whatever the game has after the own write.
		var wroteMatch bool
		err := w.toWrite(ctx, rj, item.ID, func(ctx context.Context, tx bun.Tx) (err error) {
			wroteMatch, err = externalgame.AutoMatch(ctx, tx, eg.ID, eg.Title, best.ID, best.Title)
			return err
		})
		if err != nil {
			return err
		}
		// wroteMatch is true only when the write committed: the module refuses
		// before the own write runs, and any error after it is returned above.
		if wroteMatch {
			w.settle(ctx, item, eg)
			// The DLC check of every game matched to it: the same-title
			// games just settled are matched to it too.
			dlcimport.QueueForMatch(ctx, w.DB, w.RiverClient, item.UserID, best.ID)
			return nil
		}
		// The game took a same-title game's decision during the search.
		dlcimport.QueueForParent(ctx, w.DB, w.RiverClient, item.UserID, eg.Storefront, eg.ExternalID)
		return nil
	}

	if readSyncItem(item.SourceMetadata).NotAGame {
		skipped, err := w.skipNotAGame(ctx, rj, item, eg)
		if skipped || err != nil {
			return err
		}
	}
	return w.leaveUnmatched(ctx, rj, item.ID, eg.ID)
}

// errNotSkipped rolls back the sync's own Skip of a game it may not skip:
// it has a decision or a precedent by now, or the user unskipped it.
var errNotSkipped = errors.New("igdb_match: the game is not skipped by its name")

// skipNotAGame is the sync's own Skip (#2100) of a game whose name its
// adapter marked as not a game and that IGDB has no match for: the game is
// skipped (externalgame.AutoSkip) and its item ends skipped with its
// 'skipped' Diff row, as a user's Skip of the game alone would. It reports
// false, with nothing written, when the game may not be skipped; the caller
// then leaves it Unmatched.
func (w *IGDBMatchWorker) skipNotAGame(ctx context.Context, rj *river.Job[IGDBMatchArgs], item *models.JobItem, eg *models.ExternalGame) (bool, error) {
	err := w.LC.EndItem(ctx, item.ID, rj.ID, joblifecycle.ItemResult{
		Status: models.JobItemStatusSkipped,
		Own: func(ctx context.Context, tx bun.Tx) (json.RawMessage, error) {
			skipped, err := externalgame.AutoSkip(ctx, tx, eg.ID)
			if err != nil {
				return nil, err
			}
			if !skipped {
				return nil, joblifecycle.Abort(errNotSkipped)
			}
			return nil, jobdiff.RecordSkipped(ctx, tx, item.JobID, item.UserID, eg.ID, eg.Title)
		},
	})
	if errors.Is(err, errNotSkipped) {
		return false, nil
	}
	if err == nil {
		slog.DebugContext(ctx, "igdb_match: skipped a title whose name says it is not a game", logging.KeyJobItemID, item.ID, "title", eg.Title)
	}
	return true, exitOrRetry(ctx, err)
}

// settle gives this game's match to its same-title games that this sync
// left Unmatched, now that a search matched it with confidence (the settle
// rule of ADR 0008): two editions are searched with different platform
// filters, so one can match while the other could not. Inside the module's
// transaction for the Job (InActiveJob), in id order, each such game without a
// decision takes the match by precedent, and is written to the library with
// its diff rows. Its item has ended, so none is completed. A game whose precedent is a
// skip is left alone. A same-title game whose item is still pending takes the
// match in its own worker. Best effort: it runs after the match committed,
// and a failure is logged and leaves the games Unmatched.
func (w *IGDBMatchWorker) settle(ctx context.Context, item *models.JobItem, eg *models.ExternalGame) {
	var n int
	err := w.LC.InActiveJob(ctx, item.JobID, func(ctx context.Context, tx bun.Tx, job *models.Job) error {
		waiting, err := externalgame.UndecidedSameTitleLeftInJob(ctx, tx, job.ID, eg.ID)
		if err != nil {
			return err
		}
		for _, gameID := range waiting {
			// A savepoint per game: one that cannot be written stays
			// Unmatched without taking the others with it.
			err := tx.RunInTx(ctx, nil, func(ctx context.Context, sp bun.Tx) error {
				took, err := externalgame.TakeMatchPrecedent(ctx, sp, gameID)
				if err != nil {
					return err
				}
				if !took {
					return errNoMatchToTake
				}
				lw, wrote, err := externalgame.WriteMatched(ctx, sp, job.UserID, gameID)
				if err != nil || !wrote {
					return err // not written (no platform rows): matched without diff rows
				}
				return jobdiff.RecordLibraryWrite(ctx, sp, job.ID, job.UserID, lw, lw.Result.Created)
			})
			switch {
			case err == nil:
				n++
			case errors.Is(err, errNoMatchToTake):
				// Its oldest decision is a skip, or the match is gone: it
				// stays Unmatched for the user, which is not a failure.
			default:
				// The library write refuses a game it cannot write (validation);
				// anything else is a database failure.
				cat := logging.CategoryDB
				if cannotWrite(err) {
					cat = logging.CategoryValidation
				}
				slog.WarnContext(ctx, "igdb_match: settling a same-title game failed; it stays unmatched",
					logging.KeyExternalGameID, gameID, logging.KeyErr, err, logging.Cat(cat))
			}
		}
		return nil
	})
	switch {
	case err == nil:
		if n > 0 {
			slog.DebugContext(ctx, "igdb_match: settled same-title games", logging.KeyJobItemID, item.ID, "count", n)
		}
	case errors.Is(err, joblifecycle.ErrJobNotActive), errors.Is(err, joblifecycle.ErrGone):
		// The Job ended or was deleted meanwhile: nothing left to settle.
	default:
		slog.WarnContext(ctx, "igdb_match: settling same-title games failed; they stay unmatched",
			logging.KeyJobItemID, item.ID, logging.KeyErr, err, logging.Cat(logging.CategoryDB))
	}
}

// unmatchedResult is the result of a sync item that ended with its game
// Unmatched: the search could not choose a match. The sync's completion
// counts these to tell the user about the games it left Unmatched (#2101).
var unmatchedResult = json.RawMessage(`{"unmatched": true}`)

// leaveUnmatched ends the item, and its game is Unmatched, unless the game
// has a decision by now: a Match committed during the search, or a
// same-title game was decided and this game takes it (precedent). Then it
// goes on to the write stage. The game's row is locked in the transition, so
// a Match in progress is waited for (#1338).
func (w *IGDBMatchWorker) leaveUnmatched(ctx context.Context, rj *river.Job[IGDBMatchArgs], itemID, externalGameID string) error {
	return exitOrRetry(ctx, w.LC.EndItem(ctx, itemID, rj.ID, joblifecycle.ItemResult{
		Status: models.JobItemStatusCompleted,
		Divert: func(ctx context.Context, tx bun.Tx) (river.JobArgs, error) {
			took, err := externalgame.TakePrecedent(ctx, tx, externalGameID)
			if err != nil {
				return nil, err
			}
			if took {
				return UserGameArgs{JobItemID: itemID}, nil
			}
			resolved, err := externalgame.MatchUnderLock(ctx, tx, externalGameID)
			if err != nil {
				return nil, err
			}
			if resolved != nil {
				return UserGameArgs{JobItemID: itemID}, nil
			}
			return nil, nil
		},
		// The search ended without a match: the game is Unmatched, also when
		// an earlier item of it failed.
		Own: func(ctx context.Context, tx bun.Tx) (json.RawMessage, error) {
			return unmatchedResult, externalgame.ClearFailed(ctx, tx, externalGameID)
		},
	}))
}

// ── UserGameWorker — Stage 3 ──────────────────────────────────────────────────

type UserGameArgs struct {
	JobItemID string `json:"job_item_id"`
}

func (UserGameArgs) Kind() string { return "user_game_write" }

func (UserGameArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 5, Priority: 1}
}

// UserGameWorker writes the library state of a sync item's game. The library
// write, its diff rows and the item's completion commit together (#1329).
type UserGameWorker struct {
	river.WorkerDefaults[UserGameArgs]
	DB         *bun.DB
	LC         *joblifecycle.Module
	IGDBClient *igdbsvc.Client
	// RiverClient inserts the immediate metadata fetch, which is not Job work.
	RiverClient *river.Client[pgx.Tx]
}

// writeFailure is the failure the library write fails an item with, its
// message the error's text: a game removed while the sync ran has a code, any
// other write error has none.
func writeFailure(err error) jobfailure.Reason {
	if errors.Is(err, externalgame.ErrNotFound) {
		return jobfailure.ExternalGameRemoved.Of(err.Error())
	}
	return jobfailure.Raw(err.Error())
}

// cannotWrite reports whether err means the game cannot be written, which
// fails the item, as opposed to an error that might go away by trying again.
func cannotWrite(err error) bool {
	return errors.Is(err, externalgame.ErrNotFound) || errors.Is(err, externalgame.ErrUnmatched) ||
		errors.Is(err, externalgame.ErrNoPlatforms) || errors.Is(err, usergame.ErrValidation) ||
		errors.Is(err, usergame.ErrNotFound) || errors.Is(err, usergame.ErrConflict) ||
		errors.Is(err, usergame.ErrUnprocessable)
}

func (w *UserGameWorker) Work(ctx context.Context, rj *river.Job[UserGameArgs]) error {
	ctx, item, done, err := loadOwnedItem(ctx, w.DB, w.LC, rj.Args.JobItemID, rj.ID)
	if done || err != nil {
		return err
	}
	if item.ExternalGameID == nil {
		return failItem(ctx, w.LC, item.ID, rj.ID, jobfailure.Raw("external_game_id not set on job_item"))
	}
	var eg models.ExternalGame
	if err := w.DB.NewSelect().Model(&eg).Where("id = ?", *item.ExternalGameID).Scan(ctx); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, sql.ErrNoRows) {
			return failItem(ctx, w.LC, item.ID, rj.ID, jobfailure.ExternalGameNotFound)
		}
		return fmt.Errorf("user_game_write: load external game: %w", err)
	}
	if eg.IsSkipped {
		return w.endSkipped(ctx, rj, item, &eg)
	}

	// The write runs after the module checked ownership in the same
	// transaction, so a second River job for the item, or this one run again
	// after its commit, is refused before it writes anything. The write
	// re-reads the match and skip flag under the game's row lock, so a
	// Match that committed after eg was loaded wins.
	var lw externalgame.LibraryWrite
	err = w.LC.EndItem(ctx, item.ID, rj.ID, joblifecycle.ItemResult{
		Status: models.JobItemStatusCompleted,
		Own: func(ctx context.Context, tx bun.Tx) (json.RawMessage, error) {
			var err error
			if lw, err = externalgame.WriteToLibrary(ctx, tx, item.UserID, eg.ID); err != nil {
				if errors.Is(err, externalgame.ErrSkipped) || cannotWrite(err) {
					return nil, joblifecycle.Abort(err)
				}
				return nil, err
			}
			return nil, jobdiff.RecordLibraryWrite(ctx, tx, item.JobID, item.UserID, lw, lw.Result.Created)
		},
	})
	switch {
	case err == nil:
	case ctx.Err() != nil:
		return ctx.Err()
	case joblifecycle.IsRefusal(err):
		return exitOrRetry(ctx, err)
	case errors.Is(err, externalgame.ErrSkipped):
		return w.endSkipped(ctx, rj, item, &eg)
	case cannotWrite(err), lastAttempt(rj.JobRow):
		return failItem(ctx, w.LC, item.ID, rj.ID, writeFailure(err))
	default:
		return err
	}

	// Immediate metadata fetch for a game with no description yet: not Job
	// work, inserted after the commit. Checked here so an instance without
	// IGDB does not queue a no-op per game.
	if w.IGDBClient.Configured() {
		igdbgame.QueueFetch(ctx, w.DB, w.RiverClient, lw.IGDBID)
	}
	return nil
}

// endSkipped ends the item of a skipped game as skipped, with its
// 'skipped' diff row as the transition's own write.
func (w *UserGameWorker) endSkipped(ctx context.Context, rj *river.Job[UserGameArgs], item *models.JobItem, eg *models.ExternalGame) error {
	return exitOrRetry(ctx, w.LC.EndItem(ctx, item.ID, rj.ID, joblifecycle.ItemResult{
		Status: models.JobItemStatusSkipped,
		Own: func(ctx context.Context, tx bun.Tx) (json.RawMessage, error) {
			// The dispatch may have written it for this Job: one row per Job.
			return nil, jobdiff.RecordSkipped(ctx, tx, item.JobID, item.UserID, eg.ID, eg.Title)
		},
	}))
}
