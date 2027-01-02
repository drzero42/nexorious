package humble

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	gohumble "github.com/drzero42/go-humblebundle"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

const testCookie = "ory_session_test=s3cret"

// fakeLibrary is a Humble library as go-humblebundle returns it. A field left
// zero serves testItems and testPurchases.
type fakeLibrary struct {
	t           *testing.T
	listErr     error            // fails Purchased
	purchaseErr map[string]error // purchase id → what Purchase fails with
	calls       int
}

func (f *fakeLibrary) Purchased(_ context.Context, cookie string) ([]gohumble.Item, error) {
	f.called(cookie)
	if f.listErr != nil {
		return nil, f.listErr
	}
	return testItems, nil
}

func (f *fakeLibrary) Purchase(_ context.Context, cookie, id string) (*gohumble.Purchase, error) {
	f.called(cookie)
	if err := f.purchaseErr[id]; err != nil {
		return nil, err
	}
	p, ok := testPurchases[id]
	if !ok {
		f.t.Errorf("purchase %s read: it has no DRM-free item", id)
		return nil, errors.New("no such purchase")
	}
	return &p, nil
}

func (f *fakeLibrary) called(cookie string) {
	f.calls++
	if cookie != testCookie {
		f.t.Errorf("Humble asked with cookie %q", cookie)
	}
}

// The library below follows a real one's shape (December 2026), with made-up
// ids. The Uplay launcher is made up from Monaco, as that library has none.
const (
	bookBundle     = "purchase-book-bundle"
	classicsReturn = "purchase-classics-return"
	brokenSword25  = "purchase-broken-sword-5-tier"
	indieBundle11  = "purchase-indie-bundle-11"
	almostGone     = "purchase-the-almost-gone"
	cryengine      = "purchase-cryengine-2018"
)

const drmFree = "download_drm_free"

var testItems = []gohumble.Item{
	{ID: "no-content", Title: "No Content", Type: drmFree, ContentID: "less_than_initial", ProductEntitlementID: bookBundle},
	{ID: "radicalized", Title: "Radicalized", Type: drmFree, ContentID: "radicalized", ProductEntitlementID: bookBundle},
	{ID: "bs5-classics", Title: "Broken Sword 5", Type: drmFree, ContentID: "brokensword5theserpentscurse", ProductEntitlementID: classicsReturn},
	{ID: "bs5-episode-1", Title: "Broken Sword 5 Episode 1", Type: drmFree, ContentID: "brokensword5theserpentscurse_android", ProductEntitlementID: brokenSword25},
	{ID: "bs5-tier", Title: "Broken Sword 5", Type: drmFree, ContentID: "brokensword5theserpentscurse", ProductEntitlementID: brokenSword25},
	{ID: "antichamber", Title: "Antichamber", Type: drmFree, ContentID: "antichamber", ProductEntitlementID: indieBundle11},
	{ID: "antichamber-ost", Title: "Antichamber Soundtracks", Type: drmFree, ContentID: "antichamber_soundtrack", ProductEntitlementID: indieBundle11},
	{ID: "monaco", Title: "Monaco", Type: drmFree, ContentID: "monaco", ProductEntitlementID: indieBundle11},
	{ID: "giana-comic", Title: "Giana Sisters: Twisted Dreams Exclusive Comic", Type: drmFree, ContentID: "gianasisters_twisteddreams_comic", ProductEntitlementID: indieBundle11},
	{ID: "almost-gone", Title: "The Almost Gone", Type: "steam", ContentID: "thealmostgone_bundle_steam", ProductEntitlementID: almostGone},
	{ID: "uplay", Title: "Uplay", Type: drmFree, ContentID: "uplayclient", ProductEntitlementID: indieBundle11},
	{ID: "bs1-documents", Title: "Broken Sword 1 Games Design Documents", Type: drmFree, ContentID: "broken_sword_1_games_design_documents_SY433", ProductEntitlementID: brokenSword25},
	{ID: "cryengine-samples", Title: "CRYENGINE V Samples", Type: drmFree, ContentID: "cryengine5_samples", ProductEntitlementID: cryengine},
	{ID: "climb-assets", Title: "Climb Asset Pack", Type: drmFree, ContentID: "climbassetpack", ProductEntitlementID: cryengine},
}

// downloads builds an entitlement's downloads from platform, file name pairs.
// An empty file name is a stub with nothing to download.
func downloads(pairs ...string) []gohumble.Download {
	var out []gohumble.Download
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, gohumble.Download{Platform: pairs[i], Files: []gohumble.File{{Web: pairs[i+1]}}})
	}
	return out
}

func entitlements(e ...gohumble.Entitlement) gohumble.Purchase {
	return gohumble.Purchase{Type: "bundle", Entitlements: gohumble.Entitlements{Downloads: e}}
}

var testPurchases = map[string]gohumble.Purchase{
	bookBundle: entitlements(
		gohumble.Entitlement{ID: "radicalized", Type: drmFree, Downloads: downloads("ebook", "radicalized.epub")},
		gohumble.Entitlement{ID: "no-content", Type: drmFree},
	),
	classicsReturn: entitlements(
		gohumble.Entitlement{ID: "bs5-classics", Type: drmFree, Downloads: downloads("windows", "BS5-win32.zip", "mac", "BS5-macos.zip")},
	),
	brokenSword25: entitlements(
		gohumble.Entitlement{ID: "bs5-episode-1", Type: drmFree, Downloads: downloads("android", "BS5_EP1.apk")},
		// On the purchase's page, not in the list.
		gohumble.Entitlement{ID: "bs5-ost", Type: drmFree, Downloads: downloads("audio", "BS5_soundtrack_MP3.zip")},
		// A stub for Windows, which is no download.
		gohumble.Entitlement{ID: "bs5-tier", Type: drmFree, Downloads: downloads("windows", "", "mac", "BS5-macos.zip", "linux", "BS5-linux.tar.xz")},
		gohumble.Entitlement{ID: "bs1-documents", Type: drmFree, Downloads: downloads("windows", "1._BS1.zip")},
	),
	indieBundle11: entitlements(
		gohumble.Entitlement{ID: "antichamber-ost", Type: drmFree, Downloads: downloads("audio", "antichamber_ost_mp3.zip")},
		gohumble.Entitlement{ID: "monaco", Type: drmFree, Downloads: downloads("linux", "Monaco-Linux.sh", "mac", "Monaco-Mac.dmg", "windows", "Monaco-win.exe")},
		gohumble.Entitlement{ID: "giana-comic", Type: drmFree, Downloads: downloads("ebook", "GIANA_SISTERS-COMIC.pdf")},
		gohumble.Entitlement{ID: "antichamber", Type: drmFree, Downloads: downloads("linux", "antichamber_linux.sh", "mac", "antichamber_mac.dmg", "windows", "antichamber_windows.exe")},
		gohumble.Entitlement{ID: "uplay", Type: drmFree, Downloads: downloads("linux", "Monaco-Linux.sh", "mac", "Monaco-Mac.dmg", "windows", "Monaco-win.exe")},
	),
	cryengine: entitlements(
		gohumble.Entitlement{ID: "cryengine-samples", Type: drmFree, Downloads: downloads("windows", "cryengine5_samples.zip")},
		gohumble.Entitlement{ID: "climb-assets", Type: drmFree, Downloads: downloads("windows", "climbassetpack_cryengine.zip")},
	),
}

func readAll(t *testing.T, lib *fakeLibrary, cookie string, batchSize int) ([]storefrontadapter.ExternalGameEntry, []int, error) {
	t.Helper()
	lib.t = t
	a := &Adapter{library: lib, cookie: cookie}
	var games []storefrontadapter.ExternalGameEntry
	var batches []int
	err := a.GetLibrary(context.Background(), batchSize, func(b []storefrontadapter.ExternalGameEntry) error {
		games = append(games, b...)
		batches = append(batches, len(b))
		return nil
	})
	return games, batches, err
}

func TestGetLibrary(t *testing.T) {
	type game struct {
		id, title string
		platforms []string
	}
	// The purchases are read in list order, and a purchase's games in its
	// page's. A soundtrack, a comic, the ebook, an item without downloads, the
	// Steam key (whose purchase is not read), the launcher, the CRYENGINE
	// samples and asset pack, Broken Sword 1's design documents (in the same
	// purchase as Broken Sword 5) and a purchase's item the list does not hold
	// are not games. Broken Sword 5, in two purchases, is one game with the
	// platforms of both, and its stub for Windows in the second adds nothing.
	want := []game{
		{"brokensword5theserpentscurse", "Broken Sword 5", []string{"pc-windows", "mac", "pc-linux"}},
		{"brokensword5theserpentscurse_android", "Broken Sword 5 Episode 1", []string{"android"}},
		{"monaco", "Monaco", []string{"pc-linux", "mac", "pc-windows"}},
		{"antichamber", "Antichamber", []string{"pc-linux", "mac", "pc-windows"}},
	}
	games, batches, err := readAll(t, &fakeLibrary{}, testCookie, 3)
	if err != nil {
		t.Fatal(err)
	}
	var got []game
	for _, g := range games {
		got = append(got, game{g.ExternalID, g.Title, g.Platforms})
		if g.OwnershipStatus != "owned" {
			t.Errorf("%s: ownership %q", g.ExternalID, g.OwnershipStatus)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i].id != want[i].id || got[i].title != want[i].title || !slices.Equal(got[i].platforms, want[i].platforms) {
			t.Errorf("game %d = %v, want %v", i, got[i], want[i])
		}
	}
	if !slices.Equal(batches, []int{3, 1}) {
		t.Errorf("batches %v, want [3 1]", batches)
	}
}

func TestGetLibraryFailures(t *testing.T) {
	rateLimited := &gohumble.RateLimitError{Call: "read the library list"}
	siteChanged := fmt.Errorf("%w: the library list answer has no results", gohumble.ErrSiteChanged)
	plain := errors.New("humblebundle: read the purchase: unexpected status 500")
	for _, tc := range []struct {
		name   string
		cookie string
		lib    *fakeLibrary
		want   error // nil: a failure that is none of the sync's own
	}{
		{name: "a bare _simpleauth_sess value is refused without calling Humble", cookie: "eyJhbGciOi.old", lib: &fakeLibrary{}, want: storefrontadapter.ErrCredentials},
		{name: "Humble rejects the session for the list", lib: &fakeLibrary{listErr: gohumble.ErrSessionRejected}, want: storefrontadapter.ErrCredentials},
		{name: "Humble rejects the session for a purchase", lib: &fakeLibrary{purchaseErr: map[string]error{indieBundle11: gohumble.ErrSessionRejected}}, want: storefrontadapter.ErrCredentials},
		{name: "the list cannot be read", lib: &fakeLibrary{listErr: siteChanged}, want: storefrontadapter.ErrSiteChanged},
		{name: "a purchase cannot be read", lib: &fakeLibrary{purchaseErr: map[string]error{classicsReturn: siteChanged}}, want: storefrontadapter.ErrSiteChanged},
		{name: "the list is rate limited", lib: &fakeLibrary{listErr: rateLimited}, want: storefrontadapter.ErrRateLimited},
		{name: "a purchase is rate limited", lib: &fakeLibrary{purchaseErr: map[string]error{cryengine: rateLimited}}, want: storefrontadapter.ErrRateLimited},
		{name: "a purchase fails", lib: &fakeLibrary{purchaseErr: map[string]error{cryengine: plain}}},
		{name: "the sync is cancelled while rate limited", lib: &fakeLibrary{listErr: &gohumble.RateLimitError{Call: "read the library list", Cause: context.Canceled}}, want: context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cookie := tc.cookie
			if cookie == "" {
				cookie = testCookie
			}
			_, batches, err := readAll(t, tc.lib, cookie, 10)
			own := []error{storefrontadapter.ErrCredentials, storefrontadapter.ErrSiteChanged, storefrontadapter.ErrRateLimited}
			if err == nil {
				t.Fatal("no error")
			}
			for _, e := range own {
				if errors.Is(err, e) != (e == tc.want) {
					t.Errorf("err = %v; is %v: %t", err, e, errors.Is(err, e))
				}
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
			if batches != nil {
				t.Errorf("yielded %v before failing", batches)
			}
			if tc.cookie != "" && tc.lib.calls != 0 {
				t.Errorf("Humble was called %d times", tc.lib.calls)
			}
		})
	}
}
