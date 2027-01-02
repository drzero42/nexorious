package storefront

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

const (
	bnetGames    = `{"gameAccounts":[{"titleId":4280907,"localizedGameName":"The Outer Worlds 2","gameAccountStatus":null}]}`
	bnetClassics = `{"classicGames":[{"localizedGameName":"Diablo II","cdKeys":["SECRET-KEY"]}]}`
)

func libraryTitles(t *testing.T, a storefrontadapter.Adapter) []string {
	t.Helper()
	var titles []string
	if err := a.GetLibrary(context.Background(), 10, func(b []storefrontadapter.ExternalGameEntry) error {
		for _, e := range b {
			titles = append(titles, e.Title)
		}
		return nil
	}); err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	return titles
}

// A handed-over library is what the sync's adapter reads, with no sign-in
// stored and nothing of the CD keys kept.
func TestHandOverBattleNet_IsWhatTheSyncReads(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	conns := NewConnections(testDB, testEncrypter(t), Clients{})
	ctx := context.Background()

	if err := conns.HandOverBattleNet(ctx, userID, bnetGames, bnetClassics); err != nil {
		t.Fatalf("hand over: %v", err)
	}
	cfg := syncConfig(t, userID, "battle-net")
	if cfg.StorefrontCredentials != nil {
		t.Error("a hand-over must store no sign-in")
	}
	var stored string
	if err := testDB.NewRaw(`SELECT handed_over_library::text FROM user_sync_configs WHERE user_id = ?`, userID).Scan(ctx, &stored); err != nil {
		t.Fatal(err)
	}
	if want := `{"games": [{"id": "4280907", "title": "The Outer Worlds 2"}, {"id": "classic:diablo ii", "title": "Diablo II"}], "complete": true}`; stored != want {
		t.Errorf("stored library = %s, want %s", stored, want)
	}

	adapter, err := conns.AdapterFactory()(ctx, "battle-net", cfg)
	if err != nil {
		t.Fatalf("factory: %v", err)
	}
	titles := libraryTitles(t, adapter)
	if len(titles) != 2 || titles[0] != "The Outer Worlds 2" || titles[1] != "Diablo II" {
		t.Errorf("titles = %v", titles)
	}
	if adapter.(storefrontadapter.PartialLibrary).PartialLibrary() {
		t.Error("both lists were handed over: the library is not partial")
	}

	// One list: the later hand-over replaces the earlier one, and is partial.
	if err := conns.HandOverBattleNet(ctx, userID, bnetGames, ""); err != nil {
		t.Fatalf("hand over one list: %v", err)
	}
	adapter, err = conns.AdapterFactory()(ctx, "battle-net", syncConfig(t, userID, "battle-net"))
	if err != nil {
		t.Fatalf("factory: %v", err)
	}
	if titles := libraryTitles(t, adapter); len(titles) != 1 {
		t.Errorf("titles = %v, want only the one list's game", titles)
	}
	if !adapter.(storefrontadapter.PartialLibrary).PartialLibrary() {
		t.Error("one list was handed over: the library is partial")
	}
}

func TestHandOverBattleNet_RefusedTextStoresNothing(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	conns := NewConnections(testDB, testEncrypter(t), Clients{})
	ctx := context.Background()

	err := conns.HandOverBattleNet(ctx, userID, bnetGames, `<html>Log in</html>`)
	var pe *BattleNetPageError
	if !errors.As(err, &pe) || pe.Page != BattleNetClassicGames {
		t.Fatalf("err = %v, want a page error for the classic games", err)
	}
	if err := conns.HandOverBattleNet(ctx, userID, "", ""); !errors.Is(err, ErrBattleNetNothingHandedOver) {
		t.Fatalf("err = %v, want ErrBattleNetNothingHandedOver", err)
	}
	n, err := testDB.NewSelect().Table("user_sync_configs").Where("user_id = ?", userID).Count(ctx)
	if err != nil || n != 0 {
		t.Fatalf("sync config rows = %d (%v), want none", n, err)
	}
}

// Without a handed-over library the sync fails, and not as a refused sign-in:
// there is none to replace.
func TestBattleNetAdapter_NoLibraryIsNotACredentialsFailure(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	conns := NewConnections(testDB, testEncrypter(t), Clients{})
	ctx := context.Background()
	if err := conns.HandOverBattleNet(ctx, userID, bnetGames, bnetClassics); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordFetch(ctx, testDB, userID, "battle-net", "00000000-0000-0000-0000-000000000000", time.Now().UTC()); err != nil {
		t.Fatalf("record fetch: %v", err)
	}
	// The sync read it, so it is gone.
	_, err := conns.AdapterFactory()(ctx, "battle-net", syncConfig(t, userID, "battle-net"))
	if !errors.Is(err, ErrNoHandedOverLibrary) || errors.Is(err, storefrontadapter.ErrCredentials) {
		t.Fatalf("err = %v, want ErrNoHandedOverLibrary and no credentials failure", err)
	}
}

// Battle.net has no Connection: the sync route may not start it, and the
// scheduler never sees it, whatever frequency its row holds.
func TestBattleNet_NeverSyncsByItself(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	conns := NewConnections(testDB, testEncrypter(t), Clients{})
	ctx := context.Background()
	if err := conns.HandOverBattleNet(ctx, userID, bnetGames, bnetClassics); err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.NewRaw(`UPDATE user_sync_configs SET frequency = 'hourly' WHERE user_id = ?`, userID).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if err := conns.CanSync(ctx, userID, "battle-net"); !errors.Is(err, ErrHandedOver) {
		t.Errorf("CanSync = %v, want ErrHandedOver", err)
	}
	rows, err := conns.Schedulable(ctx, func(q *bun.SelectQuery) *bun.SelectQuery { return q })
	if err != nil || len(rows) != 0 {
		t.Errorf("schedulable = %+v (%v), want none", rows, err)
	}
	if !HandedOver("battle-net") || HandedOver("steam") {
		t.Error("HandedOver must be true for Battle.net only")
	}
}
