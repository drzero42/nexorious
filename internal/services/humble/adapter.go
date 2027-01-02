package humble

import (
	"context"
	"errors"
	"fmt"
	"slices"

	gohumble "github.com/drzero42/go-humblebundle"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// drmFreeType is the list item type of a DRM-free entitlement: one whose
// downloads Humble hosts. Every other type (steam, gog, uplay, bundle, …) is a
// key for another store or not a product, and is not imported.
const drmFreeType = "download_drm_free"

// gamePlatforms is the whitelist of Humble download platforms that qualify an
// entitlement as a game, mapped to canonical platforms.name slugs. Every other
// platform (ebook, audio, video, asmjs, …) is excluded by absence — a whitelist
// handles unknown future non-game platforms safely.
var gamePlatforms = map[string]string{
	"windows": "pc-windows",
	"mac":     "mac",
	"linux":   "pc-linux",
	"android": "android",
}

// notGameBlocklist holds contentIds (the old site's machine_names) that pass
// the platform filter but are not games: a launcher, engine samples, asset
// packs and design documents. Nothing in Humble's data tells these apart from
// a game: their type, purchase, download fields and file names look like a
// game's, and their titles would need keywords that match real games too
// ("demo" in Demon Hunter). Extend only with confirmed entries.
var notGameBlocklist = map[string]bool{
	"uplayclient": true,
	// Humble CRYENGINE Bundle 2018.
	"cryengine5_samples":            true,
	"crysisanimationpack":           true,
	"climbassetpack":                true,
	"deceit_sourceandlibraryassets": true,
	"robinsonassetpack":             true,
	"ryseassetpack":                 true,
	"underwater_demo":               true,
	// Broken Sword 5 ($25 Tier), next to the game itself.
	"broken_sword_1_games_design_documents_SY433": true,
}

// library is what the adapter reads of Humble: go-humblebundle's client.
type library interface {
	// Purchased returns every item of the Purchased list.
	Purchased(ctx context.Context, sessionCookie string) ([]gohumble.Item, error)
	// Purchase returns the purchase an item came with, with its downloads.
	Purchase(ctx context.Context, sessionCookie, productEntitlementID string) (*gohumble.Purchase, error)
}

// Adapter reads a Humble library with a session cookie and implements
// storefrontadapter.Adapter.
type Adapter struct {
	library library
	cookie  string
}

// NewAdapter returns a storefrontadapter.Adapter for Humble Bundle.
func NewAdapter(client *Client, cookie string) storefrontadapter.Adapter {
	return &Adapter{library: client.api, cookie: cookie}
}

// GetLibrary reads the whole library before it yields anything: the list,
// then the detail page of every purchase with a DRM-free entitlement. Any
// request that fails fails the sync, so a sync never sees part of what Humble
// lists. A game bought in several purchases is yielded once, with the union of
// its platforms.
func (a *Adapter) GetLibrary(ctx context.Context, batchSize int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	if batchSize <= 0 {
		batchSize = 10
	}
	games, err := a.readGames(ctx)
	if err != nil {
		return syncFailure(err)
	}
	for start := 0; start < len(games); start += batchSize {
		// A fresh slice per batch, so the worker can retain the one it gets.
		if err := onBatch(slices.Clone(games[start:min(start+batchSize, len(games))])); err != nil {
			return err
		}
	}
	return nil
}

// syncFailure is the error of a sync that could not read the library: a
// credentials failure for a session Humble rejects or a cookie of the wrong
// form, a changed site or a rate limit as the sync worker knows them, and err
// otherwise. A cancelled sync fails with the context's error alone.
func syncFailure(err error) error {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, ErrCredentials), errors.Is(err, ErrCookieFormat):
		return fmt.Errorf("%w: %w", storefrontadapter.ErrCredentials, err)
	case errors.Is(err, gohumble.ErrSiteChanged):
		return fmt.Errorf("humble: Humble Bundle's site has changed and the library cannot be read: %w: %w", storefrontadapter.ErrSiteChanged, err)
	case errors.Is(err, gohumble.ErrRateLimited):
		return fmt.Errorf("%w: %w", storefrontadapter.ErrRateLimited, err)
	}
	return err
}

func (a *Adapter) readGames(ctx context.Context) ([]storefrontadapter.ExternalGameEntry, error) {
	// A stored sign-in from before Humble moved its login is refused here,
	// without calling Humble.
	cookie, err := ParseSessionCookie(a.cookie)
	if err != nil {
		return nil, err
	}
	items, err := a.library.Purchased(ctx, cookie)
	if err != nil {
		return nil, err
	}

	drmFree := make(map[string]gohumble.Item)
	var purchaseIDs []string
	for _, item := range items {
		if item.Type != drmFreeType {
			continue
		}
		if _, ok := drmFree[item.ID]; !ok {
			drmFree[item.ID] = item
		}
		if !slices.Contains(purchaseIDs, item.ProductEntitlementID) {
			purchaseIDs = append(purchaseIDs, item.ProductEntitlementID)
		}
	}

	var games []storefrontadapter.ExternalGameEntry
	index := make(map[string]int) // contentId → its entry in games
	for _, purchaseID := range purchaseIDs {
		purchase, err := a.library.Purchase(ctx, cookie, purchaseID)
		if err != nil {
			return nil, err
		}
		for _, ent := range purchase.Entitlements.Downloads {
			item, ok := drmFree[ent.ID]
			if !ok || item.ContentID == "" || notGameBlocklist[item.ContentID] {
				continue
			}
			platforms := gamePlatformsOf(ent)
			if len(platforms) == 0 {
				continue
			}
			if i, ok := index[item.ContentID]; ok {
				for _, slug := range platforms {
					if !slices.Contains(games[i].Platforms, slug) {
						games[i].Platforms = append(games[i].Platforms, slug)
					}
				}
				continue
			}
			index[item.ContentID] = len(games)
			games = append(games, storefrontadapter.ExternalGameEntry{
				ExternalID:      item.ContentID,
				Title:           item.Title,
				Platforms:       platforms,
				OwnershipStatus: enum.OwnershipOwned,
			})
		}
	}
	return games, nil
}

// gamePlatformsOf returns the platform slugs of ent's game downloads: those
// whose platform is in gamePlatforms with a file to download. An entitlement
// with none is not a game.
func gamePlatformsOf(ent gohumble.Entitlement) []string {
	var slugs []string
	for _, d := range ent.Downloads {
		slug, ok := gamePlatforms[d.Platform]
		if !ok || len(d.Files) == 0 || d.Files[0].Web == "" {
			continue
		}
		if !slices.Contains(slugs, slug) {
			slugs = append(slugs, slug)
		}
	}
	return slugs
}
