package epicgamesstore

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// clientInterface is the subset of *Client that Adapter depends on.
// Tests inject a fake without invoking the real legendary subprocess.
type clientInterface interface {
	Configured() bool
	newSession() (librarySession, error)
}

// librarySession is one sync's private legendary config directory.
type librarySession interface {
	RestoreSnapshot(snapshot map[string]string) error
	GetLibrary(ctx context.Context) ([]ExternalGameEntry, []storefrontadapter.OwnedExtra, error)
	FetchUnlocked(ctx context.Context, namespace, appName string) (*int, error)
	NamespaceOffers(ctx context.Context, namespace string) ([]catalogOffer, error)
	CaptureSnapshot() (map[string]string, error)
	Close() error
}

// newSession satisfies clientInterface for the real client.
func (c *Client) newSession() (librarySession, error) {
	s, err := c.openSession()
	if err != nil {
		return nil, err
	}
	return s, nil
}

// epicSource is the storefront name the adapter's log lines carry.
const epicSource = "epic-games-store"

// Adapter implements storefrontadapter.Adapter for the Epic Games Store via
// the Legendary CLI. Each GetLibrary runs in its own session directory: it
// restores the stored sign-in and metadata cache there, lists the library,
// captures the session (persisting the sign-in through onSignIn and the cache
// files that changed through the cache's Save), fetches the player's
// achievements and captures it again, and removes the directory.
//
// A stored sign-in with no refresh token (signInProblem) is a credentials
// failure before legendary runs, and a captured one with no refresh token is
// never persisted: legendary deletes user.json when Epic refuses the sign-in,
// and saving that capture would lose the sign-in for good. Each logs one warn
// line with the reason, so an operator can tell either from a sign-in Epic
// refused; neither line carries any of the sign-in.
//
// GetOwnedExtras returns the Owned extras of the last GetLibrary, from the
// same `legendary list` output, and only when that GetLibrary succeeded.
type Adapter struct {
	client   clientInterface
	userID   string
	signIn   map[string]string
	onSignIn func(map[string]string) error
	cache    MetadataCache
	// saved hashes the cache files the session was restored with, then those
	// last saved, so a capture stores only what changed.
	saved cacheHashes
	// shuffle orders the achievements runs; rand.Shuffle, or a fake in tests.
	shuffle func(n int, swap func(i, j int))
	// extras are the Owned extras of the last GetLibrary, set only when it
	// succeeded; extrasListed says it did.
	extras       []storefrontadapter.OwnedExtra
	extrasListed bool
}

// The Epic adapter lists the library's Owned extras.
var (
	_ storefrontadapter.Adapter     = (*Adapter)(nil)
	_ storefrontadapter.ExtraLister = (*Adapter)(nil)
)

// NewAdapter returns the Epic Games Store adapter.
// signIn is the decrypted stored sign-in (SplitSnapshot's signIn) and cache
// the user's stored metadata cache. onSignIn is called with the captured
// sign-in after each capture, on success and failure alike, but only when it
// still has a refresh token; the factory wires the DB write here. onSignIn
// may be nil.
func NewAdapter(
	client clientInterface,
	userID string,
	cache MetadataCache,
	signIn map[string]string,
	onSignIn func(map[string]string) error,
) *Adapter {
	return &Adapter{
		client:   client,
		userID:   userID,
		signIn:   signIn,
		onSignIn: onSignIn,
		cache:    cache,
		shuffle:  rand.Shuffle,
	}
}

// GetLibrary implements storefrontadapter.Adapter.
func (a *Adapter) GetLibrary(ctx context.Context, batchSize int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	a.extras, a.extrasListed = nil, false
	extras, err := a.fetchLibrary(ctx, batchSize, onBatch)
	if err != nil {
		return err
	}
	a.extras, a.extrasListed = extras, true
	return nil
}

// errExtrasNotListed is GetOwnedExtras' error when no GetLibrary succeeded.
var errExtrasNotListed = errors.New("epic: owned extras not listed: the library fetch did not complete")

// GetOwnedExtras implements storefrontadapter.ExtraLister. It runs no
// legendary: the extras are the ones the last GetLibrary listed.
func (a *Adapter) GetOwnedExtras(context.Context) ([]storefrontadapter.OwnedExtra, error) {
	if !a.extrasListed {
		return nil, errExtrasNotListed
	}
	return a.extras, nil
}

// fetchLibrary does GetLibrary's work and returns the library's Owned extras.
func (a *Adapter) fetchLibrary(ctx context.Context, batchSize int, onBatch func([]storefrontadapter.ExternalGameEntry) error) ([]storefrontadapter.OwnedExtra, error) {
	if !a.client.Configured() {
		return nil, fmt.Errorf("epic: legendary not configured (LEGENDARY_WORK_DIR unset)")
	}
	ctx = logging.WithUserID(ctx, a.userID)
	// Legendary cannot sign in without a refresh token; it would crash with
	// a traceback that reads as an outage. A store in this state fails here
	// on every sync until the user reconnects, already flagged as a
	// credentials error, so the line is a warn.
	if reason := signInProblem(a.signIn); reason != "" {
		slog.WarnContext(ctx, "epic: stored sign-in unusable; legendary not run",
			"reason", reason, logging.KeySource, epicSource,
			logging.Cat(logging.CategoryAuth))
		return nil, fmt.Errorf("%w: epic stored sign-in has no refresh token", storefrontadapter.ErrCredentials)
	}

	sess, err := a.client.newSession()
	if err != nil {
		return nil, err
	}
	defer closeSession(ctx, sess)

	if err := sess.RestoreSnapshot(sessionFiles(a.signIn, a.cache.Files)); err != nil {
		return nil, fmt.Errorf("epic: restore snapshot: %w", err)
	}
	a.saved = hashCache(a.cache.Files)
	a.cache.Files = nil // restored; only the hashes are needed from here

	entries, extras, fetchErr := sess.GetLibrary(ctx)

	// Capture and store the updated snapshot regardless of the fetch error,
	// unless the session still holds placeholder metadata (GetLibrary logged
	// why), which must never be stored.
	if !errors.Is(fetchErr, errSnapshotTainted) {
		a.persistCapture(ctx, sess)
	}
	if errors.Is(fetchErr, ErrAuthFailed) {
		return nil, fmt.Errorf("%w: epic legendary auth failure", storefrontadapter.ErrCredentials)
	}
	if fetchErr != nil {
		return nil, fetchErr
	}

	// Per docs/sync.md § Epic, the adapter hands the library to onBatch in
	// batches of ≤10.
	chunkSize := batchSize
	if chunkSize <= 0 || chunkSize > 10 {
		chunkSize = 10
	}
	emit := func(games []ExternalGameEntry, unlocked *int) error {
		for chunk := range slices.Chunk(games, chunkSize) {
			mapped := make([]storefrontadapter.ExternalGameEntry, 0, len(chunk))
			for _, e := range chunk {
				mapped = append(mapped, mapEntry(e, unlocked))
			}
			if err := onBatch(mapped); err != nil {
				return err
			}
		}
		return nil
	}

	if err := a.lookUpStoreIDs(ctx, sess, entries); err != nil {
		return nil, err
	}

	now, runs := planAchievementRuns(entries)
	if err := emit(now, nil); err != nil {
		return nil, err
	}
	tainted, err := a.fetchAchievements(ctx, sess, runs, emit)
	if err != nil {
		return nil, err
	}
	// The runs may have refreshed the sign-in.
	if len(runs) > 0 && !tainted {
		a.persistCapture(ctx, sess)
	}
	return extras, nil
}

// mapEntry maps an Epic game to the storefront format, with unlocked
// achievements against its own total, or no counts when unlocked is nil. A
// game whose name says it is not one is marked NotAGame: Epic tags some
// extras, such as soundtracks, only as games.
func mapEntry(e ExternalGameEntry, unlocked *int) storefrontadapter.ExternalGameEntry {
	var sourceMeta map[string]string
	if e.Namespace != "" {
		sourceMeta = map[string]string{"namespace": e.Namespace}
	}
	out := storefrontadapter.ExternalGameEntry{
		ExternalID:      e.ExternalID,
		IGDBStoreID:     e.IGDBStoreID,
		Title:           e.Title,
		PlaytimeHours:   0,
		Platforms:       []string{"pc-windows"},
		OwnershipStatus: e.OwnershipStatus,
		SourceMetadata:  sourceMeta,
		NotAGame:        storefrontadapter.NotAGameByName(e.Title),
	}
	if unlocked != nil && e.AchievementsTotal != nil {
		u := *unlocked
		out.AchievementsUnlocked = &u
		out.AchievementsTotal = e.AchievementsTotal
	}
	return out
}

// achievementRun is one `legendary achievements` run: the player's unlocked
// count in namespace, asked through appName, applies to every game in games.
type achievementRun struct {
	namespace string
	appName   string
	games     []ExternalGameEntry
}

// planAchievementRuns splits the library into the games that need no run,
// and one run per namespace with a game whose total is above 0, holding those
// games. A run is given a game with achievement definitions, since legendary
// asks Epic only then; a namespace with none needs no run.
func planAchievementRuns(entries []ExternalGameEntry) (now []ExternalGameEntry, runs []*achievementRun) {
	byNamespace := map[string]*achievementRun{}
	for _, e := range entries {
		if e.AchievementsTotal == nil || e.Namespace == "" {
			now = append(now, e)
			continue
		}
		r := byNamespace[e.Namespace]
		if r == nil {
			r = &achievementRun{namespace: e.Namespace}
			byNamespace[e.Namespace] = r
			runs = append(runs, r)
		}
		r.games = append(r.games, e)
		if r.appName == "" && e.achievementDefs {
			r.appName = e.ExternalID
		}
	}
	kept := runs[:0]
	for _, r := range runs {
		if r.appName == "" {
			now = append(now, r.games...)
			continue
		}
		kept = append(kept, r)
	}
	return now, kept
}

// maxFailedRunsInARow is how many achievements runs, or catalog offers
// lookups, in a row may fail before they end: Epic or legendary is then
// failing every one.
const maxFailedRunsInARow = 3

// dispatchMargin is how long before the sync's deadline the achievements runs
// and the catalog offers lookups end, leaving the sync time to write the
// games still to come and finish.
const dispatchMargin = 15 * time.Minute

// fetchAchievements runs the achievements runs in a shuffled order, emitting
// each run's games when it finishes. The runs end early, and every game not
// yet emitted is emitted without counts, on a rate limit that outlasts its
// retries, after maxFailedRunsInARow failed runs in a row, when the sync's
// deadline is within dispatchMargin, or when a placeholder could not be
// removed (tainted: the capture must not be stored). A sign-in Epic refuses
// ends them at once with a credentials failure, and no more games are
// emitted, even when a placeholder could not be removed too. A failed run's
// games are emitted without counts, so they keep those last stored.
func (a *Adapter) fetchAchievements(ctx context.Context, sess librarySession, runs []*achievementRun,
	emit func([]ExternalGameEntry, *int) error,
) (tainted bool, err error) {
	if len(runs) == 0 {
		return false, nil
	}
	a.shuffle(len(runs), func(i, j int) { runs[i], runs[j] = runs[j], runs[i] })
	deadline, hasDeadline := ctx.Deadline()
	answered, failed, failedInARow := 0, 0, 0
	stopped := ""
	i := 0
	for ; i < len(runs); i++ {
		if hasDeadline && time.Until(deadline) < dispatchMargin {
			stopped = "sync deadline near"
			break
		}
		r := runs[i]
		unlocked, err := sess.FetchUnlocked(ctx, r.namespace, r.appName)
		switch {
		case err == nil:
			answered++
			failedInARow = 0
		case errors.Is(err, ErrAuthFailed):
			return false, fmt.Errorf("%w: epic legendary auth failure", storefrontadapter.ErrCredentials)
		case ctx.Err() != nil:
			return false, ctx.Err()
		case errors.Is(err, errSnapshotTainted):
			// FetchUnlocked logged it; a local file failure is not an
			// external API failure, so no "run failed" line too.
			failed++
			failedInARow++
		default:
			failed++
			failedInARow++
			slog.WarnContext(ctx, "epic: achievements run failed; its games keep their counts",
				logging.KeySource, epicSource, "namespace", r.namespace, logging.KeyErr, err,
				logging.Cat(logging.CategoryExternalAPI))
		}
		if err := emit(r.games, unlocked); err != nil {
			return false, err
		}
		switch {
		case errors.Is(err, errSnapshotTainted):
			tainted, stopped = true, "placeholder metadata not removed"
		case errors.Is(err, storefrontadapter.ErrRateLimited):
			stopped = "rate-limited"
		case failedInARow >= maxFailedRunsInARow:
			stopped = "failed runs in a row"
		}
		if stopped != "" {
			i++
			break
		}
	}
	for _, r := range runs[i:] {
		if err := emit(r.games, nil); err != nil {
			return tainted, err
		}
	}
	attrs := []any{logging.KeySource, epicSource, "runs", len(runs), "answered", answered,
		"failed", failed, "not_run", len(runs) - i}
	if stopped != "" {
		attrs = append(attrs, "reason", stopped)
		// A placeholder not removed is a local file failure, not Epic's.
		if !tainted {
			attrs = append(attrs, logging.Cat(logging.CategoryExternalAPI))
		}
		slog.WarnContext(ctx, "epic: achievements runs ended early; the rest keep their counts", attrs...)
	} else {
		slog.InfoContext(ctx, "epic: achievements fetched", attrs...)
	}
	return tainted, nil
}

// persistCapture captures the session and stores the metadata cache files
// that changed, then the sign-in, but the sign-in only while it still holds a
// refresh token: legendary deletes user.json when Epic refuses the sign-in,
// so the stored sign-in stays. This reads the capture, not the
// classification, so a reworded refusal line cannot make us save a capture
// that lost it. The cache write does not depend on the sign-in: it is public
// catalog data.
func (a *Adapter) persistCapture(ctx context.Context, sess librarySession) {
	captured, err := sess.CaptureSnapshot()
	if err != nil {
		slog.WarnContext(ctx, "epic: capture snapshot failed; stored sign-in kept",
			logging.KeySource, epicSource, logging.KeyErr, err,
			logging.Cat(logging.CategoryExternalAPI))
		return
	}
	signIn, cache, _ := SplitSnapshot(captured)
	if changes := a.saved.diff(cache); !changes.Empty() && a.cache.Save != nil {
		if err := a.cache.Save(changes); err != nil {
			// Best effort: the cache is public data legendary fetches again,
			// and the next capture retries every change since the last save.
			slog.WarnContext(ctx, "epic: persist metadata cache failed",
				logging.KeySource, epicSource, logging.KeyErr, err,
				logging.Cat(logging.CategoryDB))
		} else {
			a.saved = hashCache(cache)
		}
	}
	if reason := signInProblem(signIn); reason != "" {
		slog.WarnContext(ctx, "epic: captured sign-in not persisted; stored sign-in kept",
			"reason", reason, logging.KeySource, epicSource,
			logging.Cat(logging.CategoryAuth))
		return
	}
	if a.onSignIn == nil {
		return
	}
	if err := a.onSignIn(signIn); err != nil {
		slog.ErrorContext(ctx, "epic: persist updated sign-in failed",
			logging.KeySource, epicSource, logging.KeyErr, err,
			logging.Cat(logging.CategoryDB))
	}
}
