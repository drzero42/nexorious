package epicgamesstore

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"testing"
	"time"

	epicgames "github.com/drzero42/go-epicgames"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// fakeEpic stands in for go-epicgames. Its library is described by things;
// the launcher assets and the store's library list are made from them.
type fakeEpic struct {
	things []fakeThing

	freshErr  error
	renewed   bool // Fresh renews
	renewErr  error
	assetsErr []error // one per LauncherAssets call, then nil
	// storeErr fails the store's library list, which then gives the first
	// storeGives records.
	storeErr   error
	storeGives int
	catalogErr error
	totals     map[string]int // AchievementTotals, by namespace
	totalsErr  error
	unlocked   map[string]*int // PlayerAchievementTotals: nil value, no record
	playerErr  error
	offers     func(namespace string) ([]epicgames.Offer, error)

	calls       []string
	usedSignIns []string // the access token of each LauncherAssets call
}

// fakeThing is one thing the account can install.
type fakeThing struct {
	app, namespace, id, title string
	categories                []string
	mainGame                  string
	total                     int
	notInStore                bool // the store's list has no catalog item for it
	notInCatalog              bool
}

func (f *fakeEpic) SignIn(context.Context, string) (epicgames.SignIn, error) {
	return epicgames.SignIn{}, errors.New("not used")
}

func (f *fakeEpic) Fresh(_ context.Context, s epicgames.SignIn) (epicgames.SignIn, bool, error) {
	f.calls = append(f.calls, "fresh")
	if f.freshErr != nil {
		return s, false, f.freshErr
	}
	if f.renewed {
		return renewedSignIn(), true, nil
	}
	return s, false, nil
}

func (f *fakeEpic) Renew(context.Context, epicgames.SignIn) (epicgames.SignIn, error) {
	f.calls = append(f.calls, "renew")
	if f.renewErr != nil {
		return epicgames.SignIn{}, f.renewErr
	}
	return renewedSignIn(), nil
}

func (f *fakeEpic) LauncherAssets(_ context.Context, s epicgames.SignIn, platform string) ([]epicgames.Asset, error) {
	f.calls = append(f.calls, "assets:"+platform)
	f.usedSignIns = append(f.usedSignIns, s.AccessToken)
	if len(f.assetsErr) > 0 {
		err := f.assetsErr[0]
		f.assetsErr = f.assetsErr[1:]
		if err != nil {
			return nil, err
		}
	}
	assets := make([]epicgames.Asset, 0, len(f.things))
	for _, t := range f.things {
		assets = append(assets, epicgames.Asset{AppName: t.app, Namespace: t.namespace, CatalogItemID: t.id})
	}
	return assets, nil
}

func (f *fakeEpic) StoreLibrary(context.Context, epicgames.SignIn, epicgames.StoreLibraryParams) ([]epicgames.StoreLibraryRecord, error) {
	f.calls = append(f.calls, "store-library")
	var records []epicgames.StoreLibraryRecord
	for i, t := range f.things {
		if f.storeErr != nil && i >= f.storeGives {
			break
		}
		r := epicgames.StoreLibraryRecord{Namespace: t.namespace, CatalogItemID: t.id, AppName: t.app}
		if !t.notInStore {
			item := &epicgames.StoreCatalogItem{ID: t.id, Namespace: t.namespace, Title: t.title}
			for _, c := range t.categories {
				item.Categories = append(item.Categories, epicgames.Category{Path: c})
			}
			if t.mainGame != "" {
				item.MainGameItem = &epicgames.StoreItemRef{ID: t.mainGame}
			}
			r.CatalogItem = item
			if t.total > 0 {
				r.Achievements = &epicgames.GameAchievements{TotalAchievements: t.total}
			}
		}
		records = append(records, r)
	}
	return records, f.storeErr
}

func (f *fakeEpic) CatalogItems(_ context.Context, _ epicgames.SignIn, namespace string, ids []string, p epicgames.CatalogParams) (map[string]epicgames.CatalogItem, error) {
	f.calls = append(f.calls, "catalog:"+namespace)
	if f.catalogErr != nil {
		return nil, f.catalogErr
	}
	if !p.MainGameDetails {
		return nil, errors.New("catalog asked without main game details: a DLC cannot be told from a game")
	}
	items := map[string]epicgames.CatalogItem{}
	for _, t := range f.things {
		if t.namespace != namespace || !slices.Contains(ids, t.id) || t.notInCatalog {
			continue
		}
		item := epicgames.CatalogItem{ID: t.id, Namespace: t.namespace, Title: t.title}
		for _, c := range t.categories {
			item.Categories = append(item.Categories, epicgames.Category{Path: c})
		}
		if t.mainGame != "" {
			item.MainGameItem = &epicgames.CatalogItem{ID: t.mainGame}
		}
		items[t.id] = item
	}
	return items, nil
}

func (f *fakeEpic) AchievementTotals(_ context.Context, _ epicgames.SignIn, namespaces []string) (map[string]*epicgames.GameAchievements, error) {
	f.calls = append(f.calls, "totals")
	out := map[string]*epicgames.GameAchievements{}
	for _, ns := range namespaces {
		if n, ok := f.totals[ns]; ok {
			out[ns] = &epicgames.GameAchievements{TotalAchievements: n}
		}
	}
	return out, f.totalsErr
}

func (f *fakeEpic) PlayerAchievementTotals(_ context.Context, _ epicgames.SignIn, namespaces []string) (map[string][]epicgames.PlayerRecord, error) {
	f.calls = append(f.calls, fmt.Sprintf("player:%d", len(namespaces)))
	out := map[string][]epicgames.PlayerRecord{}
	for _, ns := range namespaces {
		u, ok := f.unlocked[ns]
		switch {
		case !ok:
		case u == nil:
			out[ns] = nil
		default:
			out[ns] = []epicgames.PlayerRecord{{SandboxID: ns, TotalUnlocked: *u}}
		}
	}
	return out, f.playerErr
}

func (f *fakeEpic) Offers(_ context.Context, _ epicgames.SignIn, namespace string, _ epicgames.OfferParams) ([]epicgames.Offer, error) {
	if f.offers == nil {
		return nil, nil
	}
	return f.offers(namespace)
}

func storedSignIn() SignIn {
	return SignIn{AccessToken: "stored-access", RefreshToken: "stored-refresh", DisplayName: "Player"}
}

func renewedSignIn() SignIn {
	return SignIn{AccessToken: "renewed-access", RefreshToken: "renewed-refresh", DisplayName: "Player"}
}

// synced is what one GetLibrary handed on.
type synced struct {
	games   map[string]storefrontadapter.ExternalGameEntry
	order   []string
	batches []int
	extras  []storefrontadapter.OwnedExtra
	stored  []SignIn
	err     error
}

func sync(t *testing.T, fake *fakeEpic, signIn SignIn) synced {
	t.Helper()
	return syncCtx(t, context.Background(), fake, signIn)
}

func syncCtx(t *testing.T, ctx context.Context, fake *fakeEpic, signIn SignIn) synced {
	t.Helper()
	out := synced{games: map[string]storefrontadapter.ExternalGameEntry{}}
	a := NewAdapter(&Client{api: fake}, "user1", signIn, func(s SignIn) error {
		out.stored = append(out.stored, s)
		return nil
	})
	out.err = a.GetLibrary(ctx, 10, func(batch []storefrontadapter.ExternalGameEntry) error {
		out.batches = append(out.batches, len(batch))
		for _, e := range batch {
			out.games[e.ExternalID] = e
			out.order = append(out.order, e.ExternalID)
		}
		return nil
	})
	extras, extrasErr := a.GetOwnedExtras(ctx)
	if (out.err == nil) != (extrasErr == nil) {
		t.Errorf("GetLibrary error %v, GetOwnedExtras error %v: extras are listed exactly when the library is", out.err, extrasErr)
	}
	out.extras = extras
	return out
}

func TestEpicAdapter_SortsTheLibraryIntoGamesAndOwnedExtras(t *testing.T) {
	fake := &fakeEpic{things: []fakeThing{
		{app: "game", namespace: "ns1", id: "c-game", title: "Racer", categories: []string{"games", "applications"}},
		{app: "dlc", namespace: "ns1", id: "c-dlc", title: "Racer: Night Tracks", categories: []string{"addons"}, mainGame: "c-game"},
		{app: "orphan", namespace: "ns2", id: "c-orphan", title: "Lost Tracks", mainGame: "c-not-owned"},
		{app: "mod", namespace: "ns3", id: "c-mod", title: "Racer Mod", categories: []string{"mods"}},
		{app: "tool", namespace: "ns4", id: "c-tool", title: "Racer Editor", categories: []string{"software", "applications"}},
		{app: "tool-dlc", namespace: "ns4", id: "c-tool-dlc", title: "Editor Pack", mainGame: "c-tool"},
		{app: "ost", namespace: "ns5", id: "c-ost", title: "Racer Music", categories: []string{"games", "digitalextras"}},
		{app: "plugin", namespace: "ue", id: "c-ue", title: "Engine Plugin", categories: []string{"plugins"}},
		{app: "bare", namespace: "ns6", id: "c-bare", title: "No Categories"},
		{app: "game", namespace: "ns1", id: "c-game", title: "Racer", categories: []string{"games"}}, // listed twice
		{app: "soundtrack", namespace: "ns7", id: "c-st", title: "Racer Soundtrack", categories: []string{"games"}},
	}}
	got := sync(t, fake, storedSignIn())
	if got.err != nil {
		t.Fatalf("GetLibrary: %v", got.err)
	}
	if want := []string{"game", "bare", "soundtrack"}; !slices.Equal(got.order, want) {
		t.Errorf("games = %v, want %v", got.order, want)
	}
	g := got.games["game"]
	if g.Title != "Racer" || g.SourceMetadata["namespace"] != "ns1" || !slices.Equal(g.Platforms, []string{"pc-windows"}) || g.NotAGame {
		t.Errorf("game = %+v", g)
	}
	// Epic tags some extras only as games; the name marks them.
	if !got.games["soundtrack"].NotAGame {
		t.Error("a game named a soundtrack is not marked NotAGame")
	}
	wantExtras := []storefrontadapter.OwnedExtra{
		{ExternalID: "dlc", Title: "Racer: Night Tracks", Platforms: []string{"pc-windows"}, OwnershipStatus: "owned", ParentExternalID: "game", ParentTitle: "Racer"},
		// The DLC of a thing that is not a game is still an Owned extra.
		{ExternalID: "tool-dlc", Title: "Editor Pack", Platforms: []string{"pc-windows"}, OwnershipStatus: "owned", ParentExternalID: "tool", ParentTitle: "Racer Editor"},
	}
	if len(got.extras) != len(wantExtras) {
		t.Fatalf("extras = %+v, want %+v", got.extras, wantExtras)
	}
	for i, want := range wantExtras {
		e := got.extras[i]
		if e.ExternalID != want.ExternalID || e.Title != want.Title || e.ParentExternalID != want.ParentExternalID ||
			e.ParentTitle != want.ParentTitle || e.OwnershipStatus != want.OwnershipStatus || !slices.Equal(e.Platforms, want.Platforms) {
			t.Errorf("extra %d = %+v, want %+v", i, e, want)
		}
	}
	if slices.Contains(fake.calls, "totals") || slices.ContainsFunc(fake.calls, func(c string) bool { return len(c) > 8 && c[:8] == "catalog:" }) {
		t.Errorf("calls = %v: the catalog is asked only for what the store library left out", fake.calls)
	}
	if fake.calls[1] != "assets:Windows" {
		t.Errorf("calls = %v: the library is the Windows launcher assets", fake.calls)
	}
}

func TestEpicAdapter_HandsTheLibraryOnInBatchesOfTen(t *testing.T) {
	fake := &fakeEpic{}
	for i := range 23 {
		fake.things = append(fake.things, fakeThing{app: fmt.Sprintf("app%d", i), namespace: fmt.Sprintf("ns%d", i), id: fmt.Sprintf("c%d", i), title: fmt.Sprintf("Game %d", i)})
	}
	got := sync(t, fake, storedSignIn())
	if got.err != nil || !slices.Equal(got.batches, []int{10, 10, 3}) {
		t.Errorf("batches = %v, err = %v; want 10, 10, 3", got.batches, got.err)
	}
}

// What the store's library list does not describe is asked of the catalog:
// one record it failed on, or everything when the store fails.
func TestEpicAdapter_AsksTheCatalogForWhatTheStoreLeftOut(t *testing.T) {
	things := func() []fakeThing {
		return []fakeThing{
			{app: "game", namespace: "ns1", id: "c-game", title: "Racer", categories: []string{"games"}, total: 12},
			{app: "dlc", namespace: "ns1", id: "c-dlc", title: "Night Tracks", mainGame: "c-game"},
			{app: "other", namespace: "ns2", id: "c-other", title: "Sailor", categories: []string{"games"}, total: 5},
			{app: "tool", namespace: "ns3", id: "c-tool", title: "Editor", categories: []string{"software"}},
		}
	}
	check := func(t *testing.T, got synced) {
		t.Helper()
		if got.err != nil {
			t.Fatalf("GetLibrary: %v", got.err)
		}
		if want := []string{"game", "other"}; !slices.Equal(got.order, want) {
			t.Errorf("games = %v, want %v", got.order, want)
		}
		if got.games["other"].Title != "Sailor" {
			t.Errorf("title from the catalog = %q, want Sailor", got.games["other"].Title)
		}
		if len(got.extras) != 1 || got.extras[0].ExternalID != "dlc" || got.extras[0].ParentExternalID != "game" {
			t.Errorf("extras = %+v, want the DLC under its game", got.extras)
		}
	}

	t.Run("one record without its catalog item", func(t *testing.T) {
		fake := &fakeEpic{things: things(), totals: map[string]int{"ns2": 5}, unlocked: map[string]*int{"ns1": new(3), "ns2": new(1)}}
		fake.things[2].notInStore = true
		fake.storeErr = errors.New("catalogItem: socket hang up")
		fake.storeGives = len(fake.things)
		got := sync(t, fake, storedSignIn())
		check(t, got)
		if !slices.Contains(fake.calls, "catalog:ns2") || slices.Contains(fake.calls, "catalog:ns1") {
			t.Errorf("calls = %v: only the namespace the store left out is asked of the catalog", fake.calls)
		}
		// Its total comes from the achievement totals, since the catalog
		// has none.
		if o := got.games["other"]; o.AchievementsTotal == nil || *o.AchievementsTotal != 5 || *o.AchievementsUnlocked != 1 {
			t.Errorf("other's achievements = %v/%v, want 1/5", o.AchievementsUnlocked, o.AchievementsTotal)
		}
	})

	t.Run("the store fails after its first record", func(t *testing.T) {
		fake := &fakeEpic{things: things(), storeErr: errors.New("store down"), storeGives: 1}
		check(t, sync(t, fake, storedSignIn()))
	})

	t.Run("the catalog fails too", func(t *testing.T) {
		fake := &fakeEpic{things: things(), storeErr: errors.New("store down"), catalogErr: errors.New("catalog down")}
		got := sync(t, fake, storedSignIn())
		if got.err == nil || len(got.games) != 0 {
			t.Errorf("err = %v, games = %d: a library Epic did not describe whole is never handed on", got.err, len(got.games))
		}
	})

	t.Run("the catalog has no item for a thing", func(t *testing.T) {
		fake := &fakeEpic{things: things()}
		fake.things[2].notInStore, fake.things[2].notInCatalog = true, true
		got := sync(t, fake, storedSignIn())
		if got.err != nil || !slices.Equal(got.order, []string{"game"}) {
			t.Errorf("games = %v, err = %v; want the thing the catalog does not have left out", got.order, got.err)
		}
	})
}

func TestEpicAdapter_Achievements(t *testing.T) {
	things := []fakeThing{
		{app: "played", namespace: "ns1", id: "c1", title: "Played", total: 20},
		{app: "second", namespace: "ns1", id: "c1b", title: "Played Too", total: 20},
		{app: "no-record", namespace: "ns2", id: "c2", title: "No Record", total: 8},
		{app: "not-answered", namespace: "ns3", id: "c3", title: "Not Answered", total: 4},
		{app: "none", namespace: "ns4", id: "c4", title: "No Achievements"},
		{app: "zero", namespace: "ns5", id: "c5", title: "Unlocked None", total: 6},
	}
	counts := func(e storefrontadapter.ExternalGameEntry) string {
		if e.AchievementsUnlocked == nil || e.AchievementsTotal == nil {
			if e.AchievementsUnlocked != nil || e.AchievementsTotal != nil {
				return "half"
			}
			return "none"
		}
		return fmt.Sprintf("%d/%d", *e.AchievementsUnlocked, *e.AchievementsTotal)
	}

	t.Run("counts per namespace", func(t *testing.T) {
		fake := &fakeEpic{things: things, unlocked: map[string]*int{"ns1": new(7), "ns2": nil, "ns5": new(0)}}
		got := sync(t, fake, storedSignIn())
		if got.err != nil {
			t.Fatalf("GetLibrary: %v", got.err)
		}
		want := map[string]string{"played": "7/20", "second": "7/20", "no-record": "none", "not-answered": "none", "none": "none", "zero": "0/6"}
		for app, w := range want {
			if c := counts(got.games[app]); c != w {
				t.Errorf("%s: counts = %s, want %s", app, c, w)
			}
		}
		// Only the namespaces with a game that has achievements are asked.
		if !slices.Contains(fake.calls, "player:4") {
			t.Errorf("calls = %v, want the player's records asked for 4 namespaces", fake.calls)
		}
	})

	t.Run("a failure keeps what Epic answered and the sync succeeds", func(t *testing.T) {
		fake := &fakeEpic{things: things, unlocked: map[string]*int{"ns1": new(7)}, playerErr: epicgames.ErrRateLimited}
		got := sync(t, fake, storedSignIn())
		if got.err != nil {
			t.Fatalf("GetLibrary: %v", got.err)
		}
		if c := counts(got.games["played"]); c != "7/20" {
			t.Errorf("played: counts = %s, want 7/20", c)
		}
		if c := counts(got.games["zero"]); c != "none" {
			t.Errorf("zero: counts = %s, want none", c)
		}
	})

	t.Run("no game has achievements", func(t *testing.T) {
		fake := &fakeEpic{things: []fakeThing{{app: "none", namespace: "ns4", id: "c4", title: "No Achievements"}}}
		if got := sync(t, fake, storedSignIn()); got.err != nil || slices.ContainsFunc(fake.calls, func(c string) bool { return c[:3] == "pla" }) {
			t.Errorf("calls = %v, err = %v: the player's records are not asked for", fake.calls, got.err)
		}
	})
}

func TestEpicAdapter_SignIn(t *testing.T) {
	library := []fakeThing{{app: "game", namespace: "ns1", id: "c1", title: "Racer"}}

	t.Run("a stored value without a refresh token is a credentials failure, and Epic is not asked", func(t *testing.T) {
		fake := &fakeEpic{things: library}
		got := sync(t, fake, SignIn{})
		if !errors.Is(got.err, storefrontadapter.ErrCredentials) || len(fake.calls) != 0 {
			t.Errorf("err = %v, calls = %v", got.err, fake.calls)
		}
	})

	t.Run("a good sign-in is not stored again", func(t *testing.T) {
		fake := &fakeEpic{things: library}
		got := sync(t, fake, storedSignIn())
		if got.err != nil || len(got.stored) != 0 || !slices.Equal(fake.usedSignIns, []string{"stored-access"}) {
			t.Errorf("err = %v, stored = %d, used = %v", got.err, len(got.stored), fake.usedSignIns)
		}
	})

	t.Run("a renewed sign-in is stored and used", func(t *testing.T) {
		fake := &fakeEpic{things: library, renewed: true}
		got := sync(t, fake, storedSignIn())
		if got.err != nil || len(got.stored) != 1 || got.stored[0].RefreshToken != "renewed-refresh" ||
			!slices.Equal(fake.usedSignIns, []string{"renewed-access"}) {
			t.Errorf("err = %v, stored = %+v, used = %v", got.err, got.stored, fake.usedSignIns)
		}
	})

	for _, refusal := range []error{epicgames.ErrSignInAgain, epicgames.ErrCorrectiveAction} {
		t.Run("Epic no longer renews it: "+refusal.Error(), func(t *testing.T) {
			fake := &fakeEpic{things: library, freshErr: refusal}
			got := sync(t, fake, storedSignIn())
			if !errors.Is(got.err, storefrontadapter.ErrCredentials) || len(got.stored) != 0 {
				t.Errorf("err = %v, stored = %d; want a credentials failure and nothing stored", got.err, len(got.stored))
			}
		})
	}

	t.Run("an access token Epic ended early is renewed once", func(t *testing.T) {
		fake := &fakeEpic{things: library, assetsErr: []error{epicgames.ErrUnauthorized}}
		got := sync(t, fake, storedSignIn())
		if got.err != nil || len(got.stored) != 1 || !slices.Equal(fake.usedSignIns, []string{"stored-access", "renewed-access"}) {
			t.Errorf("err = %v, stored = %d, used = %v", got.err, len(got.stored), fake.usedSignIns)
		}
	})

	t.Run("an access token Epic ended early, and a refused renewal", func(t *testing.T) {
		fake := &fakeEpic{things: library, assetsErr: []error{epicgames.ErrUnauthorized}, renewErr: epicgames.ErrSignInAgain}
		if got := sync(t, fake, storedSignIn()); !errors.Is(got.err, storefrontadapter.ErrCredentials) {
			t.Errorf("err = %v, want a credentials failure", got.err)
		}
	})

	t.Run("a renewed token Epic refuses too is not a credentials failure", func(t *testing.T) {
		fake := &fakeEpic{things: library, assetsErr: []error{epicgames.ErrUnauthorized, epicgames.ErrUnauthorized}}
		got := sync(t, fake, storedSignIn())
		if got.err == nil || errors.Is(got.err, storefrontadapter.ErrCredentials) {
			t.Errorf("err = %v, want a failure that does not ask the user to reconnect", got.err)
		}
	})
}

func TestEpicAdapter_LibraryFailures(t *testing.T) {
	library := []fakeThing{{app: "game", namespace: "ns1", id: "c1", title: "Racer"}}
	lookup := &epicgames.UnreachableError{Service: epicgames.ServiceLauncher, Call: "launcher assets",
		Err: &net.OpError{Op: "dial", Err: &net.DNSError{Err: "server misbehaving", Name: "launcher.example", IsTemporary: true}}}
	cases := []struct {
		name string
		err  error
		want error
	}{
		{"a rate limit", &epicgames.RateLimitError{Service: epicgames.ServiceLauncher, Waited: 2 * time.Minute, Answer: &epicgames.Error{Status: 429}}, storefrontadapter.ErrRateLimited},
		{"a failed name lookup", lookup, storefrontadapter.ErrNameLookup},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeEpic{things: library, assetsErr: []error{tc.err}}
			got := sync(t, fake, storedSignIn())
			if !errors.Is(got.err, tc.want) || errors.Is(got.err, storefrontadapter.ErrCredentials) {
				t.Errorf("err = %v, want %v", got.err, tc.want)
			}
		})
	}

	t.Run("a cancelled sync fails with the context's error alone", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		fake := &fakeEpic{things: library, storeErr: context.Canceled}
		got := syncCtx(t, ctx, fake, storedSignIn())
		if !errors.Is(got.err, context.Canceled) || len(got.games) != 0 {
			t.Errorf("err = %v, games = %d", got.err, len(got.games))
		}
	})
}
