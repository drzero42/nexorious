package storefront

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	amazongamessvc "github.com/drzero42/nexorious/internal/services/amazongames"
	"github.com/drzero42/nexorious/internal/services/amazongames/amazontest"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// amazonAccount is the account the fake Amazon signs in as.
var amazonAccount = amazontest.Account{GivenName: "Ama", AccountID: "amzn1.account.X"}

// nileUserData is a sign-in stored by a version that synced through nile, in
// nile's shape.
const nileUserData = `{
	"tokens": {
		"bearer": {"access_token": "Atna|old", "refresh_token": "Atnr|old", "expires_in": "3600"},
		"mac_dms": {"device_private_key": "key", "adp_token": "adp"}
	},
	"extensions": {
		"device_info": {"device_name": "Ama's device", "device_serial_number": "SERIAL", "device_type": "TYPE"},
		"customer_info": {"account_pool": "Amazon", "user_id": "amzn1.account.X", "home_region": "NA", "name": "Ama Player", "given_name": "Ama"}
	},
	"customer_id": "amzn1.account.X",
	"NILE": {"token_obtain_time": 1764547200.5}
}`

// syncAmazon stores stored as the user's Amazon Games Connection and runs one
// library read of it through the adapter factory, as the sync worker does.
func syncAmazon(t *testing.T, conns *Connections, userID string, stored any) ([]string, error) {
	t.Helper()
	ctx := context.Background()
	if err := conns.Store(ctx, userID, "amazon-games", stored); err != nil {
		t.Fatal(err)
	}
	adapter, err := conns.AdapterFactory()(ctx, "amazon-games", syncConfig(t, userID, "amazon-games"))
	if err != nil {
		return nil, err
	}
	var games []string
	err = adapter.GetLibrary(ctx, 10, func(batch []storefrontadapter.ExternalGameEntry) error {
		for _, e := range batch {
			games = append(games, e.ExternalID)
		}
		return nil
	})
	return games, err
}

func TestAdapterFactory_AmazonGames(t *testing.T) {
	t.Run("a renewed sign-in is stored", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		amazon := amazontest.Serve(t, amazonAccount)
		conns := NewConnections(testDB, testEncrypter(t), Clients{Amazon: amazon.Client()})
		games, err := syncAmazon(t, conns, userID, amazon.ExpiredSignIn())
		if err != nil {
			t.Fatal(err)
		}
		if len(games) != 1 || games[0] != amazontest.LibraryProductID {
			t.Errorf("games = %v, want %s", games, amazontest.LibraryProductID)
		}
		stored := loadedAs[amazongamessvc.SignIn](t, conns, userID, "amazon-games")
		want := amazon.ExpiredSignIn()
		want.AccessToken, want.ExpiresAt = amazontest.AccessRenewed, stored.ExpiresAt
		if stored != want {
			t.Errorf("stored %v, want the renewed sign-in with everything else kept", stored)
		}
	})

	t.Run("a sign-in renewed by a sync that then fails is stored", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		amazon := amazontest.Serve(t, amazonAccount)
		amazon.Intercept(func(w http.ResponseWriter, r *http.Request) bool {
			if r.URL.Path != amazontest.PathLibrary {
				return false
			}
			http.Error(w, "down", http.StatusInternalServerError)
			return true
		})
		conns := NewConnections(testDB, testEncrypter(t), Clients{Amazon: amazon.Client()})
		if _, err := syncAmazon(t, conns, userID, amazon.ExpiredSignIn()); err == nil {
			t.Fatal("expected the sync to fail")
		}
		if got := loadedAs[amazongamessvc.SignIn](t, conns, userID, "amazon-games").AccessToken; got != amazontest.AccessRenewed {
			t.Errorf("stored access token %q, want the renewed one", got)
		}
	})

	t.Run("a reconnect during the sync wins", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		amazon := amazontest.Serve(t, amazonAccount)
		conns := NewConnections(testDB, testEncrypter(t), Clients{Amazon: amazon.Client()})
		reconnected := amazon.SignIn()
		reconnected.AccessToken = "Atna|reconnected"
		amazon.Intercept(func(_ http.ResponseWriter, r *http.Request) bool {
			if r.URL.Path == amazontest.PathRenew {
				if err := conns.Store(context.Background(), userID, "amazon-games", reconnected); err != nil {
					t.Error(err)
				}
			}
			return false
		})
		if _, err := syncAmazon(t, conns, userID, amazon.ExpiredSignIn()); err != nil {
			t.Fatal(err)
		}
		if got := loadedAs[amazongamessvc.SignIn](t, conns, userID, "amazon-games"); got.AccessToken != reconnected.AccessToken {
			t.Errorf("stored access token %q, want the reconnect's", got.AccessToken)
		}
	})
}

// A sign-in Amazon cannot be asked with, or no longer renews, fails the sync
// as a credentials error bound to the stored sign-in, so the user is asked to
// reconnect. nile's user data is one, though it holds a refresh token of its
// own.
func TestAdapterFactory_AmazonGames_CredentialsFailure(t *testing.T) {
	for name, stored := range map[string]any{
		"a sign-in stored by a version that ran nile": json.RawMessage(nileUserData),
		"a sign-in Amazon no longer renews":           amazongamessvc.SignIn{RefreshToken: "Atnr|ended"},
	} {
		t.Run(name, func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			amazon := amazontest.Serve(t, amazonAccount)
			conns := NewConnections(testDB, testEncrypter(t), Clients{Amazon: amazon.Client()})
			_, err := syncAmazon(t, conns, userID, stored)
			bound, ok := errors.AsType[*storefrontadapter.CredentialsErrorFor](err)
			if !ok {
				t.Fatalf("err = %v, want a credentials error", err)
			}
			if after := storedSignIn(t, userID, "amazon-games"); bound.Credentials == nil || *bound.Credentials != after {
				t.Error("the credentials error is not bound to the stored sign-in")
			}
		})
	}
}
