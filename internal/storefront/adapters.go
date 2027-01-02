package storefront

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/logging"
	amazongamessvc "github.com/drzero42/nexorious/internal/services/amazongames"
	epicgamesstoresvc "github.com/drzero42/nexorious/internal/services/epicgamesstore"
	gogsvc "github.com/drzero42/nexorious/internal/services/gog"
	humblesvc "github.com/drzero42/nexorious/internal/services/humble"
	"github.com/drzero42/nexorious/internal/services/igdb"
	playstationstoresvc "github.com/drzero42/nexorious/internal/services/playstationstore"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
	"github.com/drzero42/nexorious/internal/services/storelink"
)

// Clients are the storefront service clients Connections reaches the
// storefronts through. They are passed in so tests can stand fakes in for the
// third parties.
type Clients struct {
	Steam            SteamClient
	PlayStationStore PlayStationStoreClient
	Epic             *epicgamesstoresvc.Client
	GOG              *gogsvc.Client
	HumbleBundle     HumbleBundleClient
	Amazon           *amazongamessvc.Client
	ItchIO           ItchIOClient
	MicrosoftStore   MicrosoftStoreClient
	NintendoEShop    NintendoEShopClient
}

// AdapterFactory is the sync worker's adapter factory: it builds the
// storefront's library adapter from the stored Connection in cfg.
type AdapterFactory func(ctx context.Context, storefront string, cfg models.UserSyncConfig) (storefrontadapter.Adapter, error)

// definition is one storefront in the registry.
type definition struct {
	slug string
	// adapter builds the library adapter from a decrypted stored sign-in.
	// It returns ErrCredentials when the sign-in does not decode.
	adapter func(s *signIn) (storefrontadapter.Adapter, error)
	// handedOver builds the library adapter of a storefront that has no
	// Connection, from the library the user's browser handed over
	// (UserSyncConfig.HandedOverLibrary). Such a storefront has no adapter and
	// stores no sign-in: its sync starts only from a hand-over (ADR 0027).
	handedOver func(library json.RawMessage) (storefrontadapter.Adapter, error)
	// account decodes the account's display name from a decrypted stored
	// sign-in; nil for a storefront that stores none.
	account func(plain []byte) (string, error)
	// storeLinks builds product-page URLs from store links and resolves
	// them; nil for a storefront without store links (store_links.go).
	storeLinks *storeLinks
	// igdbSource is the IGDB external game source of the storefront's IGDB
	// store IDs (ExternalGameEntry.IGDBStoreID); 0 for a storefront IGDB
	// keeps no store records of.
	igdbSource int
	// looseStoreIDs marks a storefront whose Store IDs name products
	// loosely, so the one game an ID names counts only for a game the store's
	// names for the copy name (#2122, #2131, externalgame.RecordStoreIDLookup).
	// Only the PlayStation Store's concepts are loose: one concept can hold a
	// game, its remaster and its bundles.
	looseStoreIDs bool
}

// definitions is the registry: one definition per storefront, in the order
// the sync API lists them (GET /sync/config).
var definitions = []definition{
	{slug: "steam", adapter: steamAdapter, account: steamAccount, storeLinks: &storeLinks{url: steamStoreURL, resolver: steamResolver}, igdbSource: igdb.SourceSteam},
	{slug: "playstation-store", adapter: playStationStoreAdapter, account: playStationStoreAccount, storeLinks: &storeLinks{url: playStationStoreURL, resolver: playStationStoreResolver}, igdbSource: igdb.SourcePlayStationStoreUS, looseStoreIDs: true},
	{slug: "epic-games-store", adapter: epicGamesStoreAdapter, account: epicGamesStoreAccount, storeLinks: &storeLinks{url: epicGamesStoreURL, search: epicGamesStoreSearchURL, resolver: epicGamesStoreResolver}, igdbSource: igdb.SourceEpicGamesStore},
	{slug: "gog", adapter: gogAdapter, account: gogAccount, storeLinks: &storeLinks{url: gogStoreURL, resolver: gogResolver}, igdbSource: igdb.SourceGOG},
	{slug: "humble-bundle", adapter: humbleBundleAdapter},
	{slug: "amazon-games", adapter: amazonGamesAdapter, account: amazonGamesAccount},
	{slug: "itch-io", adapter: itchIOAdapter, account: itchIOAccount, storeLinks: &storeLinks{url: itchIOStoreURL}, igdbSource: igdb.SourceItchIO},
	{slug: "microsoft-store", adapter: microsoftStoreAdapter, account: microsoftStoreAccount, storeLinks: &storeLinks{url: microsoftStoreURL}, igdbSource: igdb.SourceMicrosoftStore},
	{slug: "nintendo-eshop", adapter: nintendoEShopAdapter},
	{slug: battleNet, handedOver: battleNetAdapter},
}

func lookup(storefront string) (definition, bool) {
	for _, d := range definitions {
		if d.slug == storefront {
			return d, true
		}
	}
	return definition{}, false
}

// Slugs returns the storefronts' slugs, in the order the sync API lists them.
func Slugs() []string {
	slugs := make([]string, len(definitions))
	for i, d := range definitions {
		slugs[i] = d.slug
	}
	return slugs
}

// Known reports whether slug is a storefront in the registry.
func Known(slug string) bool {
	_, ok := lookup(slug)
	return ok
}

// HandedOver reports whether the storefront has no Connection: its sync reads
// a library the user's browser handed over, and starts only from a hand-over
// (Battle.net, ADR 0027). It is never connected, disconnected or scheduled.
func HandedOver(slug string) bool {
	d, _ := lookup(slug)
	return d.handedOver != nil
}

// IGDBSource returns the IGDB external game source of the storefront's IGDB
// store IDs (igdb.SourceSteam, …), and false for a storefront
// IGDB keeps no store records of: a sync of it looks nothing up (#2121).
func IGDBSource(slug string) (int, bool) {
	d, _ := lookup(slug)
	return d.igdbSource, d.igdbSource != 0
}

// LooseStoreIDs reports whether the storefront's Store IDs name products
// loosely (the PlayStation Store): the one game an ID names counts only for a
// game the store's names for the copy name (#2122, #2131).
func LooseStoreIDs(slug string) bool {
	d, _ := lookup(slug)
	return d.looseStoreIDs
}

// signIn is a stored Connection as a sync loaded it.
type signIn struct {
	ctx       context.Context
	userID    string
	plaintext []byte
	clients   Clients
	stored    *storedCredentialsWriter
}

// save encrypts a refreshed sign-in and stores it while the sync's sign-in is
// still the stored one. It runs detached from the sync's cancellation: a
// refresh the storefront already accepted must not be lost.
func (s *signIn) save(plain []byte) error {
	return s.stored.save(context.WithoutCancel(s.ctx), plain)
}

// AdapterFactory returns the sync worker's adapter factory.
func (c *Connections) AdapterFactory() AdapterFactory {
	return func(ctx context.Context, storefront string, cfg models.UserSyncConfig) (storefrontadapter.Adapter, error) {
		def, ok := lookup(storefront)
		if !ok {
			return nil, fmt.Errorf("unknown storefront: %s", storefront)
		}
		if def.handedOver != nil {
			// Not a credentials failure: there is no sign-in to replace.
			if len(cfg.HandedOverLibrary) == 0 {
				return nil, ErrNoHandedOverLibrary
			}
			return def.handedOver(cfg.HandedOverLibrary)
		}
		if cfg.StorefrontCredentials == nil {
			return nil, storefrontadapter.ErrCredentials
		}
		loaded := *cfg.StorefrontCredentials
		plain, err := c.encrypter.Decrypt(loaded)
		if err != nil {
			slog.WarnContext(logging.WithUserID(ctx, cfg.UserID), "adapter factory: decrypt failed", logging.KeyErr, err, logging.KeySource, storefront, logging.Cat(logging.CategoryAuth))
			return nil, storefrontadapter.ErrCredentials
		}
		stored := newStoredCredentialsWriter(c, cfg.UserID, storefront, loaded)
		inner, err := def.adapter(&signIn{ctx: ctx, userID: cfg.UserID, plaintext: plain, clients: c.clients, stored: stored})
		if err != nil {
			return nil, err
		}
		return stored.bind(inner), nil
	}
}

// decode unmarshals a typed stored sign-in; one that does not decode is a
// credentials failure.
func decode[T any](plain []byte) (T, error) {
	var creds T
	if err := json.Unmarshal(plain, &creds); err != nil {
		return creds, storefrontadapter.ErrCredentials
	}
	return creds, nil
}

func steamAdapter(s *signIn) (storefrontadapter.Adapter, error) {
	creds, err := decode[SteamCredentials](s.plaintext)
	if err != nil {
		return nil, err
	}
	return &steamLibrary{
		inner: s.clients.Steam.Adapter(creds.WebAPIKey, creds.SteamID, creds.StoreRefreshToken),
		creds: creds,
		save:  s.save,
	}, nil
}

func playStationStoreAdapter(s *signIn) (storefrontadapter.Adapter, error) {
	creds, err := decode[PlayStationStoreCredentials](s.plaintext)
	if err != nil {
		return nil, err
	}
	return &playStationStoreLibrary{
		inner:    playstationstoresvc.NewAdapter(playstationstoresvc.NewClient(), creds.NPSSOToken),
		db:       s.stored.conns.db,
		userID:   s.userID,
		concepts: storelink.NewPSNResolver(newPSNConceptClient(), creds.NPSSOToken),
	}, nil
}

func gogAdapter(s *signIn) (storefrontadapter.Adapter, error) {
	creds, err := decode[GOGCredentials](s.plaintext)
	if err != nil {
		return nil, err
	}
	onNewTokens := func(refreshToken string) error {
		creds.RefreshToken = refreshToken
		plain, err := json.Marshal(creds) //nolint:gosec // marshaled only to be encrypted before storage; never logged or returned
		if err != nil {
			return err
		}
		return s.save(plain)
	}
	return gogsvc.NewAdapter(s.clients.GOG, creds.RefreshToken, onNewTokens), nil
}

func humbleBundleAdapter(s *signIn) (storefrontadapter.Adapter, error) {
	creds, err := decode[HumbleBundleCredentials](s.plaintext)
	if err != nil {
		return nil, err
	}
	// The adapter refuses a sign-in stored before Humble moved its login (a
	// bare _simpleauth_sess value) without calling Humble.
	return humblesvc.NewAdapter(humblesvc.NewClient(), creds.SessionCookie), nil
}

func epicGamesStoreAdapter(s *signIn) (storefrontadapter.Adapter, error) {
	stored, err := decode[epicgamesstoresvc.SignIn](s.plaintext)
	if err != nil {
		return nil, err
	}
	onSignIn := func(renewed epicgamesstoresvc.SignIn) error {
		plain, err := json.Marshal(renewed) //nolint:gosec // marshaled only to be encrypted before storage; never logged or returned
		if err != nil {
			return err
		}
		return s.save(plain)
	}
	return epicgamesstoresvc.NewAdapter(s.clients.Epic, s.userID, stored, onSignIn), nil
}

func amazonGamesAdapter(s *signIn) (storefrontadapter.Adapter, error) {
	stored, err := decode[amazongamessvc.SignIn](s.plaintext)
	if err != nil {
		return nil, err
	}
	onSignIn := func(renewed amazongamessvc.SignIn) error {
		plain, err := json.Marshal(renewed) //nolint:gosec // marshaled only to be encrypted before storage; never logged or returned
		if err != nil {
			return err
		}
		return s.save(plain)
	}
	return amazongamessvc.NewAdapter(s.clients.Amazon, s.userID, stored, onSignIn), nil
}
