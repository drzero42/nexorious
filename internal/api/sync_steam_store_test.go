package api_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/db/models"
	steamsvc "github.com/drzero42/nexorious/internal/services/steam"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
	"github.com/drzero42/nexorious/internal/storefront"
)

const (
	steamStoreSignInPath = "/api/sync/steam/connection/store-sign-in"
	steamTestID          = "76561198012345678"
	steamTestKey         = "AABBCCDD00112233445566778899AABB"
)

// storeSteamClient is Steam for the store sign-in: it accepts a sign-in unless
// renewErr is set, and its library adapter keeps what it was built with.
type storeSteamClient struct {
	stubSteamClient
	renewErr   error
	libraryErr error
	extrasErr  error
	builtWith  [3]string
}

func newStoreSteamClient() *storeSteamClient {
	return &storeSteamClient{stubSteamClient: stubSteamClient{
		summary: &steamsvc.SteamPlayerSummary{PersonaName: "Ana", CommunityVisibilityState: 3},
	}}
}

func (s *storeSteamClient) RenewStoreSession(context.Context, string) (string, error) {
	return "session", s.renewErr
}

func (s *storeSteamClient) Adapter(apiKey, steamID, refreshToken string) storefrontadapter.Adapter {
	s.builtWith = [3]string{apiKey, steamID, refreshToken}
	return s
}

func (s *storeSteamClient) GetLibrary(context.Context, int, func([]storefrontadapter.ExternalGameEntry) error) error {
	return s.libraryErr
}

func (s *storeSteamClient) GetOwnedExtras(context.Context) ([]storefrontadapter.OwnedExtra, error) {
	return nil, s.extrasErr
}

func steamStoreToken(steamID, id string) string {
	enc := base64.RawURLEncoding.EncodeToString
	return enc([]byte(`{}`)) + "." + enc(fmt.Appendf(nil, `{"sub":%q,"jti":%q,"exp":%d}`, steamID, id, time.Now().Add(time.Hour).Unix())) + ".sig"
}

// steamStoreFixture is a user with Steam connected, and what a test asks of it.
type steamStoreFixture struct {
	t      *testing.T
	steam  *storeSteamClient
	app    http.Handler
	userID string
	token  string
}

func newSteamStoreFixture(t *testing.T, name string) *steamStoreFixture {
	t.Helper()
	truncateAllTables(t)
	f := &steamStoreFixture{t: t, steam: newStoreSteamClient()}
	f.app = newSyncTestApp(t, testDB, f.steam, &stubPlaystationStoreClient{})
	f.userID, f.token = loginNewUser(t, f.app, name, false)
	f.connect(steamTestID, steamTestKey)
	return f
}

func (f *steamStoreFixture) connect(steamID, key string) {
	f.t.Helper()
	rec := sessionRequest(f.t, f.app, http.MethodPut, "/api/sync/steam/connection", f.token, map[string]any{"steam_id": steamID, "web_api_key": key})
	if rec.Code != http.StatusOK {
		f.t.Fatalf("connect: %d %s", rec.Code, rec.Body.String())
	}
}

func (f *steamStoreFixture) add(token string) {
	f.t.Helper()
	if rec := sessionRequest(f.t, f.app, http.MethodPut, steamStoreSignInPath, f.token, map[string]any{"refresh_token": token}); rec.Code != http.StatusNoContent {
		f.t.Fatalf("add store sign-in: %d %s", rec.Code, rec.Body.String())
	}
}

// status is the Connection's store sign-in and credentials error.
func (f *steamStoreFixture) status() (storeSignIn string, credentialsError bool) {
	f.t.Helper()
	rec := sessionRequest(f.t, f.app, http.MethodGet, "/api/sync/steam/connection", f.token)
	var body struct {
		Connected        bool   `json:"connected"`
		CredentialsError bool   `json:"credentials_error"`
		StoreSignIn      string `json:"store_sign_in"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || !body.Connected {
		f.t.Fatalf("connection: %d %s", rec.Code, rec.Body.String())
	}
	return body.StoreSignIn, body.CredentialsError
}

// sync builds the adapter a sync would, reads the library and the Owned
// extras, and flags a refusal, as the sync worker does. It returns the refusal.
func (f *steamStoreFixture) sync() error {
	f.t.Helper()
	ctx := context.Background()
	var cfg models.UserSyncConfig
	if err := testDB.NewSelect().Model(&cfg).Where("user_id = ? AND storefront = 'steam'", f.userID).Scan(ctx); err != nil {
		f.t.Fatal(err)
	}
	conns := storefront.NewConnections(testDB, testEncrypter, storefront.Clients{Steam: f.steam})
	adapter, err := conns.AdapterFactory()(ctx, "steam", cfg)
	if err != nil {
		f.t.Fatal(err)
	}
	err = adapter.GetLibrary(ctx, 10, nil)
	if err == nil {
		_, err = adapter.(storefrontadapter.ExtraLister).GetOwnedExtras(ctx)
	}
	var bound *storefrontadapter.CredentialsErrorFor
	if errors.As(err, &bound) {
		if _, err := storefront.RecordCredentialsFailure(ctx, testDB, f.userID, "steam", bound); err != nil {
			f.t.Fatal(err)
		}
	}
	return err
}

func TestSteamStoreSignIn_AddReplaceRemove(t *testing.T) {
	f := newSteamStoreFixture(t, "store-add")
	if got, _ := f.status(); got != "" {
		t.Errorf("store_sign_in = %q before one was added", got)
	}
	first, second := steamStoreToken(steamTestID, "1"), steamStoreToken(steamTestID, "2")
	for _, token := range []string{first, second} {
		f.add(steamTestID + "%7C%7C" + token)
		if got, _ := f.status(); got != "stored" {
			t.Errorf("store_sign_in = %q, want stored", got)
		}
		_ = f.sync()
		if want := [3]string{steamTestKey, steamTestID, token}; f.steam.builtWith != want {
			t.Errorf("the sync did not get the key and the sign-in just added")
		}
	}

	if rec := sessionRequest(t, f.app, http.MethodDelete, steamStoreSignInPath, f.token); rec.Code != http.StatusNoContent {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body.String())
	}
	if got, _ := f.status(); got != "" {
		t.Errorf("store_sign_in = %q after removing it", got)
	}
	_ = f.sync()
	if want := [3]string{steamTestKey, steamTestID, ""}; f.steam.builtWith != want {
		t.Errorf("after removing it a sync must have the key and no store sign-in")
	}
}

func TestSteamStoreSignIn_Rejections(t *testing.T) {
	own := steamStoreToken(steamTestID, "1")
	for _, tc := range []struct {
		name     string
		token    string
		renewErr error
		status   int
		code     string
	}{
		{"not a token", "hello", nil, http.StatusBadRequest, "invalid_steam_store_sign_in"},
		{"another account's", steamStoreToken("76561198099999999", "1"), nil, http.StatusBadRequest, "steam_store_sign_in_other_account"},
		{"refused by Steam", own, steamsvc.ErrStoreSignInRefused, http.StatusBadRequest, "invalid_steam_store_sign_in"},
		{"Steam limits requests", own, steamsvc.ErrRateLimited, http.StatusBadGateway, "steam_rate_limited"},
		{"Steam is down", own, errors.New("timeout"), http.StatusBadGateway, "steam_unreachable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSteamStoreFixture(t, "store-reject")
			f.steam.renewErr = tc.renewErr
			rec := sessionRequest(t, f.app, http.MethodPut, steamStoreSignInPath, f.token, map[string]any{"refresh_token": tc.token})
			if rec.Code != tc.status {
				t.Fatalf("status %d, want %d: %s", rec.Code, tc.status, rec.Body.String())
			}
			assertCode(t, rec, tc.code)
			if got, _ := f.status(); got != "" {
				t.Errorf("store_sign_in = %q, want nothing stored", got)
			}
		})
	}
}

func TestSteamStoreSignIn_NeedsAConnectedSteam(t *testing.T) {
	truncateAllTables(t)
	e := newSyncTestApp(t, testDB, newStoreSteamClient(), &stubPlaystationStoreClient{})
	_, token := loginNewUser(t, e, "store-none", false)
	rec := sessionRequest(t, e, http.MethodPut, steamStoreSignInPath, token, map[string]any{"refresh_token": steamStoreToken(steamTestID, "1")})
	if rec.Code != http.StatusConflict {
		t.Fatalf("status %d, want 409: %s", rec.Code, rec.Body.String())
	}
	assertCode(t, rec, "storefront_not_connected")
}

func TestSteamStoreSignIn_SurvivesANewKeyButNotAnotherAccount(t *testing.T) {
	f := newSteamStoreFixture(t, "store-rekey")
	f.add(steamStoreToken(steamTestID, "1"))
	f.connect(steamTestID, "00000000000000000000000000000000")
	if got, _ := f.status(); got != "stored" {
		t.Errorf("store_sign_in = %q after a new key, want stored", got)
	}
	f.connect("76561198099999999", steamTestKey)
	if got, _ := f.status(); got != "" {
		t.Errorf("store_sign_in = %q after another account, want none", got)
	}
}

// The status says which of the two sign-ins Steam refused, and each way out of
// a refused store sign-in clears the error.
func TestSteamStoreSignIn_RefusedByASync(t *testing.T) {
	refuse := func(t *testing.T) *steamStoreFixture {
		f := newSteamStoreFixture(t, "store-refused")
		f.add(steamStoreToken(steamTestID, "1"))
		f.steam.extrasErr = storefrontadapter.ErrExtrasCredentials
		_ = f.sync()
		if got, credentialsError := f.status(); got != "refused" || !credentialsError {
			t.Fatalf("store_sign_in = %q, credentials_error = %v; want refused, true", got, credentialsError)
		}
		return f
	}
	t.Run("replaced", func(t *testing.T) {
		f := refuse(t)
		f.add(steamStoreToken(steamTestID, "2"))
		if got, credentialsError := f.status(); got != "stored" || credentialsError {
			t.Errorf("store_sign_in = %q, credentials_error = %v; want stored, false", got, credentialsError)
		}
	})
	t.Run("removed", func(t *testing.T) {
		f := refuse(t)
		sessionRequest(t, f.app, http.MethodDelete, steamStoreSignInPath, f.token)
		if got, credentialsError := f.status(); got != "" || credentialsError {
			t.Errorf("store_sign_in = %q, credentials_error = %v; want none, false", got, credentialsError)
		}
	})
	// A sync that cannot ask Steam knows nothing new: the games it read must
	// not clear the error, or the next refusal would notify again.
	t.Run("then Steam cannot be asked", func(t *testing.T) {
		f := refuse(t)
		f.steam.extrasErr = errors.New("HTTP 503")
		if err := f.sync(); !errors.Is(err, storefrontadapter.ErrExtrasCredentials) {
			t.Errorf("err = %v, want the refusal to stand", err)
		}
		if got, _ := f.status(); got != "refused" {
			t.Errorf("store_sign_in = %q, want refused", got)
		}
	})
	t.Run("is new only once", func(t *testing.T) {
		f := newSteamStoreFixture(t, "store-new")
		f.add(steamStoreToken(steamTestID, "1"))
		f.steam.extrasErr = storefrontadapter.ErrExtrasCredentials
		if err := f.sync(); !errors.Is(err, storefrontadapter.ErrOtherSignIn) {
			t.Errorf("first refusal: err = %v, want it new", err)
		}
		if err := f.sync(); errors.Is(err, storefrontadapter.ErrOtherSignIn) {
			t.Errorf("second refusal: err = %v, want it known", err)
		}
		f.steam.libraryErr = storefrontadapter.ErrCredentials
		if err := f.sync(); !errors.Is(err, storefrontadapter.ErrOtherSignIn) {
			t.Errorf("the key refused after the store sign-in: err = %v, want it new", err)
		}
	})
	t.Run("then the key is refused", func(t *testing.T) {
		f := refuse(t)
		f.steam.libraryErr = storefrontadapter.ErrCredentials
		_ = f.sync()
		if got, credentialsError := f.status(); got != "stored" || !credentialsError {
			t.Errorf("store_sign_in = %q, credentials_error = %v; want the key blamed", got, credentialsError)
		}
		// Changing the store sign-in does not heal a refused key.
		f.add(steamStoreToken(steamTestID, "3"))
		if _, credentialsError := f.status(); !credentialsError {
			t.Error("a new store sign-in cleared the refused key's error")
		}
	})
}
