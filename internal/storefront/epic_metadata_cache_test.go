package storefront

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"testing"

	epicgamesstoresvc "github.com/drzero42/nexorious/internal/services/epicgamesstore"
	"github.com/drzero42/nexorious/internal/services/epicgamesstore/epictest"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
	"github.com/drzero42/nexorious/internal/testdb"
)

// epicUserJSON is a user.json the fake legendary lists the library with.
const epicUserJSON = `{"displayName":"Player","account_id":"acct","refresh_token":"` + epictest.TokenGood + `"}`

// fullEpicSnapshot is an Epic sign-in as stored before #1722: legendary's
// whole directory, with files metadata files.
func fullEpicSnapshot(files int) map[string]string {
	snap := map[string]string{
		"user.json":         epicUserJSON,
		"assets.json":       `{"Windows":[]}`,
		"entitlements.json": "[]",
	}
	for i := range files {
		snap[fmt.Sprintf("metadata/game-%03d.json", i)] = fmt.Sprintf(`{"app_name":"game-%03d","from":"sign-in"}`, i)
	}
	return snap
}

func seedEpicSignIn(t *testing.T, conns *Connections, userID string, snapshot map[string]string) string {
	t.Helper()
	plain, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	ct, err := conns.encrypter.Encrypt(plain)
	if err != nil {
		t.Fatal(err)
	}
	seedStoredSignIn(t, userID, "epic-games-store", ct)
	return ct
}

func cacheRows(t *testing.T, userID string) map[string]string {
	t.Helper()
	cache, err := loadEpicMetadataCache(context.Background(), testDB, userID)
	if err != nil {
		t.Fatal(err)
	}
	return cache
}

func storedEpicSignIn(t *testing.T, conns *Connections, userID string) map[string]string {
	t.Helper()
	return loadedAs[map[string]string](t, conns, userID, "epic-games-store")
}

func syncEpic(t *testing.T, conns *Connections, userID string) {
	t.Helper()
	adapter, err := conns.AdapterFactory()(context.Background(), "epic-games-store", syncConfig(t, userID, "epic-games-store"))
	if err != nil {
		t.Fatalf("factory: %v", err)
	}
	if err := adapter.GetLibrary(context.Background(), 10, func([]storefrontadapter.ExternalGameEntry) error { return nil }); err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
}

// The first sync after upgrading moves an old full sign-in's metadata into
// the cache, replacing rows of the same name, and stores user.json alone. No
// query carries the old ciphertext, and no statement more than one batch of
// files; a second sync, with nothing changed, writes no cache row (#1722).
func TestEpicSync_MovesFullSignInIntoCache(t *testing.T) {
	epictest.Install(t, epictest.Account{DisplayName: "Player", AccountID: "acct"})
	truncateAllTables(t)
	userID := seedUser(t)
	db, log := testdb.Logged(testDB)
	conns := NewConnections(db, testEncrypter(t), Clients{Epic: epicgamesstoresvc.NewClient(t.TempDir())})
	const files = 3*cacheBatchFiles + 1
	old := seedEpicSignIn(t, conns, userID, fullEpicSnapshot(files))
	if err := saveEpicMetadataCache(context.Background(), testDB, userID, epicgamesstoresvc.CacheChanges{
		Written: map[string]string{"game-000.json": "stale row", "only-in-cache.json": "kept"},
	}); err != nil {
		t.Fatal(err)
	}

	syncEpic(t, conns, userID)

	if got := storedEpicSignIn(t, conns, userID); !maps.Equal(got, map[string]string{"user.json": epicUserJSON}) {
		t.Errorf("stored sign-in = %v, want user.json alone", got)
	}
	cache := cacheRows(t, userID)
	if len(cache) != files+1 {
		t.Errorf("cache has %d rows, want %d", len(cache), files+1)
	}
	if !strings.Contains(cache["game-000.json"], `"from":"sign-in"`) {
		t.Errorf("game-000.json = %q, want the sign-in's file to replace the row", cache["game-000.json"])
	}
	if cache["only-in-cache.json"] != "kept" {
		t.Errorf("only-in-cache.json = %q, want it kept", cache["only-in-cache.json"])
	}
	inserts := 0
	for _, q := range log.Queries() {
		if strings.Contains(q, old) {
			t.Errorf("a query carries the old ciphertext: %.120s…", q)
		}
		if strings.HasPrefix(q, `INSERT INTO "epic_metadata_cache"`) {
			inserts++
			// Each row names the user once.
			if n := strings.Count(q, userID); n > cacheBatchFiles {
				t.Errorf("one statement writes %d cache files, want at most %d", n, cacheBatchFiles)
			}
		}
	}
	if inserts < 4 {
		t.Errorf("%d cache inserts, want the %d files in at least 4", inserts, files)
	}

	before := len(log.Queries())
	syncEpic(t, conns, userID)
	for _, q := range log.Queries()[before:] {
		if strings.Contains(q, `"epic_metadata_cache"`) && !strings.HasPrefix(q, "SELECT") {
			t.Errorf("an unchanged cache was written: %.120s…", q)
		}
	}
}

// A reconnect during the sync that moves an old sign-in wins: the slimmed
// sign-in is dropped under the hash comparison, and the cache is still
// written.
func TestEpicSync_ReconnectDuringMoveWins(t *testing.T) {
	epictest.Install(t, epictest.Account{DisplayName: "Player", AccountID: "acct"})
	truncateAllTables(t)
	userID := seedUser(t)
	conns := NewConnections(testDB, testEncrypter(t), Clients{Epic: epicgamesstoresvc.NewClient(t.TempDir())})
	seedEpicSignIn(t, conns, userID, fullEpicSnapshot(2))
	adapter, err := conns.AdapterFactory()(context.Background(), "epic-games-store", syncConfig(t, userID, "epic-games-store"))
	if err != nil {
		t.Fatal(err)
	}
	reconnected := map[string]string{"user.json": `{"displayName":"Reconnected","refresh_token":"` + epictest.TokenGood + `"}`}
	if err := conns.Store(context.Background(), userID, "epic-games-store", reconnected); err != nil {
		t.Fatal(err)
	}

	if err := adapter.GetLibrary(context.Background(), 10, func([]storefrontadapter.ExternalGameEntry) error { return nil }); err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	if got := storedEpicSignIn(t, conns, userID); !maps.Equal(got, reconnected) {
		t.Errorf("stored sign-in = %v, want the reconnect kept", got)
	}
	if n := len(cacheRows(t, userID)); n != 2 {
		t.Errorf("cache has %d rows, want 2", n)
	}
}

// A reconnect that lands while legendary runs wins: the sync's refreshed
// sign-in is dropped under the hash comparison (#1722).
func TestEpicSync_ReconnectDuringRunWins(t *testing.T) {
	epictest.Install(t, epictest.Account{DisplayName: "Player", AccountID: "acct"})
	truncateAllTables(t)
	userID := seedUser(t)
	db, log := testdb.Logged(testDB)
	conns := NewConnections(db, testEncrypter(t), Clients{Epic: epicgamesstoresvc.NewClient(t.TempDir())})
	seedEpicSignIn(t, conns, userID, map[string]string{"user.json": epicUserJSON})
	reconnected := map[string]string{"user.json": `{"displayName":"Reconnected","refresh_token":"` + epictest.TokenGood + `"}`}
	saves := 0
	log.Before = func(q string) {
		// The first save of the sync's sign-in comes after legendary ran;
		// the reconnect commits just before it.
		if strings.HasPrefix(q, "UPDATE user_sync_configs SET storefront_credentials") {
			saves++
			if saves == 1 {
				if err := NewConnections(testDB, conns.encrypter, Clients{}).Store(context.Background(), userID, "epic-games-store", reconnected); err != nil {
					t.Errorf("reconnect: %v", err)
				}
			}
		}
	}

	syncEpic(t, conns, userID)

	if saves == 0 {
		t.Fatal("the sync saved no sign-in; the reconnect never ran")
	}
	if got := storedEpicSignIn(t, conns, userID); !maps.Equal(got, reconnected) {
		t.Errorf("stored sign-in = %v, want the reconnect kept", got)
	}
}

// A disconnect removes the cache; a reconnect keeps it; the admin reset
// removes every user's, the admin's included.
func TestEpicMetadataCache_Lifecycle(t *testing.T) {
	ctx := context.Background()
	truncateAllTables(t)
	userID := seedUser(t)
	other := seedUser(t)
	conns := NewConnections(testDB, testEncrypter(t), Clients{Epic: epicgamesstoresvc.NewClient(t.TempDir())})
	seed := func(user string) {
		t.Helper()
		if err := saveEpicMetadataCache(ctx, testDB, user, epicgamesstoresvc.CacheChanges{Written: map[string]string{"a.json": "a"}}); err != nil {
			t.Fatal(err)
		}
	}
	seed(userID)
	seed(other)

	if err := conns.Store(ctx, userID, "epic-games-store", map[string]string{"user.json": epicUserJSON}); err != nil {
		t.Fatal(err)
	}
	if len(cacheRows(t, userID)) != 1 {
		t.Error("a reconnect removed the cache")
	}
	if err := conns.DisconnectEpicGamesStore(ctx, userID); err != nil {
		t.Fatal(err)
	}
	if len(cacheRows(t, userID)) != 0 {
		t.Error("a disconnect kept the cache")
	}
	if len(cacheRows(t, other)) != 1 {
		t.Error("a disconnect removed another user's cache")
	}
	if err := DeleteAllEpicMetadataCaches(ctx, testDB); err != nil {
		t.Fatal(err)
	}
	if len(cacheRows(t, other)) != 0 {
		t.Error("DeleteAllEpicMetadataCaches kept a cache")
	}
}

// The adapter the sync builds lists Epic's Owned extras: the DLC legendary
// nests under each game in the library fetch it already ran, and an error,
// never a list, before that fetch completed (#2077).
func TestEpicSync_ListsOwnedExtras(t *testing.T) {
	epictest.Install(t, epictest.Account{DisplayName: "Player", AccountID: "acct"})
	truncateAllTables(t)
	userID := seedUser(t)
	conns := NewConnections(testDB, testEncrypter(t), Clients{Epic: epicgamesstoresvc.NewClient(t.TempDir())})
	seedEpicSignIn(t, conns, userID, map[string]string{"user.json": epicUserJSON})

	adapter, err := conns.AdapterFactory()(context.Background(), "epic-games-store", syncConfig(t, userID, "epic-games-store"))
	if err != nil {
		t.Fatalf("factory: %v", err)
	}
	lister, ok := adapter.(storefrontadapter.ExtraLister)
	if !ok {
		t.Fatal("the Epic adapter the sync builds does not list Owned extras")
	}
	if got, err := lister.GetOwnedExtras(context.Background()); err == nil {
		t.Fatalf("before the library fetch: extras = %+v, want an error", got)
	}
	if err := adapter.GetLibrary(context.Background(), 10, func([]storefrontadapter.ExternalGameEntry) error { return nil }); err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	extras, err := lister.GetOwnedExtras(context.Background())
	if err != nil {
		t.Fatalf("GetOwnedExtras: %v", err)
	}
	if len(extras) != 1 || extras[0].ExternalID != epictest.LibraryDLCAppName || extras[0].ParentExternalID != epictest.LibraryAppName {
		t.Fatalf("extras = %+v, want the fake's one DLC with its game as parent", extras)
	}
}
