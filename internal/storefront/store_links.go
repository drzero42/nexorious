package storefront

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	playstationstoresvc "github.com/drzero42/nexorious/internal/services/playstationstore"
	"github.com/drzero42/nexorious/internal/services/storelink"
)

// A store link is the storefront's own id for a game's product page,
// external_games.store_link. A storefront has store links when its definition
// has storeLinks: how to build the page's URL from one and how to resolve
// one. itch.io's are the page URLs its sync stores, never resolved. Humble
// Bundle and Amazon Games have none.

// storeLinks is the store-link half of a definition.
type storeLinks struct {
	// url builds the product-page URL from a non-empty store link, or
	// returns "" for a link it does not accept.
	url func(link string) string
	// search builds a Store search link: the storefront's search page for a
	// non-empty title. nil for a storefront that gets none; only the Epic
	// Games Store has one, as its store links cover only part of its catalog.
	search func(title string) string
	// resolver builds the resolver for a user's store links; nil for a
	// storefront whose sync sets them (itch.io), which the store-link
	// enrichment never selects.
	resolver func(ctx context.Context, c *Connections, userID string) (storelink.Resolver, error)
}

// The ways StoreLinkResolverFactory fails for the PlayStation Store, whose
// resolver signs in with the user's stored token. Either fails that item of
// the enrichment Job.
var (
	// ErrPlayStationStoreNotConnected: the user has no stored PlayStation Store
	// sign-in.
	ErrPlayStationStoreNotConnected = errors.New("playstation store: not connected")
	// ErrPlayStationStoreSignInUnreadable: the stored sign-in does not decrypt
	// or does not decode. A decode failure wraps the cause.
	ErrPlayStationStoreSignInUnreadable = errors.New("playstation store: stored sign-in is unreadable")
)

// StoreURL turns a store link into the storefront's product-page URL. It
// returns false for an empty link and for a storefront without store links
// or not in the registry. The URL formats live here so a store changing its
// scheme is a code fix, not a re-sync.
func StoreURL(storefront, storeLink string) (string, bool) {
	def, ok := lookup(storefront)
	if !ok || def.storeLinks == nil || storeLink == "" {
		return "", false
	}
	u := def.storeLinks.url(storeLink)
	return u, u != ""
}

// Links returns the links a response gives an External game: its Store link's
// product-page URL when it has one (StoreURL), and otherwise a Store search
// link, a search on the storefront for the game's own title. Either is nil
// when there is none; only the Epic Games Store offers a search link. Like
// StoreURL, both are built when a response is, never stored (#2009).
func Links(storefront string, storeLink *string, title string) (storeURL, searchURL *string) {
	if storeLink != nil {
		if u, ok := StoreURL(storefront, *storeLink); ok {
			return &u, nil
		}
	}
	def, ok := lookup(storefront)
	if !ok || def.storeLinks == nil || def.storeLinks.search == nil || title == "" {
		return nil, nil
	}
	u := def.storeLinks.search(title)
	return nil, &u
}

// StoreLinkStorefronts returns the slugs of the storefronts whose store links
// can be resolved, in registry order: the ones the store-link enrichment
// selects. itch.io is not among them.
func StoreLinkStorefronts() []string {
	var slugs []string
	for _, d := range definitions {
		if d.storeLinks != nil && d.storeLinks.resolver != nil {
			slugs = append(slugs, d.slug)
		}
	}
	return slugs
}

// StoreLinkResolverFactory returns the store-link enrichment worker's
// resolver factory. Steam, GOG and Epic resolve without a sign-in; the
// PlayStation Store resolver signs in with the user's stored token.
func (c *Connections) StoreLinkResolverFactory() func(ctx context.Context, storefront, userID string) (storelink.Resolver, error) {
	return func(ctx context.Context, storefront, userID string) (storelink.Resolver, error) {
		def, ok := lookup(storefront)
		if !ok || def.storeLinks == nil || def.storeLinks.resolver == nil {
			return nil, fmt.Errorf("no store-link resolver for storefront: %s", storefront)
		}
		return def.storeLinks.resolver(ctx, c, userID)
	}
}

func steamStoreURL(link string) string {
	return fmt.Sprintf("https://store.steampowered.com/app/%s/", link)
}

func playStationStoreURL(link string) string {
	return fmt.Sprintf("https://store.playstation.com/en-us/concept/%s", link)
}

func epicGamesStoreURL(link string) string {
	return fmt.Sprintf("https://store.epicgames.com/en-US/p/%s", link)
}

// epicGamesStoreSearchURL encodes spaces as %20, as the store's own search
// box does; QueryEscape has already escaped any literal plus.
func epicGamesStoreSearchURL(title string) string {
	return "https://store.epicgames.com/en-US/browse?q=" + strings.ReplaceAll(url.QueryEscape(title), "+", "%20")
}

func gogStoreURL(link string) string {
	return fmt.Sprintf("https://www.gog.com/game/%s", link)
}

func steamResolver(context.Context, *Connections, string) (storelink.Resolver, error) {
	return storelink.NewSteamResolver(), nil
}

func epicGamesStoreResolver(context.Context, *Connections, string) (storelink.Resolver, error) {
	return storelink.NewEpicResolver(nil, ""), nil
}

func gogResolver(context.Context, *Connections, string) (storelink.Resolver, error) {
	return storelink.NewGOGResolver(nil, ""), nil
}

// newPSNConceptClient builds the client a PlayStation Store resolver signs in
// and resolves through; one per resolver, as each item had before. Tests
// replace it.
var newPSNConceptClient = func() storelink.PSNConceptClient { return playstationstoresvc.NewClient() }

func playStationStoreResolver(ctx context.Context, c *Connections, userID string) (storelink.Resolver, error) {
	loaded, err := c.Load(ctx, userID, "playstation-store")
	if err != nil {
		return nil, err
	}
	if !loaded.Connected {
		return nil, ErrPlayStationStoreNotConnected
	}
	if loaded.Plaintext == nil {
		return nil, ErrPlayStationStoreSignInUnreadable
	}
	creds, err := decode[PlayStationStoreCredentials](loaded.Plaintext)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrPlayStationStoreSignInUnreadable, err)
	}
	return storelink.NewPSNResolver(newPSNConceptClient(), creds.NPSSOToken), nil
}
