package epicgamesstore

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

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
	GetLibrary(ctx context.Context, onBatch func([]ExternalGameEntry) error) error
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
// restores the stored snapshot there, fetches, captures the updated snapshot
// (delegating persistence to onSnapshot), and removes the directory.
//
// A stored snapshot with no refresh token (signInProblem) is a credentials
// failure before legendary runs, and a captured one with no refresh token is
// never persisted: legendary deletes user.json when Epic refuses the sign-in,
// and saving that capture would lose the sign-in for good. Each logs one warn
// line with the reason, so an operator can tell either from a sign-in Epic
// refused; neither line carries any of the snapshot.
type Adapter struct {
	client     clientInterface
	userID     string
	snapshot   map[string]string
	onSnapshot func(map[string]string) error
}

// NewAdapter returns a storefrontadapter.Adapter for Epic Games Store.
// snapshot is the decrypted legendary state loaded from user_sync_configs.
// onSnapshot is called with the updated snapshot after CaptureSnapshot, on
// success and failure alike, but only when it still has a refresh token; the
// factory wires the DB write here. onSnapshot may be nil.
func NewAdapter(
	client clientInterface,
	userID string,
	snapshot map[string]string,
	onSnapshot func(map[string]string) error,
) storefrontadapter.Adapter {
	return &Adapter{
		client:     client,
		userID:     userID,
		snapshot:   snapshot,
		onSnapshot: onSnapshot,
	}
}

// GetLibrary implements storefrontadapter.Adapter.
func (a *Adapter) GetLibrary(ctx context.Context, batchSize int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	if !a.client.Configured() {
		return fmt.Errorf("epic: legendary not configured (LEGENDARY_WORK_DIR unset)")
	}
	ctx = logging.WithUserID(ctx, a.userID)
	// Legendary cannot sign in without a refresh token; it would crash with
	// a traceback that reads as an outage. A store in this state fails here
	// on every sync until the user reconnects, already flagged as a
	// credentials error, so the line is a warn.
	if reason := signInProblem(a.snapshot); reason != "" {
		slog.WarnContext(ctx, "epic: stored sign-in unusable; legendary not run",
			"reason", reason, logging.KeySource, epicSource,
			logging.Cat(logging.CategoryAuth))
		return fmt.Errorf("%w: epic stored sign-in has no refresh token", storefrontadapter.ErrCredentials)
	}

	sess, err := a.client.newSession()
	if err != nil {
		return err
	}
	defer closeSession(ctx, sess)

	if err := sess.RestoreSnapshot(a.snapshot); err != nil {
		return fmt.Errorf("epic: restore snapshot: %w", err)
	}

	// Per docs/sync.md § Epic, the adapter chunks the library the session
	// returns into batches of ≤10 before invoking the outer onBatch.
	chunkSize := batchSize
	if chunkSize <= 0 || chunkSize > 10 {
		chunkSize = 10
	}

	fetchErr := sess.GetLibrary(ctx, func(batch []ExternalGameEntry) error {
		for start := 0; start < len(batch); start += chunkSize {
			end := min(start+chunkSize, len(batch))
			mapped := make([]storefrontadapter.ExternalGameEntry, 0, end-start)
			for _, e := range batch[start:end] {
				var sourceMeta map[string]string
				if e.Namespace != "" {
					sourceMeta = map[string]string{"namespace": e.Namespace}
				}
				mapped = append(mapped, storefrontadapter.ExternalGameEntry{
					ExternalID:      e.ExternalID,
					Title:           e.Title,
					PlaytimeHours:   0,
					Platforms:       []string{"pc-windows"},
					OwnershipStatus: e.OwnershipStatus,
					SourceMetadata:  sourceMeta,
				})
			}
			if err := onBatch(mapped); err != nil {
				return err
			}
		}
		return nil
	})

	// Capture and store the updated snapshot regardless of the fetch error,
	// unless the session still holds placeholder metadata (GetLibrary logged
	// why), which must never be stored.
	if !errors.Is(fetchErr, errSnapshotTainted) {
		a.persistCapture(ctx, sess)
	}

	if errors.Is(fetchErr, ErrAuthFailed) {
		return fmt.Errorf("%w: epic legendary auth failure", storefrontadapter.ErrCredentials)
	}
	return fetchErr
}

// persistCapture captures the session's snapshot and stores it, but only
// while it still holds a refresh token: legendary deletes user.json when Epic
// refuses the sign-in, so the stored sign-in stays. This reads the snapshot,
// not the classification, so a reworded refusal line cannot make us save a
// capture that lost it.
func (a *Adapter) persistCapture(ctx context.Context, sess librarySession) {
	newSnapshot, err := sess.CaptureSnapshot()
	if err != nil {
		slog.WarnContext(ctx, "epic: capture snapshot failed; stored sign-in kept",
			logging.KeySource, epicSource, logging.KeyErr, err,
			logging.Cat(logging.CategoryExternalAPI))
		return
	}
	if reason := signInProblem(newSnapshot); reason != "" {
		slog.WarnContext(ctx, "epic: captured snapshot not persisted; stored sign-in kept",
			"reason", reason, logging.KeySource, epicSource,
			logging.Cat(logging.CategoryAuth))
		return
	}
	if a.onSnapshot == nil {
		return
	}
	if err := a.onSnapshot(newSnapshot); err != nil {
		slog.ErrorContext(ctx, "epic: persist updated snapshot failed",
			logging.KeySource, epicSource, logging.KeyErr, err,
			logging.Cat(logging.CategoryDB))
	}
}
