package humble

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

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
	// Vault returns the Vault of a Humble Choice membership, which a player
	// without one has no tab for and nothing in.
	Vault(ctx context.Context, sessionCookie string) (*gohumble.Vault, error)
}

// vaultTitleSuffix ends the title of every game in the Vault.
const vaultTitleSuffix = " (subscriber_vault)"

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
// the Vault, then the detail page of every purchase with a DRM-free
// entitlement. Any request that fails fails the sync, so a sync never sees
// part of what Humble lists. A game bought in several purchases is yielded
// once, with the union of its platforms. The Vault's games follow the bought
// ones as subscription games; one that was also bought is yielded once, as
// the owned game.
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

	vault, err := a.library.Vault(ctx, cookie)
	if err != nil {
		return nil, err
	}
	// A member's Vault has games, and a player without a membership has no
	// Vault tab. A tab with nothing in it is neither: it is not taken for an
	// empty Vault, which would say every Vault game is gone.
	if vault.TabVisible && len(vault.Items) == 0 {
		return nil, fmt.Errorf("%w: the library page shows a Vault with no games", gohumble.ErrSiteChanged)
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

	// A Vault game has no contentId: the id of its entitlement is the game's
	// short name. It is taken for the contentId the same game has when
	// bought, which nobody has seen: no account at hand has a game both
	// bought and in the Vault. If the two differ, such a game is two External
	// games of one storefront, and its Copy is owned all the same. A Vault
	// item has no type, so the platforms and the blocklist alone say whether
	// it is a game.
	for _, item := range vault.Items {
		for _, ent := range item.Entitlements.Downloads {
			if ent.ID == "" || notGameBlocklist[ent.ID] {
				continue
			}
			// Bought, or already taken from the Vault: the game is yielded
			// once, and a bought one stays owned.
			if _, seen := index[ent.ID]; seen {
				continue
			}
			platforms := gamePlatformsOf(ent)
			if len(platforms) == 0 {
				continue
			}
			index[ent.ID] = len(games)
			games = append(games, storefrontadapter.ExternalGameEntry{
				ExternalID:      ent.ID,
				Title:           strings.TrimSuffix(ent.Title, vaultTitleSuffix),
				Platforms:       platforms,
				OwnershipStatus: enum.OwnershipSubscription,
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
