package igdbgame

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/igdb"
)

// IGDB is the part of the IGDB client this package calls; *igdb.Client is
// the one implementation outside tests. A nil *igdb.Client is a valid IGDB
// that is not configured, but a nil IGDB is not: calling it panics.
type IGDB interface {
	Configured() bool
	FetchFullMetadata(ctx context.Context, igdbID int) (*igdb.GameMetadata, error)
	DownloadCoverArt(ctx context.Context, imageID, storagePath string) (string, error)
}

// Fetched is a game's metadata fetched from IGDB, and whether Fetch saved its
// cover to local storage. Insert and Write take it.
type Fetched struct {
	Metadata   *igdb.GameMetadata
	CoverSaved bool
}

// Fetch fetches the metadata of id from IGDB and saves its cover, unless the
// row's cover is already the local path of the current cover. A failed
// download is logged, not returned: the row then keeps the remote URL. Fetch
// does not write the row; the caller writes it with Insert or Write, on its
// own transaction if it has one. The caller checks IGDB is configured.
//
// Every error Fetch returns is IGDB's, unwrapped: callers match it against
// the igdb sentinels and show its text as the failure.
func Fetch(ctx context.Context, db bun.IDB, client IGDB, storagePath string, id int32) (Fetched, error) {
	// The stored cover only saves a download: when it cannot be read, the
	// cover is downloaded again, so every error Fetch returns is IGDB's.
	var stored sql.NullString
	err := db.NewRaw(`SELECT cover_art_url FROM games WHERE id = ?`, id).Scan(ctx, &stored)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.WarnContext(ctx, "igdbgame: load stored cover failed", "game_id", id, logging.KeyErr, err, logging.Cat(logging.CategoryDB))
	}

	md, err := client.FetchFullMetadata(ctx, int(id))
	if err != nil {
		return Fetched{}, err
	}
	f := Fetched{Metadata: md}
	if md.CoverImageID == "" || stored.String == igdb.CoverArtPath(md.CoverImageID) {
		return f, nil
	}
	if _, err := client.DownloadCoverArt(ctx, md.CoverImageID, storagePath); err != nil {
		slog.WarnContext(ctx, "igdbgame: cover art download failed",
			"game_id", id, "image_id", md.CoverImageID, logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
		return f, nil
	}
	f.CoverSaved = true
	return f, nil
}

// EnsureWithMetadata makes the row of id complete, for an Import that is
// working its item. A missing row or a stub (IsStub) is fetched from IGDB
// and written; a row with metadata is left alone. When IGDB is not configured
// or fails, a missing row becomes a stub titled title. When the failure may
// pass, the immediate fetch is queued on rc so the stub does not wait for the
// periodic refresh; a game IGDB does not know, or no IGDB at all, queues
// nothing, as the fetch could only fail or do nothing.
func EnsureWithMetadata(ctx context.Context, db *bun.DB, client IGDB, storagePath string, rc *river.Client[pgx.Tx], id int32, title string) error {
	var row models.Game
	err := db.NewSelect().Model(&row).Column("id", "description").Where("id = ?", id).Scan(ctx)
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("load game row %d: %w", id, err)
	}
	if exists && !IsStub(&row) {
		return nil
	}

	queue := false
	if client.Configured() {
		f, err := Fetch(ctx, db, client, storagePath, id)
		if err == nil {
			return writeFetched(ctx, db, id, exists, f)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		slog.WarnContext(ctx, "igdbgame: IGDB fetch failed, keeping a stub",
			"game_id", id, logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
		queue = !errors.Is(err, igdb.ErrGameNotFound)
	}
	if !exists {
		if err := EnsureStub(ctx, db, id, title); err != nil {
			return err
		}
	}
	if queue {
		QueueFetch(ctx, db, rc, id)
	}
	return nil
}

// writeFetched fills in the stub of id with f, or inserts the row when there
// was none or it went away since it was read.
func writeFetched(ctx context.Context, db bun.IDB, id int32, exists bool, f Fetched) error {
	if exists {
		written, err := Write(ctx, db, id, f)
		if err != nil || written {
			return err
		}
	}
	_, err := Insert(ctx, db, f)
	return err
}

// QueueFetch queues the immediate fetch of id when its row has no metadata yet
// (IsStub). It does not check whether IGDB is configured: the FetchWorker does
// nothing then. Call it after commit; every failure is logged only, as the
// periodic refresh is the safety net.
func QueueFetch(ctx context.Context, db bun.IDB, rc *river.Client[pgx.Tx], id int32) {
	var descriptionIsNull bool
	if err := db.NewRaw(
		`SELECT description IS NULL FROM games WHERE id = ?`, id,
	).Scan(ctx, &descriptionIsNull); err != nil {
		slog.WarnContext(ctx, "igdbgame: check game description for immediate metadata fetch",
			logging.KeyErr, err, "game_id", id, logging.Cat(logging.CategoryDB))
		return
	}
	if !descriptionIsNull {
		return // already has metadata
	}
	if rc == nil {
		slog.WarnContext(ctx, "igdbgame: river client unavailable, skipping immediate metadata fetch", "game_id", id, logging.Cat(logging.CategoryConfig))
		return
	}
	if _, err := rc.Insert(ctx, FetchArgs{GameID: id}, nil); err != nil {
		slog.WarnContext(ctx, "igdbgame: enqueue immediate metadata fetch failed", logging.KeyErr, err, "game_id", id, logging.Cat(logging.CategoryDB))
	}
}

// FetchArgs is the River job args type for "metadata_fetch": the immediate,
// fire-and-forget fetch of one game that has no metadata yet.
type FetchArgs struct {
	GameID int32 `json:"game_id"`
}

func (FetchArgs) Kind() string { return "metadata_fetch" }

// InsertOpts sets priority 2 (between sync workers at 1 and the bulk metadata
// refresh at 3) and 3 attempts. The fetch runs promptly after the triggering
// sync without delaying in-flight sync jobs, and transient IGDB failures are
// retried with backoff before giving up.
func (FetchArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 3, Priority: 2}
}

// FetchWorker runs the immediate fetch of one game, with no Job tracking it.
// Fire-and-forget: success logs at debug, exhausted retries log at error, and
// the periodic refresh remains the safety net for anything it misses.
type FetchWorker struct {
	river.WorkerDefaults[FetchArgs]
	DB          *bun.DB
	IGDBClient  IGDB
	StoragePath string
}

func (w *FetchWorker) Work(ctx context.Context, job *river.Job[FetchArgs]) error {
	gameID := job.Args.GameID

	// Nothing to do when IGDB is not configured; nil so River does not retry.
	if !w.IGDBClient.Configured() {
		slog.DebugContext(ctx, "metadata_fetch: IGDB not configured, skipping", "game_id", gameID)
		return nil
	}

	err := w.fetchAndWrite(ctx, gameID)
	if err == nil {
		slog.DebugContext(ctx, "metadata_fetch: completed", "game_id", gameID)
		return nil
	}
	// Exhausted retries: log at error and stop; the periodic refresh will
	// still pick the game up.
	if job.Attempt >= job.MaxAttempts {
		slog.ErrorContext(ctx, "metadata_fetch: exhausted retries", "game_id", gameID, logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
		return nil
	}
	return fmt.Errorf("metadata_fetch game %d: %w", gameID, err)
}

func (w *FetchWorker) fetchAndWrite(ctx context.Context, gameID int32) error {
	f, err := Fetch(ctx, w.DB, w.IGDBClient, w.StoragePath, gameID)
	if err != nil {
		return err
	}
	_, err = Write(ctx, w.DB, gameID, f)
	return err
}
