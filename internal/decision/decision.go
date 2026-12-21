package decision

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/dlcimport"
	"github.com/drzero42/nexorious/internal/externalgame"
	"github.com/drzero42/nexorious/internal/igdbgame"
	"github.com/drzero42/nexorious/internal/jobdiff"
	"github.com/drzero42/nexorious/internal/joblifecycle"
)

// ErrStillWorking refuses a Match while the given game's own item in a Job
// is pending: the sync is not done with it.
var ErrStillWorking = errors.New("decision: the sync is still working on the game")

// Module makes a user's Decisions on External games.
type Module struct {
	db *bun.DB
	lc *joblifecycle.Module
	rc *river.Client[pgx.Tx]
}

// New returns the module. rc inserts the metadata fetch after a Decision
// wrote a game; nil queues none.
func New(db *bun.DB, lc *joblifecycle.Module, rc *river.Client[pgx.Tx]) *Module {
	return &Module{db: db, lc: lc, rc: rc}
}

// endItems is the lifecycle operation that ends the items a Decision
// returns in one Job: CompleteItems for Match, SkipItems for Skip.
type endItems func(ctx context.Context, jobID string, sel joblifecycle.Selector) (int, error)

// apply is a Decision made under the editions lock: with jobID set, in that
// Job's lifecycle transaction, returning the items to end there with their
// Diff rows written; with jobID "", in a plain transaction.
type apply func(ctx context.Context, tx bun.Tx, set *externalgame.Editions, jobID string) ([]string, error)

// decide finds the active Jobs with an open item of the changed games (with
// onlyThis: of the game's own), lets check refuse before any of them is
// entered (nil checks nothing), enters each one's lifecycle transaction,
// which locks the Job row before the editions, as a sync worker does, and
// applies the Decision there. A Job that ended meanwhile is passed over;
// when no Job took the Decision, it is applied in a plain transaction.
func (m *Module) decide(ctx context.Context, userID, id string, onlyThis bool, check func(jobIDs []string) error, end endItems, fn apply) error {
	findJobs := externalgame.EditionsOpenItemJobs
	if onlyThis {
		findJobs = externalgame.OwnOpenItemJobs
	}
	jobIDs, err := findJobs(ctx, m.db, userID, id)
	if err != nil {
		return err
	}
	if check != nil {
		if err := check(jobIDs); err != nil {
			return err
		}
	}
	applied := false
	for _, jobID := range jobIDs {
		_, err := end(ctx, jobID, func(ctx context.Context, tx bun.Tx, job *models.Job) ([]string, error) {
			set, err := lockEditions(ctx, tx, userID, id)
			if err != nil {
				return nil, err
			}
			return fn(ctx, tx, set, job.ID)
		})
		switch {
		case err == nil:
			applied = true
		case errors.Is(err, joblifecycle.ErrJobNotActive), errors.Is(err, joblifecycle.ErrGone):
			// Ended meanwhile: no items to end in it.
		default:
			return err
		}
	}
	if applied {
		return nil
	}
	return m.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		set, err := lockEditions(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		_, err = fn(ctx, tx, set, "")
		return err
	})
}

// lockEditions locks the user's External game id and its editions. Its
// refusals are marked so a lifecycle transaction rolls back without logging
// a failed transition; errors.Is still finds the sentinel.
func lockEditions(ctx context.Context, tx bun.Tx, userID, id string) (*externalgame.Editions, error) {
	set, err := externalgame.LockEditions(ctx, tx, userID, id)
	if errors.Is(err, externalgame.ErrNotFound) || errors.Is(err, externalgame.ErrEditionsChanged) {
		return nil, joblifecycle.Abort(err)
	}
	return set, err
}

// Match resolves the user's External game id and its editions (with
// req.OnlyThisEdition: the game alone) to req.IGDBID, writes them to the
// library and completes their open items in every active Job, with the Diff
// rows the sync worker would have written. It refuses with ErrStillWorking
// while the game's own item in one of those Jobs is pending. After commit it
// queues the metadata fetch of the new match.
func (m *Module) Match(ctx context.Context, userID, id string, req externalgame.MatchRequest) error {
	check := func(jobIDs []string) error { return m.stillWorking(ctx, id, jobIDs) }
	err := m.decide(ctx, userID, id, req.OnlyThisEdition, check, m.lc.CompleteItems,
		func(ctx context.Context, tx bun.Tx, set *externalgame.Editions, jobID string) ([]string, error) {
			return match(ctx, tx, set, userID, id, req, jobID)
		})
	if err != nil {
		return err
	}
	igdbID := int32(req.IGDBID) //nolint:gosec // IGDB game IDs are positive and fit within int32 (games.id is int32)
	igdbgame.QueueFetch(ctx, m.db, m.rc, igdbID)
	dlcimport.QueueForMatch(ctx, m.db, m.rc, userID, igdbID)
	return nil
}

// stillWorking refuses with ErrStillWorking when the game id's own item is
// pending in one of the Jobs jobIDs. It is a plain read before any Job is
// entered: each Job commits on its own, so a refusal from a later Job would
// leave the Match made in the earlier ones. match checks again under the
// lock, for an item that turned pending since.
func (m *Module) stillWorking(ctx context.Context, id string, jobIDs []string) error {
	for _, jobID := range jobIDs {
		items, err := externalgame.EditionsOpenItems(ctx, m.db, jobID, []string{id})
		if err != nil {
			return err
		}
		for _, it := range items {
			if it.Status == models.JobItemStatusPending {
				return ErrStillWorking
			}
		}
	}
	return nil
}

// match is Match in one transaction: in the Job jobID it returns the open
// items of the changed games there, with their Diff rows written.
func match(ctx context.Context, tx bun.Tx, set *externalgame.Editions, userID, id string, req externalgame.MatchRequest, jobID string) ([]string, error) {
	var items []externalgame.OpenItem
	if jobID != "" {
		var err error
		if items, err = externalgame.EditionsOpenItems(ctx, tx, jobID, set.Changed(req.OnlyThisEdition)); err != nil {
			return nil, err
		}
	}
	for _, it := range items {
		if it.ExternalGameID == id && it.Status == models.JobItemStatusPending {
			return nil, joblifecycle.Abort(ErrStillWorking)
		}
	}

	writes, err := set.Match(ctx, req)
	if errors.Is(err, externalgame.ErrOrphanActionRequired) {
		return nil, joblifecycle.Abort(err)
	}
	if err != nil {
		return nil, err
	}

	// 'added' once per Job when any write created the user game, on the
	// first item written, whichever edition created it.
	created := false
	for _, lw := range writes {
		if lw.Result.Created {
			created = true
		}
	}
	done := make([]string, 0, len(items))
	for _, it := range items {
		done = append(done, it.ID)
		lw, ok := writes[it.ExternalGameID]
		if !ok {
			continue // not written (no platform rows): no Diff row
		}
		if err := jobdiff.RecordLibraryWrite(ctx, tx, jobID, userID, lw, created); err != nil {
			return nil, fmt.Errorf("record the match: %w", err)
		}
		created = false
	}
	return done, nil
}

// Skip skips the user's External game id and its editions (with onlyThis:
// the game alone) and skips their open items in every active Job.
//
// Skip has no refusal for a pending item: the item ends skipped, and the
// lifecycle cancels the River job that owns it.
func (m *Module) Skip(ctx context.Context, userID, id string, onlyThis bool) error {
	return m.decide(ctx, userID, id, onlyThis, nil, m.lc.SkipItems,
		func(ctx context.Context, tx bun.Tx, set *externalgame.Editions, jobID string) ([]string, error) {
			return skip(ctx, tx, set, userID, id, onlyThis, jobID)
		})
}

// skip is Skip in one transaction: in the Job jobID it returns the open
// items of the changed games there. The game's 'skipped' row is written only
// when its own item is among them; its editions get none.
func skip(ctx context.Context, tx bun.Tx, set *externalgame.Editions, userID, id string, onlyThis bool, jobID string) ([]string, error) {
	if err := set.Skip(ctx, onlyThis); err != nil {
		return nil, err
	}
	if jobID == "" {
		return nil, nil
	}
	items, err := externalgame.EditionsOpenItems(ctx, tx, jobID, set.Changed(onlyThis))
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
		if it.ExternalGameID != id {
			continue
		}
		if err := jobdiff.RecordSkipped(ctx, tx, jobID, userID, id, set.Game().Title); err != nil {
			return nil, fmt.Errorf("record the skip: %w", err)
		}
	}
	return ids, nil
}

// Unskip clears the skip on the user's External game id and its editions
// (with onlyThis: the game alone) and, when the set is matched, writes them to
// the library, in one plain transaction. It touches no items and enters no
// Job. After commit it queues the metadata fetch of the match it wrote.
func (m *Module) Unskip(ctx context.Context, userID, id string, onlyThis bool) error {
	var wrote *int32
	err := m.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		set, err := lockEditions(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		wrote, err = set.Unskip(ctx, onlyThis)
		return err
	})
	if err != nil {
		return err
	}
	if wrote != nil {
		igdbgame.QueueFetch(ctx, m.db, m.rc, *wrote)
		dlcimport.QueueForMatch(ctx, m.db, m.rc, userID, *wrote)
	}
	return nil
}
