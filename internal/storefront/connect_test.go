package storefront

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	amazongamessvc "github.com/drzero42/nexorious/internal/services/amazongames"
	"github.com/drzero42/nexorious/internal/services/amazongames/amazontest"
	epicgamesstoresvc "github.com/drzero42/nexorious/internal/services/epicgamesstore"
	"github.com/drzero42/nexorious/internal/services/epicgamesstore/epictest"
	gogsvc "github.com/drzero42/nexorious/internal/services/gog"
	humblesvc "github.com/drzero42/nexorious/internal/services/humble"
	playstationstoresvc "github.com/drzero42/nexorious/internal/services/playstationstore"
)

type fakePlayStationStoreClient struct {
	onlineID string
	err      error
	calls    int
}

func (f *fakePlayStationStoreClient) GetAccountInfo(context.Context, string) (string, error) {
	f.calls++
	return f.onlineID, f.err
}

type fakeHumbleBundleClient struct {
	err    error
	calls  int
	cookie string
}

func (f *fakeHumbleBundleClient) Verify(_ context.Context, cookie string) error {
	f.calls++
	f.cookie = cookie
	return f.err
}

// fakeGOG serves GOG's token endpoint: it answers with status, or with tokens
// for username when status is 200, and records the code it was asked for.
func fakeGOG(t *testing.T, status int, username string) (*gogsvc.Client, *string) {
	t.Helper()
	var gotCode string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			gotCode = r.URL.Query().Get("code")
		}
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		fmt.Fprintf(w, `{"access_token":"a","refresh_token":"r","expires_in":3600,"user_id":"1","username":%q}`, username)
	}))
	t.Cleanup(srv.Close)
	return gogsvc.NewClientWithURLs(srv.URL, srv.URL), &gotCode
}

// connected reports whether the user has a stored sign-in for storefront.
func connected(t *testing.T, conns *Connections, userID, storefront string) bool {
	t.Helper()
	st, err := conns.Status(context.Background(), userID, storefront)
	if err != nil {
		t.Fatal(err)
	}
	return st.Connected
}

func loadedAs[T any](t *testing.T, conns *Connections, userID, storefront string) T {
	t.Helper()
	loaded, err := conns.Load(context.Background(), userID, storefront)
	if err != nil {
		t.Fatal(err)
	}
	var v T
	if err := json.Unmarshal(loaded.Plaintext, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

const validNPSSO = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestConnectPlayStationStore(t *testing.T) {
	ctx := context.Background()

	for _, tc := range []struct {
		name      string
		token     string
		client    fakePlayStationStoreClient
		want      error
		wantCalls int
	}{
		{name: "token is not 64 characters", token: "short", want: ErrNPSSOTokenLength},
		{name: "psn rejects the token", token: validNPSSO, client: fakePlayStationStoreClient{err: playstationstoresvc.ErrInvalidNPSSOToken}, want: ErrInvalidNPSSOToken, wantCalls: 1},
		{name: "psn fails otherwise", token: validNPSSO, client: fakePlayStationStoreClient{err: errors.New("psn: failed to create client")}, want: ErrInvalidNPSSOToken, wantCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			client := tc.client
			conns := NewConnections(testDB, testEncrypter(t), Clients{PlayStationStore: &client})
			if _, err := conns.ConnectPlayStationStore(ctx, userID, tc.token); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if client.calls != tc.wantCalls {
				t.Errorf("PSN called %d times, want %d", client.calls, tc.wantCalls)
			}
			if connected(t, conns, userID, "playstation-store") {
				t.Error("a rejected sign-in was stored")
			}
		})
	}

	t.Run("stores the token", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		client := &fakePlayStationStoreClient{onlineID: "ana_psn"}
		conns := NewConnections(testDB, testEncrypter(t), Clients{PlayStationStore: client})
		onlineID, err := conns.ConnectPlayStationStore(ctx, userID, validNPSSO)
		if err != nil {
			t.Fatal(err)
		}
		if onlineID != "ana_psn" {
			t.Errorf("online ID = %q, want ana_psn", onlineID)
		}
		if got, want := loadedAs[PlayStationStoreCredentials](t, conns, userID, "playstation-store"), (PlayStationStoreCredentials{NPSSOToken: validNPSSO, OnlineID: "ana_psn"}); got != want {
			t.Errorf("stored %+v, want %+v", got, want)
		}
	})
}

func TestConnectHumbleBundle(t *testing.T) {
	ctx := context.Background()

	for _, tc := range []struct {
		name      string
		cookie    string
		client    fakeHumbleBundleClient
		want      error
		wantCalls int
	}{
		{name: "cookie is blank", cookie: "  \n", want: ErrHumbleBundleCookieMissing},
		{name: "a bare cookie value", cookie: "eyJhbGciOi.v", want: ErrHumbleBundleCookieFormat},
		{name: "the old _simpleauth_sess cookie", cookie: "_simpleauth_sess=eyJ", want: ErrHumbleBundleCookieFormat},
		{name: "humble rejects the cookie", cookie: "ory_session_x=c", client: fakeHumbleBundleClient{err: humblesvc.ErrCredentials}, want: ErrInvalidHumbleBundleCookie, wantCalls: 1},
		{name: "humble unreachable", cookie: "ory_session_x=c", client: fakeHumbleBundleClient{err: errors.New("dial tcp: timeout")}, want: ErrHumbleBundleUnavailable, wantCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			client := tc.client
			conns := NewConnections(testDB, testEncrypter(t), Clients{HumbleBundle: &client})
			if err := conns.ConnectHumbleBundle(ctx, userID, tc.cookie); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if client.calls != tc.wantCalls {
				t.Errorf("Humble Bundle called %d times, want %d", client.calls, tc.wantCalls)
			}
			if connected(t, conns, userID, "humble-bundle") {
				t.Error("a rejected sign-in was stored")
			}
		})
	}

	t.Run("stores the session cookie's name=value pair", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		client := &fakeHumbleBundleClient{}
		conns := NewConnections(testDB, testEncrypter(t), Clients{HumbleBundle: client})
		if err := conns.ConnectHumbleBundle(ctx, userID, "  _ga=1; ory_session_x=sess; csrf=y  "); err != nil {
			t.Fatal(err)
		}
		if client.cookie != "ory_session_x=sess" {
			t.Errorf("verified %q, want the session pair", client.cookie)
		}
		if got := loadedAs[HumbleBundleCredentials](t, conns, userID, "humble-bundle"); got.SessionCookie != "ory_session_x=sess" {
			t.Errorf("stored %+v, want the session pair", got)
		}
	})
}

func TestConnectGOG(t *testing.T) {
	ctx := context.Background()

	for _, tc := range []struct {
		name       string
		code       string
		status     int
		want       error
		wantReason string // the start of the message
	}{
		{name: "no code", code: "", status: http.StatusOK, want: ErrGOGAuthCodeMissing, wantReason: "gog: auth code is required"},
		{name: "url is not gog's login redirect", code: "https://example.com/?code=x", status: http.StatusOK, want: ErrInvalidGOGAuthCode, wantReason: "that doesn't look like a GOG login URL"},
		{name: "login redirect without a code", code: "https://embed.gog.com/on_login_success?origin=client", status: http.StatusOK, want: ErrInvalidGOGAuthCode, wantReason: "couldn't find an authorization code"},
		{name: "gog rejects the code", code: "bad", status: http.StatusBadRequest, want: ErrGOGSignInFailed, wantReason: "gog: token HTTP 400"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			client, _ := fakeGOG(t, tc.status, "ana")
			conns := NewConnections(testDB, testEncrypter(t), Clients{GOG: client})
			_, err := conns.ConnectGOG(ctx, userID, tc.code)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if !strings.HasPrefix(err.Error(), tc.wantReason) {
				t.Errorf("message %q, want it to start with %q", err, tc.wantReason)
			}
			if connected(t, conns, userID, "gog") {
				t.Error("a rejected sign-in was stored")
			}
		})
	}

	t.Run("exchanges the code from the login redirect and stores the refresh token", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		client, gotCode := fakeGOG(t, http.StatusOK, "ana")
		conns := NewConnections(testDB, testEncrypter(t), Clients{GOG: client})
		name, err := conns.ConnectGOG(ctx, userID, "https://embed.gog.com/on_login_success?origin=client&code=XXX")
		if err != nil {
			t.Fatal(err)
		}
		if name != "ana" || *gotCode != "XXX" {
			t.Errorf("name = %q, exchanged code %q; want ana, XXX", name, *gotCode)
		}
		if got, want := loadedAs[GOGCredentials](t, conns, userID, "gog"), (GOGCredentials{RefreshToken: "r", Username: "ana"}); got != want {
			t.Errorf("stored %+v, want %+v", got, want)
		}
	})
}

// epicAccount is the account the fake Epic signs in as.
var epicAccount = epictest.Account{DisplayName: "Player", AccountID: "acct"}

func TestConnectEpicGamesStore(t *testing.T) {
	ctx := context.Background()

	for _, tc := range []struct {
		name       string
		code       string
		want       error
		wantReason string // the start of the message
	}{
		{name: "no code", code: "", want: ErrEpicGamesStoreAuthCodeMissing, wantReason: "epic games store: auth code is required"},
		{name: "Epic refuses the code", code: "secret-bad-code", want: ErrEpicGamesStoreSignInFailed, wantReason: "epic: the authorization code was not accepted: "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			conns := NewConnections(testDB, testEncrypter(t), Clients{Epic: epictest.Serve(t, epicAccount).Client()})
			_, err := conns.ConnectEpicGamesStore(ctx, userID, tc.code)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if !strings.HasPrefix(err.Error(), tc.wantReason) {
				t.Errorf("message %q, want it to start with %q", err, tc.wantReason)
			}
			if tc.code != "" && strings.Contains(err.Error(), tc.code) {
				t.Errorf("message %q carries the auth code (#1528)", err)
			}
			if connected(t, conns, userID, "epic-games-store") {
				t.Error("a rejected sign-in was stored")
			}
		})
	}

	// A sign-in that fails for another reason than the code is not the code's
	// fault, so it is not a rejection (#1528).
	t.Run("an answer that is not Epic's", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		conns := NewConnections(testDB, testEncrypter(t), Clients{Epic: epictest.Serve(t, epicAccount).Client()})
		_, err := conns.ConnectEpicGamesStore(ctx, userID, epictest.CodeBroken)
		if !errors.Is(err, ErrEpicGamesStoreSignInBroken) || errors.Is(err, ErrEpicGamesStoreSignInFailed) {
			t.Fatalf("err = %v, want only %v", err, ErrEpicGamesStoreSignInBroken)
		}
		if connected(t, conns, userID, "epic-games-store") {
			t.Error("a failed sign-in was stored")
		}
	})

	t.Run("stores Epic's sign-in", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		conns := NewConnections(testDB, testEncrypter(t), Clients{Epic: epictest.Serve(t, epicAccount).Client()})
		displayName, err := conns.ConnectEpicGamesStore(ctx, userID, epictest.CodeGood)
		if err != nil {
			t.Fatal(err)
		}
		if displayName != epicAccount.DisplayName {
			t.Errorf("display name = %q, want %q", displayName, epicAccount.DisplayName)
		}
		stored := loadedAs[epicgamesstoresvc.SignIn](t, conns, userID, "epic-games-store")
		if stored.RefreshToken != epictest.RefreshGood || stored.DisplayName != epicAccount.DisplayName || stored.AccountID != epicAccount.AccountID {
			t.Errorf("stored %v, want Epic's sign-in for the account", stored)
		}
	})
}

func TestStartAmazonGamesSignIn(t *testing.T) {
	conns := NewConnections(testDB, testEncrypter(t), Clients{Amazon: amazongamessvc.NewClient()})
	signIn, err := conns.StartAmazonGamesSignIn("u1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(signIn.LoginURL, "https://www.amazon.com/ap/signin?") || signIn.AttemptID == "" {
		t.Errorf("sign-in = %+v", signIn)
	}
	// The client id is in the address the player opens; the verifier is the
	// secret that finishes the sign-in.
	pending, ok := conns.openAmazonLogin("u1", signIn.AttemptID)
	if !ok {
		t.Fatal("the attempt does not open for the user who started it")
	}
	for _, sent := range []string{signIn.LoginURL, signIn.AttemptID} {
		if strings.Contains(sent, pending.CodeVerifier) {
			t.Error("the code verifier reaches the browser in the clear")
		}
	}
	if len(signIn.AttemptID) > maxAmazonAttemptIDLen/2 {
		t.Errorf("an attempt id is %d characters; the cap assumes about 550", len(signIn.AttemptID))
	}
}

func TestConnectAmazonGames(t *testing.T) {
	ctx := context.Background()
	start := func(t *testing.T, conns *Connections, userID string) string {
		t.Helper()
		signIn, err := conns.StartAmazonGamesSignIn(userID)
		if err != nil {
			t.Fatal(err)
		}
		return signIn.AttemptID
	}
	const refusedLanding = "https://www.amazon.com/?openid.oa2.authorization_code=ANusedbefore"

	for _, tc := range []struct {
		name       string
		answer     int // the status Amazon answers with; 0: as the fake does
		attempt    func(t *testing.T, conns *Connections, userID string) string
		redirect   string
		later      time.Duration // how long after the start the finish runs
		want       error
		wantReason string // the start of the message
	}{
		{name: "no attempt id", attempt: func(*testing.T, *Connections, string) string { return "" }, redirect: amazontest.Landing, want: ErrAmazonGamesAttemptIDMissing},
		{name: "landing address without a code", attempt: start, redirect: "https://www.amazon.com/?openid.mode=cancel", want: ErrInvalidAmazonGamesRedirect, wantReason: "that address has no sign-in code"},
		{name: "no landing address", attempt: start, redirect: " ", want: ErrInvalidAmazonGamesRedirect, wantReason: "paste the address Amazon took you to"},
		{name: "attempt id is not ours", attempt: func(*testing.T, *Connections, string) string { return "enc:v1:garbage" }, redirect: amazontest.Landing, want: ErrAmazonGamesAttemptUnusable},
		{name: "a stored sign-in pasted as the attempt id", attempt: func(t *testing.T, _ *Connections, _ string) string {
			ct, err := testEncrypter(t).Encrypt([]byte(nileUserData))
			if err != nil {
				t.Fatal(err)
			}
			return ct
		}, redirect: amazontest.Landing, want: ErrAmazonGamesAttemptUnusable},
		{name: "attempt id is too long", attempt: func(*testing.T, *Connections, string) string { return strings.Repeat("a", maxAmazonAttemptIDLen+1) }, redirect: amazontest.Landing, want: ErrAmazonGamesAttemptUnusable},
		{name: "another user's attempt", attempt: func(t *testing.T, conns *Connections, _ string) string { return start(t, conns, "someone-else") }, redirect: amazontest.Landing, want: ErrAmazonGamesAttemptUnusable},
		{name: "attempt older than fifteen minutes", attempt: start, redirect: amazontest.Landing, later: 16 * time.Minute, want: ErrAmazonGamesAttemptUnusable},
		{name: "Amazon refuses the code", attempt: start, redirect: refusedLanding, want: ErrAmazonGamesSignInRejected},
		{name: "Amazon limits the rate", answer: http.StatusTooManyRequests, attempt: start, redirect: amazontest.Landing, want: ErrAmazonGamesSignInFailed},
		{name: "Amazon answers with something else", answer: http.StatusBadGateway, attempt: start, redirect: amazontest.Landing, want: ErrAmazonGamesSignInFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			amazon := amazontest.Serve(t, amazonAccount)
			if tc.answer != 0 {
				amazon.Intercept(func(w http.ResponseWriter, _ *http.Request) bool {
					w.WriteHeader(tc.answer)
					return true
				})
			}
			conns := NewConnections(testDB, testEncrypter(t), Clients{Amazon: amazon.Client()})
			attempt := tc.attempt(t, conns, userID)
			conns.SetAmazonLoginClockForTest(func() time.Time { return time.Now().Add(tc.later) })
			_, err := conns.ConnectAmazonGames(ctx, userID, attempt, tc.redirect)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if !strings.HasPrefix(err.Error(), tc.wantReason) {
				t.Errorf("message %q, want it to start with %q", err, tc.wantReason)
			}
			if connected(t, conns, userID, "amazon-games") {
				t.Error("a rejected sign-in was stored")
			}
		})
	}

	t.Run("finishes the started sign-in and stores Amazon's", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		amazon := amazontest.Serve(t, amazonAccount)
		conns := NewConnections(testDB, testEncrypter(t), Clients{Amazon: amazon.Client()})
		attempt := start(t, conns, userID)
		pending, _ := conns.openAmazonLogin(userID, attempt)
		conns.SetAmazonLoginClockForTest(func() time.Time { return time.Now().Add(14 * time.Minute) })
		name, err := conns.ConnectAmazonGames(ctx, userID, attempt, amazontest.Landing)
		if err != nil {
			t.Fatal(err)
		}
		if name != amazonAccount.GivenName {
			t.Errorf("name = %q, want %q", name, amazonAccount.GivenName)
		}
		got := amazon.Registrations()
		if len(got) != 1 || got[0].Code != amazontest.CodeGood || got[0].DeviceSerial != pending.DeviceSerial ||
			got[0].ClientID != pending.ClientID || got[0].CodeVerifier != pending.CodeVerifier {
			t.Errorf("registered %+v; want the started sign-in with the landing address's code", got)
		}
		stored := loadedAs[amazongamessvc.SignIn](t, conns, userID, "amazon-games")
		if stored.RefreshToken != amazontest.RefreshGood || stored.GivenName != amazonAccount.GivenName || stored.DeviceSerial != pending.DeviceSerial {
			t.Errorf("stored %v, want Amazon's sign-in for the account", stored)
		}
	})
}

func TestDisconnectAmazonGames(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name   string
		stored func(*amazontest.Amazon) any // nil: nothing stored
		want   []string                     // the access tokens signed out with
	}{
		{"signs out the device the removed sign-in belongs to", func(a *amazontest.Amazon) any { return a.SignIn() }, []string{amazontest.AccessGood}},
		{"renews a sign-in whose access token has run out first", func(a *amazontest.Amazon) any { return a.ExpiredSignIn() }, []string{amazontest.AccessRenewed}},
		{"a sign-in stored by a version that ran nile", func(*amazontest.Amazon) any { return json.RawMessage(nileUserData) }, nil},
		{"nothing stored", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			amazon := amazontest.Serve(t, amazonAccount)
			conns := NewConnections(testDB, testEncrypter(t), Clients{Amazon: amazon.Client()})
			if tc.stored != nil {
				if err := conns.Store(ctx, userID, "amazon-games", tc.stored(amazon)); err != nil {
					t.Fatal(err)
				}
			}
			if err := conns.DisconnectAmazonGames(ctx, userID); err != nil {
				t.Fatal(err)
			}
			conns.WaitForAmazonSignOutsForTest()
			if connected(t, conns, userID, "amazon-games") {
				t.Error("the sign-in is still stored")
			}
			if got := amazon.SignedOut(); !slices.Equal(got, tc.want) {
				t.Errorf("signed out with %v, want %v", got, tc.want)
			}
		})
	}
}
