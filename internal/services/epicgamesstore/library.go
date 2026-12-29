package epicgamesstore

import (
	"context"
	"log/slog"
	"slices"

	epicgames "github.com/drzero42/go-epicgames"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// thing is one launcher asset with what Epic's catalog says it is.
type thing struct {
	appName       string
	namespace     string
	catalogItemID string
	title         string
	categories    []string
	// mainGameID is the catalog item of the game a DLC belongs to; empty for
	// anything else.
	mainGameID string
	// total is how many achievements Epic lists for the thing's namespace;
	// nil when it lists none or the sync could not learn it.
	total *int
}

// itemKey names a catalog item.
type itemKey struct{ namespace, catalogItemID string }

// describe says what each launcher asset is, once per app name and without
// Unreal Engine content: from the store's library list, and from the catalog
// for whatever that list did not describe. A thing the catalog has no item
// for is left out. It fails when the catalog could not be asked, since the
// library would then be missing games Epic lists.
func (a *Adapter) describe(ctx context.Context, assets []epicgames.Asset) ([]thing, error) {
	records, storeErr := a.client.api.StoreLibrary(ctx, a.signIn, epicgames.StoreLibraryParams{CatalogItem: true, Achievements: true})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if storeErr != nil {
		// What the store did give is used; the catalog is asked for the rest.
		slog.WarnContext(ctx, "epic: store library incomplete; the catalog is asked for the rest",
			logging.KeySource, epicSource, "records", len(records), logging.KeyErr, storeErr,
			logging.Cat(logging.CategoryExternalAPI))
	}
	described := map[itemKey]thing{}
	for _, r := range records {
		if r.CatalogItem == nil {
			continue
		}
		t := thing{title: r.CatalogItem.Title, total: achievementsTotal(r.Achievements)}
		for _, c := range r.CatalogItem.Categories {
			t.categories = append(t.categories, c.Path)
		}
		if r.CatalogItem.MainGameItem != nil {
			t.mainGameID = r.CatalogItem.MainGameItem.ID
		}
		described[itemKey{r.Namespace, r.CatalogItemID}] = t
	}

	things := make([]thing, 0, len(assets))
	seen := map[string]bool{}
	// missing holds the indexes in things the store did not describe, by
	// namespace, in the order Epic listed them.
	missing := map[string][]int{}
	var missingNamespaces []string
	for _, asset := range assets {
		if asset.Namespace == unrealNamespace || seen[asset.AppName] {
			continue
		}
		seen[asset.AppName] = true
		t, ok := described[itemKey{asset.Namespace, asset.CatalogItemID}]
		t.appName, t.namespace, t.catalogItemID = asset.AppName, asset.Namespace, asset.CatalogItemID
		if !ok {
			if missing[asset.Namespace] == nil {
				missingNamespaces = append(missingNamespaces, asset.Namespace)
			}
			missing[asset.Namespace] = append(missing[asset.Namespace], len(things))
		}
		things = append(things, t)
	}
	if len(missingNamespaces) == 0 {
		return things, nil
	}

	unknown := map[int]bool{}
	fromCatalog := 0
	for _, ns := range missingNamespaces {
		ids := make([]string, 0, len(missing[ns]))
		for _, i := range missing[ns] {
			ids = append(ids, things[i].catalogItemID)
		}
		items, err := a.client.api.CatalogItems(ctx, a.signIn, ns, ids,
			epicgames.CatalogParams{Country: catalogCountry, Locale: catalogLocale, MainGameDetails: true})
		if err != nil {
			return nil, syncFailure("read the catalog", err)
		}
		for _, i := range missing[ns] {
			item, ok := items[things[i].catalogItemID]
			if !ok {
				unknown[i] = true
				continue
			}
			fromCatalog++
			things[i].title = item.Title
			for _, c := range item.Categories {
				things[i].categories = append(things[i].categories, c.Path)
			}
			if item.MainGameItem != nil {
				things[i].mainGameID = item.MainGameItem.ID
			}
		}
	}
	// The catalog does not say whether a game has achievements. A failure
	// here leaves the games it covers without counts, which keeps those last
	// stored.
	totals, err := a.client.api.AchievementTotals(ctx, a.signIn, missingNamespaces)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		slog.WarnContext(ctx, "epic: achievement totals incomplete; the rest keep their counts",
			logging.KeySource, epicSource, logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
	}
	for _, ns := range missingNamespaces {
		for _, i := range missing[ns] {
			things[i].total = achievementsTotal(totals[ns])
		}
	}
	slog.InfoContext(ctx, "epic: catalog asked for what the store library left out",
		logging.KeySource, epicSource, "namespaces", len(missingNamespaces),
		"described", fromCatalog, "not_in_catalog", len(unknown))
	if len(unknown) == 0 {
		return things, nil
	}
	kept := things[:0]
	for i, t := range things {
		if !unknown[i] {
			kept = append(kept, t)
		}
	}
	return kept, nil
}

// achievementsTotal is how many achievements Epic lists for a game: nil when
// it lists none, which Epic gives as no totals or as 0.
func achievementsTotal(a *epicgames.GameAchievements) *int {
	if a == nil || a.TotalAchievements <= 0 {
		return nil
	}
	total := a.TotalAchievements
	return &total
}

// notAGameCategories are the Epic catalog categories that mark an entry as not
// a game (#2104): `software` an app, `digitalextras` an extra such as an art
// book or a soundtrack, even when the entry is in `games` too. Every entry is
// in `applications`, games included, so that category marks nothing. An entry
// with no categories is kept.
var notAGameCategories = map[string]bool{"software": true, "digitalextras": true}

// modCategory marks a mod, which is neither a game nor an Owned extra.
const modCategory = "mods"

// split sorts the things into the library's games and its Owned extras. A
// thing with a main game is an Owned extra of that game, and dropped when the
// game is not among the things. A mod is left out. A game Epic's catalog
// categories mark as not a game (notAGameCategories) is left out, but its
// Owned extras are not.
func split(ctx context.Context, things []thing) ([]game, []storefrontadapter.OwnedExtra) {
	parents := map[string]thing{}
	var games []game
	for _, t := range things {
		if t.mainGameID != "" || slices.Contains(t.categories, modCategory) {
			continue
		}
		parents[t.catalogItemID] = t
		if slices.ContainsFunc(t.categories, func(c string) bool { return notAGameCategories[c] }) {
			continue
		}
		games = append(games, game{appName: t.appName, title: t.title, namespace: t.namespace, total: t.total})
	}
	var extras []storefrontadapter.OwnedExtra
	orphans := 0
	for _, t := range things {
		if t.mainGameID == "" {
			continue
		}
		parent, ok := parents[t.mainGameID]
		if !ok {
			orphans++
			continue
		}
		extras = append(extras, storefrontadapter.OwnedExtra{
			ExternalID:       t.appName,
			Title:            t.title,
			Platforms:        []string{"pc-windows"},
			OwnershipStatus:  enum.OwnershipOwned,
			ParentExternalID: parent.appName,
			ParentTitle:      parent.title,
		})
	}
	slog.InfoContext(ctx, "epic: library read", logging.KeySource, epicSource,
		"games", len(games), "owned_extras", len(extras), "extras_without_game", orphans)
	return games, extras
}
