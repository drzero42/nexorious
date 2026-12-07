package humble

import (
	"context"
	"errors"
	"fmt"
	"slices"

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

// launcherBlocklist holds contentIds (the old site's machine_names) that pass
// the platform filter but are not games. A scan of a full 138-order test
// library found uplayclient to be the only such launcher. Extend only with
// confirmed entries.
var launcherBlocklist = map[string]bool{
	"uplayclient": true,
}

// Adapter wraps a Humble client with a session cookie and implements
// storefrontadapter.Adapter.
type Adapter struct {
	client *Client
	cookie string
}

// NewAdapter returns a storefrontadapter.Adapter for Humble Bundle.
func NewAdapter(client *Client, cookie string) storefrontadapter.Adapter {
	return &Adapter{client: client, cookie: cookie}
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
	if errors.Is(err, ErrCredentials) || errors.Is(err, ErrCookieFormat) {
		return fmt.Errorf("%w: %w", storefrontadapter.ErrCredentials, err)
	}
	if err != nil {
		return err
	}
	for start := 0; start < len(games); start += batchSize {
		// A fresh slice per batch, so the worker can retain the one it gets.
		if err := onBatch(slices.Clone(games[start:min(start+batchSize, len(games))])); err != nil {
			return err
		}
	}
	return nil
}

func (a *Adapter) readGames(ctx context.Context) ([]storefrontadapter.ExternalGameEntry, error) {
	// A stored sign-in from before Humble moved its login is refused here,
	// without calling Humble.
	cookie, err := ParseSessionCookie(a.cookie)
	if err != nil {
		return nil, err
	}
	actionID, err := a.client.listActionID(ctx, cookie)
	if err != nil {
		return nil, err
	}
	items, err := a.client.listLibrary(ctx, cookie, actionID)
	if err != nil {
		return nil, err
	}

	drmFree := make(map[string]listItem)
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
		purchase, err := a.client.readPurchase(ctx, cookie, purchaseID)
		if err != nil {
			return nil, err
		}
		for _, ent := range purchase.Entitlements.Downloads {
			item, ok := drmFree[ent.ID]
			if !ok || item.ContentID == "" || launcherBlocklist[item.ContentID] {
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
				Title:           string(item.Title),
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
func gamePlatformsOf(ent entitlement) []string {
	var slugs []string
	for _, d := range ent.Downloads {
		slug, ok := gamePlatforms[d.Platform]
		if !ok || len(d.DownloadStruct) == 0 || d.DownloadStruct[0].URL.Web == "" {
			continue
		}
		if !slices.Contains(slugs, slug) {
			slugs = append(slugs, slug)
		}
	}
	return slugs
}
