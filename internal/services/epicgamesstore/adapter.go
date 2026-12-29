package epicgamesstore

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"

	epicgames "github.com/drzero42/go-epicgames"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// epicSource is the storefront name the adapter's log lines carry.
const epicSource = "epic-games-store"

// platformWindows is the launcher platform whose assets are the library.
const platformWindows = "Windows"

// unrealNamespace holds Unreal Engine content, not games.
const unrealNamespace = "ue"

// The catalog is asked in the language and country a title is matched in.
const (
	catalogLocale  = "en"
	catalogCountry = "US"
)

// Adapter implements storefrontadapter.Adapter for the Epic Games Store. Each
// GetLibrary renews the sign-in when it has to, handing the renewed one to
// onSignIn, and reads the library, the player's achievement counts and each
// game's offer in Epic's catalog.
//
// GetOwnedExtras returns the Owned extras of the last GetLibrary, and only
// when that GetLibrary succeeded.
type Adapter struct {
	client   *Client
	userID   string
	signIn   SignIn
	onSignIn func(SignIn) error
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

// NewAdapter returns the Epic Games Store adapter. signIn is the decrypted
// stored sign-in. onSignIn is called with a renewed sign-in before the sync
// goes on with it; the factory wires the DB write here. onSignIn may be nil.
func NewAdapter(client *Client, userID string, signIn SignIn, onSignIn func(SignIn) error) *Adapter {
	return &Adapter{client: client, userID: userID, signIn: signIn, onSignIn: onSignIn}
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

// GetOwnedExtras implements storefrontadapter.ExtraLister. It asks Epic
// nothing: the extras are the ones the last GetLibrary listed.
func (a *Adapter) GetOwnedExtras(context.Context) ([]storefrontadapter.OwnedExtra, error) {
	if !a.extrasListed {
		return nil, errExtrasNotListed
	}
	return a.extras, nil
}

// game is a game of the library.
type game struct {
	appName   string
	title     string
	namespace string
	// storeID is the ID of the game's offer in Epic's catalog, the ID IGDB
	// records for it; empty when the sync found none.
	storeID string
	// total is how many achievements Epic lists for the game; nil when it
	// lists none or the sync could not learn it.
	total *int
}

// fetchLibrary does GetLibrary's work and returns the library's Owned extras.
func (a *Adapter) fetchLibrary(ctx context.Context, batchSize int, onBatch func([]storefrontadapter.ExternalGameEntry) error) ([]storefrontadapter.OwnedExtra, error) {
	ctx = logging.WithUserID(ctx, a.userID)
	// A sign-in stored by a version that synced through legendary decodes
	// with no refresh token, as does any other value that is not a sign-in.
	// The store fails here on every sync until the user reconnects, already
	// flagged as a credentials error, so the line is a warn.
	if a.signIn.RefreshToken == "" {
		slog.WarnContext(ctx, "epic: stored sign-in has no refresh token; Epic not asked",
			logging.KeySource, epicSource, logging.Cat(logging.CategoryAuth))
		return nil, fmt.Errorf("%w: epic stored sign-in has no refresh token", storefrontadapter.ErrCredentials)
	}
	fresh, renewed, err := a.client.api.Fresh(ctx, a.signIn)
	if err != nil {
		return nil, syncFailure("renew the sign-in", err)
	}
	if renewed {
		a.keep(ctx, fresh)
	}

	assets, err := a.client.api.LauncherAssets(ctx, a.signIn, platformWindows)
	if errors.Is(err, epicgames.ErrUnauthorized) {
		// Epic ended the access token before its time. Only a renewal says
		// whether the sign-in still works.
		renewed, renewErr := a.client.api.Renew(ctx, a.signIn)
		if renewErr != nil {
			return nil, syncFailure("renew the sign-in", renewErr)
		}
		a.keep(ctx, renewed)
		assets, err = a.client.api.LauncherAssets(ctx, a.signIn, platformWindows)
	}
	if err != nil {
		return nil, syncFailure("list the launcher assets", err)
	}

	things, err := a.describe(ctx, assets)
	if err != nil {
		return nil, err
	}
	games, extras := split(ctx, things)

	if err := a.lookUpStoreIDs(ctx, games); err != nil {
		return nil, err
	}
	unlocked, err := a.unlockedCounts(ctx, games)
	if err != nil {
		return nil, err
	}

	// Per docs/sync.md § Epic, the adapter hands the library to onBatch in
	// batches of ≤10.
	chunkSize := batchSize
	if chunkSize <= 0 || chunkSize > 10 {
		chunkSize = 10
	}
	for chunk := range slices.Chunk(games, chunkSize) {
		mapped := make([]storefrontadapter.ExternalGameEntry, 0, len(chunk))
		for _, g := range chunk {
			mapped = append(mapped, mapEntry(g, unlocked))
		}
		if err := onBatch(mapped); err != nil {
			return nil, err
		}
	}
	return extras, nil
}

// keep makes signIn the sync's sign-in and hands it to onSignIn. A failed
// store is logged and the sync goes on with the sign-in: Epic does not end
// the stored one when it renews it.
func (a *Adapter) keep(ctx context.Context, signIn SignIn) {
	a.signIn = signIn
	if a.onSignIn == nil {
		return
	}
	if err := a.onSignIn(signIn); err != nil {
		slog.ErrorContext(ctx, "epic: persist renewed sign-in failed",
			logging.KeySource, epicSource, logging.KeyErr, err,
			logging.Cat(logging.CategoryDB))
	}
}

// syncFailure is the error of a sync that could not do what: a credentials
// failure when Epic no longer renews the sign-in, a rate limit or a failed
// name lookup as the sync worker knows them, and err otherwise. A cancelled
// sync fails with the context's error alone.
func syncFailure(what string, err error) error {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, epicgames.ErrSignInAgain), errors.Is(err, epicgames.ErrCorrectiveAction):
		return fmt.Errorf("%w: epic: %s: %w", storefrontadapter.ErrCredentials, what, err)
	case errors.Is(err, epicgames.ErrRateLimited):
		return fmt.Errorf("%w: epic: %s: %w", storefrontadapter.ErrRateLimited, what, err)
	}
	if _, ok := errors.AsType[*net.DNSError](err); ok {
		return fmt.Errorf("%w: epic: %s: %w", storefrontadapter.ErrNameLookup, what, err)
	}
	return fmt.Errorf("epic: %s: %w", what, err)
}

// mapEntry maps an Epic game to the storefront format, with the player's
// unlocked achievements in its namespace against its own total, or no counts
// when Epic gave no count for the namespace. A game whose name says it is not
// one is marked NotAGame: Epic tags some extras, such as soundtracks, only as
// games.
func mapEntry(g game, unlocked map[string]int) storefrontadapter.ExternalGameEntry {
	var sourceMeta map[string]string
	if g.namespace != "" {
		sourceMeta = map[string]string{"namespace": g.namespace}
	}
	out := storefrontadapter.ExternalGameEntry{
		ExternalID:      g.appName,
		IGDBStoreID:     g.storeID,
		Title:           g.title,
		Platforms:       []string{"pc-windows"},
		OwnershipStatus: enum.OwnershipOwned,
		SourceMetadata:  sourceMeta,
		NotAGame:        storefrontadapter.NotAGameByName(g.title),
	}
	if u, ok := unlocked[g.namespace]; ok && g.total != nil {
		out.AchievementsUnlocked = &u
		out.AchievementsTotal = g.total
	}
	return out
}

// unlockedCounts returns how many achievements the player has unlocked in
// each namespace with a game that has achievements. A namespace Epic did not
// answer for, or has no player record for, has no entry. Only a cancelled
// sync returns an error: any other failure leaves the games it covers without
// counts, so they keep those last stored.
func (a *Adapter) unlockedCounts(ctx context.Context, games []game) (map[string]int, error) {
	var namespaces []string
	seen := map[string]bool{}
	for _, g := range games {
		if g.total == nil || g.namespace == "" || seen[g.namespace] {
			continue
		}
		seen[g.namespace] = true
		namespaces = append(namespaces, g.namespace)
	}
	if len(namespaces) == 0 {
		return nil, nil
	}
	records, err := a.client.api.PlayerAchievementTotals(ctx, a.signIn, namespaces)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	unlocked := map[string]int{}
	for ns, recs := range records {
		if len(recs) > 0 {
			unlocked[ns] = recs[0].TotalUnlocked
		}
	}
	attrs := []any{logging.KeySource, epicSource, "namespaces", len(namespaces),
		"answered", len(records), "with_record", len(unlocked)}
	if err != nil {
		attrs = append(attrs, logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
		slog.WarnContext(ctx, "epic: achievements incomplete; the rest keep their counts", attrs...)
	} else {
		slog.InfoContext(ctx, "epic: achievements fetched", attrs...)
	}
	return unlocked, nil
}
