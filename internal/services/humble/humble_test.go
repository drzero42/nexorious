package humble

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/time/rate"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// The fixtures in testdata are scrubbed captures of Humble's site (December
// 2026): ids replaced, the signed-in user's data removed, and each answer
// trimmed to the items the tests need. The list's Uplay item, and its
// entitlement in purchase-indie-bundle-11.txt, are made up from Monaco's, as
// the captured library has no launcher.

const (
	testCookie   = "ory_session_test=s3cret"
	testActionID = "60cf7d8478a9b642869857102565ad8cc7ba97ab0e"
)

// purchaseFixtures maps a purchase id in list.txt to its detail page.
var purchaseFixtures = map[string]string{
	"00000000-0000-4000-8000-000000000003": "purchase-book-bundle.txt",
	"00000000-0000-4000-8000-000000000006": "purchase-classics-return-bundle.txt",
	"00000000-0000-4000-8000-000000000008": "purchase-broken-sword-5-tier.txt",
	"00000000-0000-4000-8000-000000000011": "purchase-indie-bundle-11.txt",
	"00000000-0000-4000-8000-000000000053": "purchase-cryengine-bundle-2018.txt",
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fakeSite serves the fixtures the way Humble's site answers. A field left
// zero serves the capture; set, it replaces that answer.
type fakeSite struct {
	t            *testing.T
	libraryPage  []byte            // GET /home/library
	listAnswer   []byte            // the list action's answer
	purchasePage map[string][]byte // purchase id → detail page
	purchaseCode int               // status of every detail page
	pageSize     int               // the client's list page size; 0 keeps the default
	actionID     string            // the list action Humble knows; "" is the capture's
	requests     atomic.Int32
}

func (f *fakeSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.requests.Add(1)
	if r.Header.Get("User-Agent") != userAgent {
		w.WriteHeader(http.StatusForbidden) // as Humble's Cloudflare does
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/sessions/whoami":
		if r.Header.Get("Cookie") != testCookie {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"id":"x","active":true,"expires_at":"2027-02-26T11:49:49Z"}`))
	case r.Method == http.MethodGet && r.URL.Path == "/home/library":
		f.needCookie(r)
		if f.libraryPage != nil {
			_, _ = w.Write(f.libraryPage)
			return
		}
		_, _ = w.Write(fixture(f.t, "library.html"))
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/_next/static/chunks/"):
		b, err := os.ReadFile(filepath.Join("testdata", "chunks", filepath.Base(r.URL.Path)))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	case r.Method == http.MethodPost && r.URL.Path == "/home/library":
		f.needCookie(r)
		f.serveList(w, r)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/home/library/"):
		f.needCookie(r)
		if r.Header.Get("RSC") != "1" {
			f.t.Errorf("detail page requested without RSC: 1")
		}
		if !r.URL.Query().Has("_rsc") {
			http.Redirect(w, r, r.URL.Path+"?_rsc=abc", http.StatusTemporaryRedirect)
			return
		}
		if f.purchaseCode != 0 {
			w.WriteHeader(f.purchaseCode)
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/home/library/")
		if b, ok := f.purchasePage[id]; ok {
			_, _ = w.Write(b)
			return
		}
		_, _ = w.Write(fixture(f.t, purchaseFixtures[id]))
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL)
		http.NotFound(w, r)
	}
}

func (f *fakeSite) needCookie(r *http.Request) {
	if r.Header.Get("Cookie") != testCookie {
		f.t.Errorf("%s %s sent cookie %q", r.Method, r.URL.Path, r.Header.Get("Cookie"))
	}
}

// serveList answers the list action. The form's _1_ fields must come before
// "0" (Humble ignores them otherwise), and it pages the capture by the
// form's page and limit.
func (f *fakeSite) serveList(w http.ResponseWriter, r *http.Request) {
	known := testActionID
	if f.actionID != "" {
		known = f.actionID
	}
	if r.Header.Get("Next-Action") != known {
		w.Header().Set("X-Nextjs-Action-Not-Found", "1")
		w.WriteHeader(http.StatusConflict)
		return
	}
	mr, err := r.MultipartReader()
	if err != nil {
		f.t.Fatalf("list form: %v", err)
	}
	var names []string
	form := map[string]string{}
	for {
		p, err := mr.NextPart()
		if err != nil {
			break
		}
		var b strings.Builder
		buf := make([]byte, 512)
		for {
			n, err := p.Read(buf)
			b.Write(buf[:n])
			if err != nil {
				break
			}
		}
		names = append(names, p.FormName())
		form[p.FormName()] = b.String()
	}
	if names[len(names)-1] != "0" || form["0"] != `[null,"$K1"]` {
		f.t.Errorf("list form fields %v, field 0 %q; want the _1_ fields, then 0", names, form["0"])
	}
	if f.listAnswer != nil {
		_, _ = w.Write(f.listAnswer)
		return
	}
	page, _ := strconv.Atoi(form["_1_page"])
	limit, _ := strconv.Atoi(form["_1_limit"])
	cursor, _ := strconv.Atoi(form["_1_cursor"])
	if cursor != (page-1)*limit {
		f.t.Errorf("cursor %d for page %d of %d", cursor, page, limit)
	}
	rows := strings.SplitN(string(fixture(f.t, "list.txt")), "\n", 2)
	var list map[string]any
	if err := json.Unmarshal([]byte(strings.TrimPrefix(strings.TrimSpace(rows[1]), "1:")), &list); err != nil {
		f.t.Fatal(err)
	}
	results := list["results"].([]any)
	list["results"] = results[min(cursor, len(results)):min(cursor+limit, len(results))]
	b, _ := json.Marshal(list)
	_, _ = w.Write([]byte(rows[0] + "\n1:" + string(b) + "\n"))
}

func newTestAdapter(t *testing.T, site *fakeSite, cookie string) storefrontadapter.Adapter {
	t.Helper()
	site.t = t
	srv := httptest.NewServer(site)
	t.Cleanup(srv.Close)
	c := NewClient()
	c.httpClient = srv.Client()
	c.baseURL, c.authURL = srv.URL, srv.URL
	c.limiter = rate.NewLimiter(rate.Inf, 1)
	if site.pageSize != 0 {
		c.pageSize = site.pageSize
	}
	return NewAdapter(c, cookie)
}

func readAll(t *testing.T, a storefrontadapter.Adapter, batchSize int) ([]storefrontadapter.ExternalGameEntry, []int, error) {
	t.Helper()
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
	// detail page's. A soundtrack, a comic, the ebooks,
	// an item without downloads, the Steam key, the launcher, the CRYENGINE
	// samples and asset pack, Broken Sword 1's design documents (in the same
	// purchase as Broken Sword 5) and a purchase's item the list does not hold
	// are not games. Broken Sword 5, in two purchases, is one game.
	want := []game{
		{"brokensword5theserpentscurse", "Broken Sword 5", []string{"pc-windows", "mac", "pc-linux"}},
		{"brokensword5theserpentscurse_android", "Broken Sword 5 Episode 1", []string{"android"}},
		{"monaco", "Monaco", []string{"pc-linux", "mac", "pc-windows"}},
		{"antichamber", "Antichamber", []string{"pc-linux", "mac", "pc-windows"}},
	}
	for _, tc := range []struct {
		name     string
		pageSize int
	}{
		{"one list page", 0},
		{"several list pages", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			games, batches, err := readAll(t, newTestAdapter(t, &fakeSite{pageSize: tc.pageSize}, testCookie), 3)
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
		})
	}
}

func TestGetLibraryFailures(t *testing.T) {
	login := fixture(t, "login-redirect.txt")
	for _, tc := range []struct {
		name   string
		cookie string
		site   *fakeSite
		want   error
	}{
		{name: "a bare _simpleauth_sess value is refused without calling Humble", cookie: "eyJhbGciOi.old", want: storefrontadapter.ErrCredentials},
		{name: "the library page redirects to login", site: &fakeSite{libraryPage: login}, want: storefrontadapter.ErrCredentials},
		{name: "the list answers not_authenticated", site: &fakeSite{listAnswer: fixture(t, "list-not-authenticated.txt")}, want: storefrontadapter.ErrCredentials},
		{name: "a detail page redirects to login", site: &fakeSite{purchasePage: map[string][]byte{"00000000-0000-4000-8000-000000000011": login}}, want: storefrontadapter.ErrCredentials},
		{name: "no script names the list action", site: &fakeSite{libraryPage: []byte(`<script src="/_next/static/chunks/0x0zf977kmyrx.js"></script>`)}, want: storefrontadapter.ErrSiteChanged},
		{name: "the list action is unknown", site: &fakeSite{actionID: "7f00aa"}, want: storefrontadapter.ErrSiteChanged},
		{name: "the list answer has no results", site: &fakeSite{listAnswer: []byte("0:{\"a\":\"$@1\"}\n1:{\"items\":[]}\n")}, want: storefrontadapter.ErrSiteChanged},
		{name: "a detail page has no userLibraryItem", site: &fakeSite{purchasePage: map[string][]byte{"00000000-0000-4000-8000-000000000006": []byte("0:[\"$\",\"div\",null,{}]\n")}}, want: storefrontadapter.ErrSiteChanged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cookie := tc.cookie
			if cookie == "" {
				cookie = testCookie
			}
			site := tc.site
			if site == nil {
				site = &fakeSite{}
			}
			_, batches, err := readAll(t, newTestAdapter(t, site, cookie), 10)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if batches != nil {
				t.Errorf("yielded %v before failing", batches)
			}
			if tc.cookie != "" && site.requests.Load() != 0 {
				t.Errorf("Humble was called %d times", site.requests.Load())
			}
		})
	}

	t.Run("a failing detail page fails the sync before anything is yielded", func(t *testing.T) {
		site := &fakeSite{purchaseCode: http.StatusInternalServerError}
		_, batches, err := readAll(t, newTestAdapter(t, site, testCookie), 10)
		if err == nil || errors.Is(err, storefrontadapter.ErrCredentials) || errors.Is(err, storefrontadapter.ErrSiteChanged) {
			t.Fatalf("err = %v, want a plain failure", err)
		}
		if batches != nil {
			t.Errorf("yielded %v before failing", batches)
		}
	})
}

func TestParseSessionCookie(t *testing.T) {
	for _, tc := range []struct {
		in, want string
	}{
		{"ory_session_abc=v.1-x", "ory_session_abc=v.1-x"},
		{"  ory_session_abc=v  ", "ory_session_abc=v"},
		{"_ga=1; ory_session_abc=v; csrf_token_x=y", "ory_session_abc=v"},
		{"eyJhbGciOi.old", ""},
		{"_simpleauth_sess=eyJ", ""},
		{"ory_session_=v", ""},
		{"ory_session_abc=", ""},
		{"ory_session_abc=a b", ""},
	} {
		got, err := ParseSessionCookie(tc.in)
		if tc.want == "" {
			if !errors.Is(err, ErrCookieFormat) {
				t.Errorf("ParseSessionCookie(%q) = %q, %v; want ErrCookieFormat", tc.in, got, err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("ParseSessionCookie(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
}

func TestVerify(t *testing.T) {
	for _, tc := range []struct {
		name, cookie string
		want         error
		wantCalls    int32
	}{
		{"a live session", testCookie, nil, 1},
		{"a session Humble rejects", "ory_session_test=expired", ErrCredentials, 1},
		{"not an ory_session_ cookie", "eyJhbGciOi.old", ErrCookieFormat, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site := &fakeSite{t: t}
			srv := httptest.NewServer(site)
			defer srv.Close()
			c := NewClient()
			c.httpClient, c.authURL = srv.Client(), srv.URL
			if err := c.Verify(context.Background(), tc.cookie); !errors.Is(err, tc.want) {
				t.Fatalf("Verify = %v, want %v", err, tc.want)
			}
			if got := site.requests.Load(); got != tc.wantCalls {
				t.Errorf("Humble called %d times, want %d", got, tc.wantCalls)
			}
		})
	}
}
