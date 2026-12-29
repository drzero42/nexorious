package storefront

import (
	"context"
	"errors"
	"log/slog"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/externalgame"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
	"github.com/drzero42/nexorious/internal/services/storelink"
)

// PlayStationStoreClient is the PSN call connecting verifies an NPSSO token
// with. *playstationstore.Client implements it.
type PlayStationStoreClient interface {
	GetAccountInfo(ctx context.Context, npssoToken string) (onlineID string, err error)
}

// The ways ConnectPlayStationStore rejects a sign-in. Nothing is stored after
// either.
var (
	// ErrNPSSOTokenLength: the token is not 64 characters.
	ErrNPSSOTokenLength = errors.New("playstation store: npsso token must be 64 characters")
	// ErrInvalidNPSSOToken: PSN did not accept the token.
	ErrInvalidNPSSOToken = errors.New("playstation store: invalid npsso token")
)

// NPSSOTokenLen is the length of a PlayStation NPSSO token.
const NPSSOTokenLen = 64

// ConnectPlayStationStore verifies an NPSSO token against PSN, stores it as
// the user's PlayStation Store Connection and returns the account's online ID.
func (c *Connections) ConnectPlayStationStore(ctx context.Context, userID, npssoToken string) (string, error) {
	if len(npssoToken) != NPSSOTokenLen {
		return "", ErrNPSSOTokenLength
	}
	onlineID, err := c.clients.PlayStationStore.GetAccountInfo(ctx, npssoToken)
	if err != nil {
		// Any failure to sign in with the token is a rejection of it.
		return "", ErrInvalidNPSSOToken
	}
	creds := PlayStationStoreCredentials{NPSSOToken: npssoToken, OnlineID: onlineID}
	// PSN accepted the sign-in; storing it does not depend on the caller
	// still waiting.
	if err := c.Store(context.WithoutCancel(ctx), userID, playStationStoreSlug, creds); err != nil {
		return "", err
	}
	return onlineID, nil
}

// playStationStoreSlug is the PlayStation Store's storefront slug.
const playStationStoreSlug = "playstation-store"

// playStationStoreLibrary gives each game of a PlayStation Store library its
// Store ID before the sync sees the batch (#2122): its store concept, which
// IGDB keeps under "Playstation Store US". The concept is also the game's
// Store link, the one stored value for both. A game whose Store link already
// holds a concept reuses it; any other costs one catalog call (concepts, the
// store-link resolver), which also sets its Store link. A concept that cannot
// be resolved, by a catalog error or none for the title, is logged and
// leaves the game without a Store ID for this sync, and its stored Store link
// as it was; it fails nothing.
type playStationStoreLibrary struct {
	inner    storefrontadapter.Adapter
	db       bun.IDB
	userID   string
	concepts storelink.Resolver
}

// GetLibrary implements storefrontadapter.Adapter.
func (l *playStationStoreLibrary) GetLibrary(ctx context.Context, batchSize int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	return l.inner.GetLibrary(ctx, batchSize, func(batch []storefrontadapter.ExternalGameEntry) error {
		if err := l.setConcepts(ctx, batch); err != nil {
			return err
		}
		return onBatch(batch)
	})
}

// setConcepts sets the Store ID of each game of batch. It returns only the
// context's error; a store-link read that fails is logged and leaves the
// batch without Store IDs.
func (l *playStationStoreLibrary) setConcepts(ctx context.Context, batch []storefrontadapter.ExternalGameEntry) error {
	titleIDs := make([]string, len(batch))
	for i, e := range batch {
		titleIDs[i] = e.ExternalID
	}
	stored, err := externalgame.StoreLinks(ctx, l.db, l.userID, playStationStoreSlug, titleIDs)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		slog.WarnContext(ctx, "psn: reading the stored concepts failed; the batch gets no Store IDs",
			logging.KeySource, playStationStoreSlug, logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return nil
	}
	for i := range batch {
		e := &batch[i]
		if concept, ok := stored[e.ExternalID]; ok {
			e.IGDBStoreID = concept
			continue
		}
		concept, err := l.concepts.Resolve(ctx, e.ExternalID, nil)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil:
			slog.WarnContext(ctx, "psn: resolving a title's concept failed; it gets no Store ID this sync",
				logging.KeySource, playStationStoreSlug, logging.KeyExternalID, e.ExternalID, logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
		case concept == "":
			slog.WarnContext(ctx, "psn: the title has no concept; it gets no Store ID this sync",
				logging.KeySource, playStationStoreSlug, logging.KeyExternalID, e.ExternalID, logging.Cat(logging.CategoryExternalAPI))
		default:
			e.IGDBStoreID, e.StoreLink = concept, concept
		}
	}
	return nil
}

// GetOwnedExtras implements storefrontadapter.ExtraLister with the inner
// adapter's.
func (l *playStationStoreLibrary) GetOwnedExtras(ctx context.Context) ([]storefrontadapter.OwnedExtra, error) {
	lister, ok := l.inner.(storefrontadapter.ExtraLister)
	if !ok {
		return nil, nil
	}
	return lister.GetOwnedExtras(ctx)
}
