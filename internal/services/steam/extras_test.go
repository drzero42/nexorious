package steam_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/services/steam"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

const extrasSteamID = "76561198000000001"

// refreshToken is a refresh token as Steam makes one: a JWT naming the
// account, here with a signature nothing checks.
func refreshToken(steamID string, expires time.Time) string {
	enc := base64.RawURLEncoding.EncodeToString
	claims := fmt.Sprintf(`{"iss":"steam","sub":%q,"exp":%d}`, steamID, expires.Unix())
	return enc([]byte(`{"typ":"JWT","alg":"EdDSA"}`)) + "." + enc([]byte(claims)) + "." + enc([]byte("signature"))
}

func validRefreshToken() string { return refreshToken(extrasSteamID, tokenExpiry) }

var tokenExpiry = time.Now().Add(24 * time.Hour)

// fakeSteam is Steam as docs/research/steam-library-sync.md records it, on one
// server: the library, the sign-in, the store's userdata and its app records.
type fakeSteam struct {
	library  string         // GetOwnedGames' games
	owned    []int          // rgOwnedApps of a live session
	apps     map[int]string // an app's store record; success 15 when absent
	finalize string         // replaces finalizelogin's answer
	noCookie bool           // settoken sets no cookie
	dead     bool           // userdata answers as if signed out
	fail     string         // the path answered with a 500
	leaveOut int            // an app GetItems leaves out of its answer

	itemCalls int
	paths     []string
}

func (f *fakeSteam) serve(t *testing.T) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.paths = append(f.paths, r.URL.Path)
		if r.URL.Path == f.fail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		switch r.URL.Path {
		case "/IPlayerService/GetOwnedGames/v0001/":
			_, _ = fmt.Fprintf(w, `{"response":{"games":[%s]}}`, f.library)
		case "/api/appdetails":
			_, _ = fmt.Fprintf(w, `{%q:{"success":false}}`, r.URL.Query().Get("appids"))
		case "/jwt/finalizelogin":
			if f.finalize != "" {
				_, _ = fmt.Fprint(w, f.finalize)
				return
			}
			if r.FormValue("nonce") != validRefreshToken() || r.FormValue("sessionid") == "" {
				_, _ = fmt.Fprint(w, `{"success":false,"error":15}`)
				return
			}
			_, _ = fmt.Fprintf(w, `{"steamID":%q,"transfer_info":[
				{"url":"https://steamcommunity.com/login/settoken","params":{"nonce":"no","auth":"no"}},
				{"url":"%s/login/settoken","params":{"nonce":"transfer-nonce","auth":"transfer-auth"}}]}`, extrasSteamID, srv.URL)
		case "/login/settoken":
			if r.FormValue("nonce") == "transfer-nonce" && r.FormValue("auth") == "transfer-auth" &&
				r.FormValue("steamID") == extrasSteamID && !f.noCookie {
				http.SetCookie(w, &http.Cookie{Name: "steamLoginSecure", Value: "store-session"}) //nolint:gosec // a fake server's cookie
			}
			_, _ = fmt.Fprint(w, `{"result":1}`)
		case "/dynamicstore/userdata/":
			apps := []int{}
			if c, err := r.Cookie("steamLoginSecure"); err == nil && c.Value == "store-session" && !f.dead {
				apps = f.owned
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"rgOwnedApps": apps})
		case "/IStoreBrowseService/GetItems/v1/":
			f.itemCalls++
			var in struct {
				IDs []struct {
					AppID int `json:"appid"`
				} `json:"ids"`
			}
			if err := json.Unmarshal([]byte(r.URL.Query().Get("input_json")), &in); err != nil {
				t.Errorf("GetItems input_json: %v", err)
			}
			if len(in.IDs) > 100 {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			items := []json.RawMessage{}
			for _, id := range in.IDs {
				if id.AppID == f.leaveOut {
					continue
				}
				record, ok := f.apps[id.AppID]
				if !ok {
					// As Steam does: the app asked for is only in id.
					record = fmt.Sprintf(`{"id":%d,"appid":0,"success":15}`, id.AppID)
				}
				items = append(items, json.RawMessage(record))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"response": map[string]any{"store_items": items}})
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// borderlands is an account with one game in the library and, only in the
// store's list, a DLC of it, an app the store does not know and a game without
// a parent.
func borderlands() *fakeSteam {
	return &fakeSteam{
		library: `{"appid":397540,"name":"Borderlands 3","playtime_forever":0}`,
		owned:   []int{397540, 1361211, 999, 500},
		apps: map[int]string{
			1361211: `{"id":1361211,"appid":1361211,"success":1,"type":4,"name":"Borderlands 3: Guns, Love, and Tentacles",
				"related_items":{"parent_appid":397540},"platforms":{"windows":true,"mac":true}}`,
			500: `{"id":500,"appid":500,"success":1,"type":0,"name":"Left 4 Dead","platforms":{"windows":true}}`,
		},
	}
}

// ownedExtras syncs the library and then lists the Owned extras, as a sync does.
func ownedExtras(t *testing.T, f *fakeSteam, token string) ([]storefrontadapter.OwnedExtra, error) {
	t.Helper()
	srv := f.serve(t)
	c := steam.NewClient(steam.Options{
		HTTPClient: srv.Client(), WebAPIBase: srv.URL, StoreBase: srv.URL, LoginBase: srv.URL,
		Limiter: noLimit{}, AchievementsLimiter: noLimit{},
	})
	a := c.Adapter("key", extrasSteamID, token)
	if err := a.GetLibrary(context.Background(), 10, func([]storefrontadapter.ExternalGameEntry) error { return nil }); err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	return a.(storefrontadapter.ExtraLister).GetOwnedExtras(context.Background())
}

func TestGetOwnedExtras_ListsOwnedAppsWithAParentThatAreNotInTheLibrary(t *testing.T) {
	got, err := ownedExtras(t, borderlands(), validRefreshToken())
	if err != nil {
		t.Fatalf("GetOwnedExtras: %v", err)
	}
	want := []storefrontadapter.OwnedExtra{{
		ExternalID: "1361211", IGDBStoreID: "1361211",
		Title:            "Borderlands 3: Guns, Love, and Tentacles",
		Platforms:        []string{"pc-windows", "mac"},
		ParentExternalID: "397540", ParentTitle: "Borderlands 3",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestGetOwnedExtras_ParentNotInTheLibraryIsNamedByTheStore(t *testing.T) {
	f := borderlands()
	f.owned = append(f.owned, 601)
	f.apps[601] = `{"id":601,"appid":601,"success":1,"name":"Some DLC","related_items":{"parent_appid":600}}`
	f.apps[600] = `{"id":600,"appid":600,"success":1,"name":"A Game Owned Elsewhere"}`
	got, err := ownedExtras(t, f, validRefreshToken())
	if err != nil {
		t.Fatalf("GetOwnedExtras: %v", err)
	}
	i := slices.IndexFunc(got, func(e storefrontadapter.OwnedExtra) bool { return e.ExternalID == "601" })
	if i < 0 || got[i].ParentExternalID != "600" || got[i].ParentTitle != "A Game Owned Elsewhere" {
		t.Errorf("extras = %+v, want 601 under 600 with the store's title", got)
	}
}

func TestGetOwnedExtras_AsksTheStoreAHundredAppsAtATime(t *testing.T) {
	f := borderlands()
	for id := 10_000; id < 10_249; id++ {
		f.owned = append(f.owned, id)
		f.apps[id] = fmt.Sprintf(`{"id":%[1]d,"appid":%[1]d,"success":1,"name":"DLC %[1]d","related_items":{"parent_appid":397540}}`, id)
	}
	got, err := ownedExtras(t, f, validRefreshToken())
	if err != nil {
		t.Fatalf("GetOwnedExtras: %v", err)
	}
	if len(got) != 250 || f.itemCalls != 3 {
		t.Errorf("got %d extras in %d calls, want 250 in 3", len(got), f.itemCalls)
	}
}

func TestGetOwnedExtras_WithoutAStoreSignInListsNoneAndAsksNothing(t *testing.T) {
	f := borderlands()
	got, err := ownedExtras(t, f, "")
	if err != nil || len(got) != 0 {
		t.Fatalf("got %+v, %v; want none", got, err)
	}
	if slices.Contains(f.paths, "/jwt/finalizelogin") || slices.Contains(f.paths, "/dynamicstore/userdata/") {
		t.Errorf("asked %v without a store sign-in", f.paths)
	}
}

// A refused sign-in is told apart from every other failure: only it asks the
// user to sign in again.
func TestGetOwnedExtras_Failures(t *testing.T) {
	cases := []struct {
		name    string
		change  func(*fakeSteam)
		token   string
		refused bool
	}{
		{"Steam refuses the token", func(f *fakeSteam) { f.finalize = `{"success":false,"error":15}` }, "", true},
		{"the token has run out", func(*fakeSteam) {}, refreshToken(extrasSteamID, time.Now().Add(-time.Hour)), true},
		{"Steam has another error", func(f *fakeSteam) { f.finalize = `{"success":false,"error":84}` }, "", false},
		{"no transfer to the store", func(f *fakeSteam) {
			f.finalize = `{"steamID":"1","transfer_info":[{"url":"https://steamcommunity.com/login/settoken"}]}`
		}, "", false},
		{"the renewal is unavailable", func(f *fakeSteam) { f.fail = "/jwt/finalizelogin" }, "", false},
		{"the store sets no cookie", func(f *fakeSteam) { f.noCookie = true }, "", false},
		{"userdata fails", func(f *fakeSteam) { f.fail = "/dynamicstore/userdata/" }, "", false},
		{"the session is dead", func(f *fakeSteam) { f.dead = true }, "", false},
		{"none of the library's games are listed", func(f *fakeSteam) { f.owned = []int{1361211} }, "", false},
		{"the app records fail", func(f *fakeSteam) { f.fail = "/IStoreBrowseService/GetItems/v1/" }, "", false},
		{"an app is missing from the records", func(f *fakeSteam) { f.leaveOut = 1361211 }, "", false},
		{"an app is answered with another code", func(f *fakeSteam) { f.apps[1361211] = `{"id":1361211,"appid":1361211,"success":2}` }, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := borderlands()
			tc.change(f)
			token := tc.token
			if token == "" {
				token = validRefreshToken()
			}
			got, err := ownedExtras(t, f, token)
			if err == nil || got != nil {
				t.Fatalf("got %+v, %v; want only an error", got, err)
			}
			if errors.Is(err, storefrontadapter.ErrExtrasCredentials) != tc.refused {
				t.Errorf("err = %v, refused should be %v", err, tc.refused)
			}
			if errors.Is(err, storefrontadapter.ErrCredentials) {
				t.Errorf("err = %v blames the Web API key", err)
			}
		})
	}
}

func TestParseStoreSignIn(t *testing.T) {
	token := validRefreshToken()
	for name, input := range map[string]string{
		"the cookie's value":      extrasSteamID + "%7C%7C" + token,
		"the decoded value":       extrasSteamID + "||" + token,
		"the token alone":         "  " + token + "\n",
		"name=value":              "steamRefresh_steam=" + extrasSteamID + "%7C%7C" + token,
		"a whole Cookie header":   "Cookie: sessionid=abc; steamRefresh_steam=" + extrasSteamID + "%7C%7C" + token + "; other=1",
		"a header without a name": "steamRefresh_steam=" + extrasSteamID + "%7C%7C" + token + "; other=1",
	} {
		t.Run(name, func(t *testing.T) {
			got, steamID, ok := steam.ParseStoreSignIn(input)
			if !ok || got != token || steamID != extrasSteamID {
				t.Errorf("ok %v, steamID %q, token matches %v", ok, steamID, got == token)
			}
		})
	}
	for name, input := range map[string]string{
		"empty":                "",
		"not a token":          "hello",
		"another cookie":       "sessionid=abc",
		"a token of no player": refreshToken("", time.Now().Add(time.Hour)),
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, ok := steam.ParseStoreSignIn(input); ok {
				t.Error("accepted")
			}
		})
	}
}
