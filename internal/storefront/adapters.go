package storefront

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"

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
// third parties; Epic's also needs LEGENDARY_WORK_DIR.
type Clients struct {
	Steam            SteamClient
	PlayStationStore PlayStationStoreClient
	Epic             *epicgamesstoresvc.Client
	GOG              *gogsvc.Client
	HumbleBundle     HumbleBundleClient
	Amazon           AmazonGamesClient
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
	// account decodes the account's display name from a decrypted stored
	// sign-in; nil for a storefront that stores none.
	account func(plain []byte) (string, error)
	// storeLinks builds product-page URLs from store links and resolves
	// them; nil for a storefront without store links (store_links.go).
	storeLinks *storeLinks
	// reachable reports whether this server can sign in to and sync the
	// storefront; nil for one it always can.
	reachable func(c *Connections) bool
	// unreachable is the error a sign-in or a sync of the storefront meets
	// when reachable reports false.
	unreachable error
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

// reachableBy reports whether c can sign in to and sync the storefront.
func (d definition) reachableBy(c *Connections) bool {
	return d.reachable == nil || d.reachable(c)
}

// definitions is the registry: one definition per storefront, in the order
// the sync API lists them (GET /sync/config).
var definitions = []definition{
	{slug: "steam", adapter: steamAdapter, account: steamAccount, storeLinks: &storeLinks{url: steamStoreURL, resolver: steamResolver}, igdbSource: igdb.SourceSteam},
	{slug: "playstation-store", adapter: playStationStoreAdapter, account: playStationStoreAccount, storeLinks: &storeLinks{url: playStationStoreURL, resolver: playStationStoreResolver}, igdbSource: igdb.SourcePlayStationStoreUS, looseStoreIDs: true},
	{slug: "epic-games-store", adapter: epicGamesStoreAdapter, account: epicGamesStoreAccount, storeLinks: &storeLinks{url: epicGamesStoreURL, search: epicGamesStoreSearchURL, resolver: epicGamesStoreResolver}, reachable: (*Connections).EpicGamesStoreConfigured, unreachable: ErrEpicGamesStoreNotConfigured, igdbSource: igdb.SourceEpicGamesStore},
	{slug: "gog", adapter: gogAdapter, account: gogAccount, storeLinks: &storeLinks{url: gogStoreURL, resolver: gogResolver}, igdbSource: igdb.SourceGOG},
	{slug: "humble-bundle", adapter: humbleBundleAdapter},
	{slug: "amazon-games", adapter: amazonGamesAdapter, account: amazonGamesAccount, reachable: (*Connections).AmazonGamesConfigured, unreachable: ErrAmazonGamesNotInstalled},
	{slug: "itch-io", adapter: itchIOAdapter, account: itchIOAccount, storeLinks: &storeLinks{url: itchIOStoreURL}, igdbSource: igdb.SourceItchIO},
	{slug: "microsoft-store", adapter: microsoftStoreAdapter, account: microsoftStoreAccount, storeLinks: &storeLinks{url: microsoftStoreURL}, igdbSource: igdb.SourceMicrosoftStore},
	{slug: "nintendo-eshop", adapter: nintendoEShopAdapter},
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
	stored, err := decode[map[string]string](s.plaintext)
	if err != nil {
		return nil, err
	}
	return &epicGamesStoreLibrary{s: s, stored: stored}, nil
}

// epicGamesStoreLibrary loads the user's Epic metadata cache before each
// library fetch and hands it, with the stored sign-in, to the Epic adapter.
// GetOwnedExtras asks the adapter of the last GetLibrary.
type epicGamesStoreLibrary struct {
	s      *signIn
	stored map[string]string
	// fetched is the adapter of the last GetLibrary, nil before one ran.
	fetched *epicgamesstoresvc.Adapter
}

// errEpicExtrasNotFetched is GetOwnedExtras' error before any GetLibrary.
var errEpicExtrasNotFetched = errors.New("epic: owned extras not listed: the library was not fetched")

// GetOwnedExtras implements storefrontadapter.ExtraLister: the Owned extras
// of the last GetLibrary, or an error when it did not complete.
func (l *epicGamesStoreLibrary) GetOwnedExtras(ctx context.Context) ([]storefrontadapter.OwnedExtra, error) {
	if l.fetched == nil {
		return nil, errEpicExtrasNotFetched
	}
	return l.fetched.GetOwnedExtras(ctx)
}

// GetLibrary implements storefrontadapter.Adapter. A sign-in stored before
// #1722 holds legendary's whole snapshot: before legendary runs, its metadata
// files are written to the cache, replacing rows of the same name, and then
// the sign-in is stored as user.json alone, under the usual compare-before-
// write rule.
func (l *epicGamesStoreLibrary) GetLibrary(ctx context.Context, batchSize int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	l.fetched = nil
	db := l.s.stored.conns.db
	signInFiles, storedCache, legacy := epicgamesstoresvc.SplitSnapshot(l.stored)
	cache, err := loadEpicMetadataCache(ctx, db, l.s.userID)
	if err != nil {
		return err
	}
	if legacy {
		if err := saveEpicMetadataCache(ctx, db, l.s.userID, epicgamesstoresvc.CacheChanges{Written: storedCache}); err != nil {
			return err
		}
		maps.Copy(cache, storedCache)
		if err := l.s.save(marshalEpicSignIn(signInFiles)); err != nil {
			return err
		}
		l.stored = signInFiles
	}
	// Cache writes run detached from the sync's cancellation, like the
	// sign-in's (signIn.save): a capture taken before a cancel is still
	// worth keeping. They take the factory's context, as signIn.save does.
	detached := context.WithoutCancel(l.s.ctx)
	metadata := epicgamesstoresvc.MetadataCache{
		Files: cache,
		Save: func(changes epicgamesstoresvc.CacheChanges) error {
			return saveEpicMetadataCache(detached, db, l.s.userID, changes)
		},
	}
	onSignIn := func(signIn map[string]string) error {
		return l.s.save(marshalEpicSignIn(signIn))
	}
	l.fetched = epicgamesstoresvc.NewAdapter(l.s.clients.Epic, l.s.userID, metadata, signInFiles, onSignIn)
	return l.fetched.GetLibrary(ctx, batchSize, onBatch)
}

// marshalEpicSignIn encodes an Epic sign-in for storage.
func marshalEpicSignIn(signIn map[string]string) []byte {
	plain, _ := json.Marshal(signIn) //nolint:errcheck,gosec // marshaling a map[string]string cannot fail; encrypted before storage, never logged
	return plain
}

func amazonGamesAdapter(s *signIn) (storefrontadapter.Adapter, error) {
	if !json.Valid(s.plaintext) {
		return nil, storefrontadapter.ErrCredentials
	}
	return amazongamessvc.NewAdapter(s.clients.Amazon, s.plaintext, func(userData json.RawMessage) error {
		return s.save(userData)
	}), nil
}
